package desktop

import (
	"encoding/binary"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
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
			Practice: &study.PracticeRange{StartID: "2", EndID: "4"},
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
			case "开始本段", "继续本段", "播放", "暂停", "播放上下文", "继续下一段":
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
			if control := focusTransportAction(t, tt, "开始本段"); control.Disabled {
				t.Fatal("ready focus start is disabled")
			}
			from, until := a.practiceTimes(1, 3)
			if a.item().Session.Practice.Started || !tt.HasText("专注练习") || !tt.HasText("本段第 1 / 3 句") || from != 4 || until != 20 {
				t.Fatal("initial task must retain its complete-sentence range and show its local position")
			}
			focusTransportClick(t, tt, "开始本段")
			if !a.player.Playing() || !persistedPracticeSession(t, a).Practice.Started {
				t.Fatal("actual start must play and persist Started immediately")
			}
			focusTransportAction(t, tt, "暂停")
			focusTransportClick(t, tt, "暂停")
			focusTransportAction(t, tt, "继续本段")
			if a.player.Playing() {
				t.Fatal("pause did not stop the player")
			}
			focusTransportClick(t, tt, "继续本段")
			if !a.player.Playing() {
				t.Fatal("resume did not start the player")
			}
			focusTransportClick(t, tt, "暂停")
			a.answer = "synthetic saved draft"
			if err := a.save(); err != nil {
				t.Fatal(err)
			}
			before := persistedPracticeSession(t, a)
			a.current = -1
			var err error
			a.items, err = a.store.List()
			if err != nil {
				t.Fatal(err)
			}
			a.selectEpisode(0)
			a.enterFocus()
			tt = ui.NewTester(a.view, size[0], size[1])
			focusTransportAction(t, tt, "继续本段")
			if a.player == nil || a.player.Playing() || a.playWhenReady || a.answer != "synthetic saved draft" || !reflect.DeepEqual(a.item().Session.Practice, before.Practice) {
				t.Fatal("reopening must resume the saved task paused, without losing its draft")
			}
		})
	}
}

func TestFocusStartedPersistsForEveryPlaybackRoute(t *testing.T) {
	for _, route := range []string{"sentence-replay", "pending-autoplay", "sentence-loop", "seek-resume"} {
		t.Run(route, func(t *testing.T) {
			a := focusTransportApp(t)
			switch route {
			case "sentence-replay":
				tt := ui.NewTester(a.view, 1340, 900)
				focusTransportClick(t, tt, "重听本句")
			case "pending-autoplay":
				a.playWhenReady = true
				ui.NewTester(a.view, 1340, 900)
			case "sentence-loop":
				a.item().Session.Loop = true
				tt := ui.NewTester(a.view, 1340, 900)
				focusTransportClick(t, tt, "开始本段")
			case "seek-resume":
				// The drag starts with a native player already playing. Releasing
				// must use the same persisted-start path as the play button.
				a.player.Play()
				tt := ui.NewTester(a.stageControls, 700, 100)
				slider, ok := tt.Find("播放位置")
				if !ok {
					t.Fatal("missing seek slider")
				}
				x, y := slider.X+slider.W/2, slider.Y+slider.H/2
				tt.Press(x, y)
				tt.Release(x, y)
			}
			if !a.player.Playing() || !a.item().Session.Practice.Started || !persistedPracticeSession(t, a).Practice.Started {
				t.Fatal("playback route did not persist actual practice start")
			}
		})
	}
}

func TestFocusLegacyMovedSessionOffersResumeWithoutRewriting(t *testing.T) {
	a := focusTransportApp(t)
	a.seek(2, false)
	a.persistPractice()
	before := persistedPracticeSession(t, a)
	tt := ui.NewTester(a.view, 1340, 900)
	focusTransportAction(t, tt, "继续本段")
	if before.Practice.Started || persistedPracticeSession(t, a).Practice.Started {
		t.Fatal("reading a legacy moved session must not invent actual playback")
	}
	focusTransportClick(t, tt, "继续本段")
	if !persistedPracticeSession(t, a).Practice.Started {
		t.Fatal("resuming a legacy session must persist actual playback")
	}
}

func TestFocusContextReturnPreservesRangePositionAndDrafts(t *testing.T) {
	a := focusTransportApp(t)
	a.seek(2, false)
	a.seekToPosition(11.25)
	a.answer = "draft inside the synthetic range"
	before := *a.item().Session.Practice
	// Transcript browsing remains a secondary, opt-in view, not the focus layout.
	tt := ui.NewTester(a.sentencePanel, 390, 1000)
	focusTransportClick(t, tt, "查看整集字幕")
	focusTransportClick(t, tt, "定位句子 5")
	a.togglePlay()
	transport := ui.NewTester(a.stageControls, 800, 100)
	focusTransportAction(t, transport, "播放上下文")
	if !tt.HasText("正在听上下文") || a.finishPracticeAt(27) || *a.item().Session.Practice != before {
		t.Fatal("context playback must be explicit and cannot reselect or finish the task")
	}
	a.answer = "draft in the synthetic context"
	a.returnToPractice()
	if a.index() != 2 || a.item().Session.Position != 11.25 || a.practiceContext || a.player.Playing() || *a.item().Session.Practice != before {
		t.Fatalf("return changed range or place: %+v", a.item().Session)
	}
	if a.answer != "draft inside the synthetic range" || a.item().Session.Drafts["5"] != "draft in the synthetic context" {
		t.Fatal("return discarded an in-range or context draft")
	}
	if a.practicePositionLabel() != "本段第 2 / 3 句" || !a.practiceTranscriptAll {
		t.Fatal("return must restore task-relative position without changing transcript preference")
	}
	stored := persistedPracticeSession(t, a)
	if stored.Position != 11.25 || stored.Drafts["3"] != a.answer || stored.Practice == nil || *stored.Practice != before {
		t.Fatal("context return was not persisted without changing the task")
	}
}

func TestFocusCountsAndTimelineStayRangeRelativeAcrossModes(t *testing.T) {
	for _, mode := range []study.Mode{study.Watch, study.Dictation, study.Shadow} {
		t.Run(string(mode), func(t *testing.T) {
			a := focusTransportApp(t)
			a.item().Session.Mode = mode
			a.seek(2, false)
			for name, view := range map[string]func(*ui.Context){"artwork": a.audioArtwork, "sentence-controls": a.playbackButtons} {
				tt := ui.NewTester(view, 800, 400)
				if !tt.HasText("本段第 2 / 3 句") {
					t.Fatalf("%s did not use the range-relative count", name)
				}
			}
			tt := ui.NewTester(a.stageControls, 800, 100)
			slider, ok := tt.AccessByRole(ui.RoleSlider, "播放位置")
			if !ok || slider.Min != 4 || slider.Max != 20 || slider.Now != 9 || !tt.HasText("00:05") || !tt.HasText("00:16") {
				t.Fatalf("focus timeline is not relative to the complete-sentence range: %+v", slider)
			}
			a.seek(0, false)
			for name, view := range map[string]func(*ui.Context){"artwork": a.audioArtwork, "sentence-controls": a.playbackButtons} {
				tt := ui.NewTester(view, 800, 400)
				if !tt.HasText("正在听上下文") {
					t.Fatalf("%s hid the out-of-range context state", name)
				}
			}
			a.exitFocus()
			for name, view := range map[string]func(*ui.Context){"artwork": a.audioArtwork, "sentence-controls": a.playbackButtons} {
				tt := ui.NewTester(view, 800, 400)
				if !tt.HasText("1 / 5") {
					t.Fatalf("%s did not restore the whole-episode count", name)
				}
			}
		})
	}
}

func TestFocusCompletionOffersNextWithoutAutoplayAndReplay(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusTransportApp(t)
			tt := ui.NewTester(a.view, size[0], size[1])
			a.seek(3, false)
			tt.Frame()
			focusTransportClick(t, tt, "下一句")
			focusTransportAction(t, tt, "继续下一段")
			if a.player.Playing() || !tt.HasText("本段已听完") || a.item().Session.Practice.StartID != "2" || a.item().Session.Practice.EndID != "4" {
				t.Fatal("completion must stop at the real end and retain its range")
			}
			focusTransportClick(t, tt, "再听一遍")
			if a.index() != 1 || a.item().Session.Practice.Completed || !a.item().Session.Practice.Started || !a.player.Playing() {
				t.Fatal("replay must retain the range, restart playback, and reset listening completion")
			}
			focusTransportClick(t, tt, "暂停")
			focusTransportAction(t, tt, "继续本段")
			a.seek(3, false)
			tt.Frame()
			focusTransportClick(t, tt, "下一句")
			focusTransportClick(t, tt, "继续下一段")
			focusTransportAction(t, tt, "开始本段")
			if a.index() != 4 || a.item().Session.Practice.StartID != "5" || a.item().Session.Practice.EndID != "5" || a.item().Session.Practice.Started || a.item().Session.Practice.Completed || a.player.Playing() || a.playWhenReady || a.practiceTranscriptAll {
				t.Fatal("next must select an untouched complete-sentence range without autoplay")
			}
			focusTransportClick(t, tt, "普通")
			focusTransportAction(t, tt, "播放")
			if a.page != pageStudy || a.item().Session.Practice == nil || a.index() != 4 || !tt.HasText("5 / 5") {
				t.Fatal("whole-episode exit must retain position and the normal transport")
			}
			focusTransportClick(t, tt, "播放")
			if !a.player.Playing() {
				t.Fatal("whole-episode icon transport no longer starts playback")
			}
			focusTransportClick(t, tt, "暂停")
		})
	}
}

func TestFocusPendingAndEOFProvideUsefulReplay(t *testing.T) {
	for _, pending := range []bool{false, true} {
		t.Run(map[bool]string{false: "EOF", true: "pending"}[pending], func(t *testing.T) {
			a := focusTransportApp(t)
			if pending {
				a.item().Episode.Pending = &study.Pending{Done: 27, Total: 60, Language: "en"}
			}
			tt := ui.NewTester(a.view, 1120, 760)
			a.startPractice(4)
			tt.Frame()
			focusTransportClick(t, tt, "开始本段")
			// Simulate the real decoder reaching EOF, without waiting through audio.
			a.player.Seek(seconds(27))
			a.seekSettles = time.Time{}
			tt.Frame()
			if !a.item().Session.Practice.Completed || a.player.Playing() || a.item().Session.Position != 27 {
				t.Fatal("EOF must finish and pause the selected last range")
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, "继续下一段"); ok {
				t.Fatal("unavailable next range must not be offered as a ready action")
			}
			replay, ok := tt.AccessByRole(ui.RoleButton, "再听一遍")
			if !ok || replay.Disabled {
				t.Fatal("the unavailable-next state must still offer useful replay")
			}
			status := "已到整集末尾，可以再听本段或回到整集。"
			if pending {
				status = "下一段字幕准备中，可以先再听本段。"
			}
			if !tt.HasText(status) || !tt.HasText("本段第 1 / 1 句") {
				t.Fatal("end status or last-range count is missing")
			}
			focusTransportClick(t, tt, "再听一遍")
			if !a.player.Playing() || a.item().Session.Practice.Completed || a.item().Session.Position != 20 {
				t.Fatal("replay did not restart the last complete sentence")
			}
		})
	}
}

func TestFocusRangeAndEpisodeChangesResetTranscriptView(t *testing.T) {
	a := focusTransportApp(t)
	a.practiceTranscriptAll = true
	if !a.startPractice(a.index()) {
		t.Fatal("explicit range reselection failed")
	}
	if a.practiceTranscriptAll || a.item().Session.Practice.StartID != "2" || a.item().Session.Practice.EndID != "5" {
		t.Fatal("reselection must reset only the transient transcript view and select complete sentences")
	}
	a.practiceTranscriptAll = true
	a.exitFocus()
	if a.practiceTranscriptAll {
		t.Fatal("whole-episode exit retained a practice-only transcript preference")
	}
	a.enterFocus()
	a.practiceTranscriptAll = true
	other := a.item().Episode
	other.ID = "synthetic-other-episode"
	if err := a.store.SaveEpisode(other); err != nil {
		t.Fatal(err)
	}
	a.items = append(a.items, library.Item{Episode: other, Session: initialPracticeSession(other)})
	a.selectEpisode(1)
	if a.practiceTranscriptAll || a.practiceContext || a.practiceReturnID != "" {
		t.Fatal("episode switch retained the previous task's transient view or return position")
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
	if control := focusTransportAction(t, tt, "开始本段"); !control.Disabled {
		t.Fatal("missing media must disable actual playback")
	}
	if a.item().Session.Practice.Started || persistedPracticeSession(t, a).Practice.Started || a.playWhenReady {
		t.Fatal("unavailable media must not invent playback or a pending start")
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
		for _, scene := range []string{"initial", "resumed", "completed", "pending", "EOF"} {
			t.Run(fmt.Sprintf("%s-%dx%d", scene, size[0], size[1]), func(t *testing.T) {
				a := focusTransportApp(t)
				if scene == "pending" {
					a.item().Episode.Pending = &study.Pending{Done: 27, Total: 60, Language: "en"}
				}
				tt := ui.NewTester(a.view, size[0], size[1])
				switch scene {
				case "resumed":
					focusTransportClick(t, tt, "开始本段")
					focusTransportClick(t, tt, "暂停")
				case "completed":
					a.seek(3, false)
					tt.Frame()
					focusTransportClick(t, tt, "下一句")
				case "pending", "EOF":
					a.startPractice(4)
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
