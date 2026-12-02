package desktop

import (
	"encoding/binary"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/playback"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// The fixture is synthetic: five invented sentences and 27 seconds of silence.
// It uses the real native audio transport, session store, and rendered controls.
func focusTransportApp(t *testing.T) *app {
	t.Helper()
	store, err := library.Open(filepath.Join(t.TempDir(), "focus.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	wav := append(testWAV(), make([]byte, 26*16000)...)
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	binary.LittleEndian.PutUint32(wav[40:44], uint32(len(wav)-44))
	media := filepath.Join(t.TempDir(), "synthetic-focus-silence.wav")
	if err := os.WriteFile(media, wav, 0600); err != nil {
		t.Fatal(err)
	}
	ep := study.Episode{
		ID: "synthetic-focus", Title: "Synthetic focus practice fixture", Source: "Synthetic silent audio", MediaPath: media, TranscriptVersion: "synthetic-v1",
		Segments: []study.Segment{
			{ID: "1", Start: 0, End: 4, Text: "This is the synthetic opening context."},
			{ID: "2", Start: 4, End: 9, Text: "We can practise one short passage."},
			{ID: "3", Start: 9, End: 14, Text: "Each sentence keeps its full ending."},
			{ID: "4", Start: 14, End: 20, Text: "Then we can choose what to do next."},
			{ID: "5", Start: 20, End: 27, Text: "This is the synthetic closing context."},
		},
	}
	if err := store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a := &app{
		store: store, current: 0, dataDir: t.TempDir(), bookmarks: map[string]bool{}, prefs: defaultPreferences,
		items: []library.Item{{Episode: ep, Session: study.Session{
			Mode: study.Watch, Rate: 1, SegmentID: "2", Position: 4,
		}}},
	}
	a.prefs.StarMode = false
	a.prefs.WordAI = false
	a.prefs.GrammarAI = false
	a.player, err = playback.Open(media)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.close)
	a.seek(1, false)
	a.persistPractice()
	a.showStudy()
	a.enterFocus()
	return a
}

func focusTransportClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
}

func focusTransportAction(t *testing.T, tt *ui.Tester, label string) ui.AccessInfo {
	t.Helper()
	var found []ui.AccessInfo
	for _, node := range tt.AccessAll() {
		if node.Role == ui.RoleButton {
			switch node.Name {
			case "开始练习", "继续练习", "播放", "暂停":
				found = append(found, node)
			}
		}
	}
	if len(found) != 1 || found[0].Name != label {
		t.Fatalf("primary transport actions = %+v, want only %q", found, label)
	}
	return found[0]
}

func TestFocusStartPauseResumeAndReopen(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusTransportApp(t)
			tt := ui.NewTester(a.view, size[0], size[1])
			if control := focusTransportAction(t, tt, "继续练习"); control.Disabled {
				t.Fatal("ready focus start is disabled")
			}
			if !tt.HasText("专注练习") || !tt.HasText("第 2 / 5 句") {
				t.Fatal("the page must show the sentence among the whole episode's")
			}
			focusTransportClick(t, tt, "继续练习")
			if !a.player.Playing() {
				t.Fatal("start must play")
			}
			focusTransportAction(t, tt, "暂停")
			focusTransportClick(t, tt, "暂停")
			focusTransportAction(t, tt, "继续练习")
			if a.player.Playing() {
				t.Fatal("pause did not stop the player")
			}
			focusTransportClick(t, tt, "继续练习")
			if !a.player.Playing() {
				t.Fatal("resume did not start the player")
			}
			focusTransportClick(t, tt, "暂停")
			a.answer = "synthetic saved draft"
			if err := a.save(); err != nil {
				t.Fatal(err)
			}
			a.current = -1
			var err error
			a.items, err = a.store.List()
			if err != nil {
				t.Fatal(err)
			}
			a.selectEpisode(0)
			a.enterFocus()
			tt = ui.NewTester(a.view, size[0], size[1])
			focusTransportAction(t, tt, "继续练习")
			if a.player == nil || a.player.Playing() || a.playWhenReady || a.answer != "synthetic saved draft" {
				t.Fatal("reopening must resume the saved task paused, without losing its draft")
			}
		})
	}
}

func TestFocusCountsAndTimelineCoverTheWholeEpisodeAcrossModes(t *testing.T) {
	for _, mode := range []study.Mode{study.Watch, study.Dictation, study.Shadow} {
		t.Run(string(mode), func(t *testing.T) {
			a := focusTransportApp(t)
			a.item().Session.Mode = mode
			a.seek(2, false)
			for name, view := range map[string]func(*ui.Context){"artwork": a.audioArtwork, "sentence-controls": a.playbackButtons} {
				tt := ui.NewTester(view, 800, 400)
				if !tt.HasText("第 3 / 5 句") {
					t.Fatalf("%s did not show the sentence count", name)
				}
			}
			tt := ui.NewTester(a.stageControls, 800, 100)
			slider, ok := tt.AccessByRole(ui.RoleSlider, "播放位置")
			if !ok || slider.Min != 0 || slider.Max < 26 {
				t.Fatalf("the timeline must cover the whole episode: %+v", slider)
			}
			a.seek(0, false)
			a.exitFocus()
			for name, view := range map[string]func(*ui.Context){"artwork": a.audioArtwork, "sentence-controls": a.playbackButtons} {
				tt := ui.NewTester(view, 800, 400)
				if !tt.HasText("1 / 5") {
					t.Fatalf("%s did not restore the subtitle count", name)
				}
			}
		})
	}
}

func TestFocusEndOfEpisodeOffersReplayAndExit(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusTransportApp(t)
			tt := ui.NewTester(a.view, size[0], size[1])
			a.seek(4, false)
			tt.Frame()
			focusTransportClick(t, tt, "下一句")
			if a.player.Playing() || !a.focus.Finished || !tt.HasText("整集已听完") {
				t.Fatal("the last sentence's next must stop at the end screen without playing")
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, "继续下一段"); ok {
				t.Fatal("there are no ranges to go on to")
			}
			focusTransportClick(t, tt, "再听一遍")
			if a.index() != 0 || a.focus.Finished || !a.player.Playing() {
				t.Fatal("replay must start the episode again and leave the end screen")
			}
			focusTransportClick(t, tt, "暂停")
			a.seek(4, false)
			tt.Frame()
			focusTransportClick(t, tt, "下一句")
			focusTransportClick(t, tt, "结束练习")
			if a.page != pageStudy || a.index() != 4 || !tt.HasText("5 / 5") {
				t.Fatal("leaving must keep the position on the normal page")
			}
			// Playing from the very end of the audio finishes at once, so
			// start from the last sentence.
			a.seek(4, false)
			tt.Frame()
			focusTransportClick(t, tt, "播放")
			if !a.player.Playing() {
				t.Fatal("the normal transport no longer starts playback")
			}
			focusTransportClick(t, tt, "暂停")
		})
	}
}

func TestFocusReachingTheEndOfTheAudioFinishes(t *testing.T) {
	for _, pending := range []bool{false, true} {
		t.Run(map[bool]string{false: "EOF", true: "pending"}[pending], func(t *testing.T) {
			a := focusTransportApp(t)
			if pending {
				a.item().Episode.Pending = &study.Pending{Done: 27, Total: 60, Language: "en"}
			}
			tt := ui.NewTester(a.view, 1120, 760)
			a.seek(4, false)
			tt.Frame()
			focusTransportClick(t, tt, "继续练习")
			// Simulate the real decoder reaching EOF, without waiting through audio.
			a.player.Seek(seconds(27))
			a.seekSettles = time.Time{}
			tt.Frame()
			if !a.focus.Finished || a.player.Playing() || a.item().Session.Position != 27 {
				t.Fatal("EOF must finish and pause the episode")
			}
			replay, ok := tt.AccessByRole(ui.RoleButton, "再听一遍")
			if !ok || replay.Disabled {
				t.Fatal("the end screen must offer replay")
			}
			status := "可以从头再练一遍，或回到整集。"
			if pending {
				status = "后面的字幕还在准备，准备好后可以继续练习。"
			}
			if !tt.HasText(status) {
				t.Fatal("end status is missing")
			}
			focusTransportClick(t, tt, "再听一遍")
			if !a.player.Playing() || a.focus.Finished || a.item().Session.Position != 0 {
				t.Fatal("replay did not restart the episode")
			}
		})
	}
}

func TestFocusUnavailableMediaDoesNotStartPractice(t *testing.T) {
	a := focusTransportApp(t)
	a.player.Close()
	a.player = nil
	a.media = mediaMissing
	a.togglePlay()
	a.seek(1, true)
	tt := ui.NewTester(a.view, 1120, 760)
	if control := focusTransportAction(t, tt, "继续练习"); !control.Disabled {
		t.Fatal("missing media must disable actual playback")
	}
	if a.playWhenReady {
		t.Fatal("unavailable media must not invent a pending start")
	}
}

func TestFocusNativeScreenshots(t *testing.T) {
	dir := os.Getenv("EARLOOP_FOCUS_SCREENSHOT_DIR")
	if dir == "" {
		t.Skip("EARLOOP_FOCUS_SCREENSHOT_DIR is not set")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, scene := range []string{"initial", "resumed", "completed", "pending"} {
			t.Run(fmt.Sprintf("%s-%dx%d", scene, size[0], size[1]), func(t *testing.T) {
				a := focusTransportApp(t)
				if scene == "pending" {
					a.item().Episode.Pending = &study.Pending{Done: 27, Total: 60, Language: "en"}
				}
				tt := ui.NewTester(a.view, size[0], size[1])
				switch scene {
				case "resumed":
					focusTransportClick(t, tt, "继续练习")
					focusTransportClick(t, tt, "暂停")
				case "completed", "pending":
					a.seek(4, false)
					tt.Frame()
					focusTransportClick(t, tt, "下一句")
				}
				tt.Frame()
				path := filepath.Join(dir, fmt.Sprintf("%s-%dx%d.png", scene, size[0], size[1]))
				f, err := os.Create(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, tt.Image()); err != nil {
					f.Close()
					t.Fatal(err)
				}
				if err := f.Close(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
