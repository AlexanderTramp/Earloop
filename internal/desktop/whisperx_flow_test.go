package desktop

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"earloop/internal/transcribe"
	"github.com/egoist/mygo/ui"
)

const fakeWhisperXPython = `
action="$4"
if [ -n "$WX_LOG" ]; then printf '%s\n' "$action" >> "$WX_LOG"; fi
if [ "$action" != "transcribe" ]; then
  printf 'error: unexpected action %s\n' "$action" >&2
  exit 1
fi
printf 'progress = 100%%\n' >&2
cat > "$6" <<'JSON'
{"segments":[{"start":0.0,"end":1.0,"text":" Hello from WhisperX.","words":[
  {"word":" Hello","start":0.0,"end":0.3},
  {"word":" from","start":0.35,"end":0.55},
  {"word":" WhisperX.","start":0.6,"end":0.95}
]}]}
JSON
`

func installFakeWhisperXTranscriber(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	python := filepath.Join(dir, "python")
	if err := os.WriteFile(python, []byte("#!/bin/sh\n"+fakeWhisperXPython), 0o700); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "actions.log")
	t.Setenv("EARLOOP_WHISPERX_PYTHON", python)
	t.Setenv("WX_LOG", log)
	// The WhisperX path needs no account, login or token.
	for _, name := range []string{"HF_TOKEN", "HUGGING_FACE_HUB_TOKEN", "HF_TOKEN_PATH"} {
		t.Setenv(name, "")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	return log
}

func TestWhisperXTranscriptionNeedsNoLogin(t *testing.T) {
	log := installFakeWhisperXTranscriber(t)
	a := newImportTestApp(t, podcastServer(t))
	installFakeTools(t, a)
	a.prefs = preferences{Transcribe: true, Model: "base.en"}
	a.jobPrefs = a.prefs
	a.rememberWhisperXApproval("base", transcribe.Auto)
	out, err := a.workPaths(context.Background(), func(string) {}, []string{writeMedia(t, "talk.wav", testWAV())})
	if err != nil || len(out.episodes) != 1 {
		t.Fatalf("outcome %+v, %v", out, err)
	}
	ep := out.episodes[0].episode
	if ep.SubtitleSource != "自动转写（WhisperX base）" || len(ep.Segments) != 1 || ep.Segments[0].Text != "Hello from WhisperX." {
		t.Fatalf("text transcript = %+v", ep)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Fields(string(data)); len(lines) != 1 || lines[0] != "transcribe" {
		t.Fatalf("actions = %v, want only transcribe", lines)
	}
}

func TestWhisperXConsentIsLargeAndRemembered(t *testing.T) {
	a := studyApp(t)
	if got := whisperXDownloadSize("base.en", "en"); got < largeComponent {
		t.Fatalf("base.en consent size = %d, want >= %d", got, largeComponent)
	}
	if got := whisperXDownloadSize("large-v3-turbo", transcribe.Auto); got < 1<<30 {
		t.Fatalf("large-v3-turbo consent size = %d, want >= 1 GB", got)
	}
	if !strings.Contains(whisperXDownloadLabel("base.en", "en"), "WhisperX 语音模型 base.en") {
		t.Fatalf("label = %q", whisperXDownloadLabel("base.en", "en"))
	}
	ctx := withPrefs(context.Background(), preferences{Model: "base.en", PrepareAll: true})
	if a.whisperXApprovedFor("base.en", "en") {
		t.Fatal("unapproved model must ask first")
	}
	if err := a.consentWhisperX(ctx, func(string) {}, "base.en", "en"); err != nil {
		t.Fatal(err)
	}
	if !a.whisperXApprovedFor("base.en", "en") {
		t.Fatal("approval was not remembered")
	}
	saved, err := a.store.Get("whisperx-consent:" + whisperXConsentKey("base.en", "en"))
	if err != nil || saved != "ok" {
		t.Fatalf("approval was not persisted: %q, %v", saved, err)
	}
}

func TestWordAlignmentDoesNotDownloadWhisperXModelsSilently(t *testing.T) {
	installFakeWhisperXTranscriber(t)
	a := studyApp(t)
	installFakeTools(t, a)
	a.prefs = preferences{Model: "base.en"}
	if a.canAlignSilently() {
		t.Fatal("background word alignment must wait for an approved WhisperX model")
	}
	a.rememberWhisperXApproval("base.en", "en")
	if !a.canAlignSilently() {
		t.Fatal("approved WhisperX model may align silently")
	}
}

func TestSettingsShowsActiveWhisperXEngineAndSkipsCrispComponents(t *testing.T) {
	installFakeWhisperXTranscriber(t)
	a := newImportTestApp(t, podcastServer(t))
	a.prefs = defaultPreferences
	a.page, a.settingsTab = pageSettings, settingsTools
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	tt.Advance(300_000_000)
	tt.Frame()
	if !tt.HasText("识别引擎") || !tt.HasText("WhisperX "+transcribe.WhisperXVersion) {
		t.Fatalf("settings do not show the active engine: %v", tt.Texts())
	}
	for _, step := range a.componentSteps() {
		if step.name == "crispasr" || strings.HasPrefix(step.name, "model:") {
			t.Fatalf("WhisperX mode still prepares CrispASR component %q", step.name)
		}
	}
}

func TestStaleTranscriptionChunkForReplacedMediaIsIgnored(t *testing.T) {
	a := partialApp(t)
	ep := a.items[0].Episode
	before := len(a.items[0].Episode.Segments)
	a.applyRecognizedMedia(ep.ID, ep.TranscriptVersion, ep.MediaPath+".other", srtAt(20, "Old media."), nil, 20, 26, false)
	if got := a.items[0].Episode; len(got.Segments) != before || got.Pending == nil || got.Pending.Done != 20 {
		t.Fatalf("stale chunk for replaced media was applied: %+v", got)
	}
}

func TestWhisperXConsentConcurrentApproval(t *testing.T) {
	a := &app{}
	var group sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 16; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			for j := 0; j < 30; j++ {
				a.whisperXApprovedFor("base.en", "en")
				a.rememberWhisperXApproval("base.en", "en")
			}
		}()
	}
	close(start)
	group.Wait()
	if !a.whisperXApprovedFor("base.en", "en") {
		t.Fatal("approval was lost")
	}
}
