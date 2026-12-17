package desktop

import (
	"bytes"
	"fmt"
	"image"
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

func TestStudyControlsAndCaptionsFitTheWindow(t *testing.T) {
	for _, size := range [][2]int{{1568, 859}, {1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := lookupApp(t)
			a.tr = translation{running: true, episode: a.item().Episode.ID, done: 140, total: 395}
			a.item().Episode.Pending = &study.Pending{Done: 4383, Total: 7204}
			tt := newTester(a, size[0], size[1])
			search, found := tt.Find("字幕搜索")
			if !found {
				t.Fatal("the sentence panel is missing")
			}
			subtitles, found := tt.Find("双语")
			if !found {
				t.Fatal("the subtitle toggle is missing")
			}
			for _, label := range []string{"继续转写 1:13:03 / 2:00:04", "双语"} {
				control, found := tt.Find(label)
				if !found || control.W <= 0 || control.X+control.W > search.X-space3*2 || control.Y >= subtitles.Y+subtitles.H || control.Y+control.H <= subtitles.Y {
					t.Fatalf("%q must fit in the subtitle control row: %+v, subtitles %+v, sidebar %+v", label, control, subtitles, search)
				}
			}
			if size[0] == 1120 {
				a.sidebarTab = tabGrammar
				tt.Frame()
				if option, ok := tt.Find("双语"); !ok || option.X+option.W > search.X-space3*2 {
					t.Fatalf("subtitle control was cut off with the grammar tab open: %+v", option)
				}
				a.sidebarTab = tabSentences
				tt.Frame()
			}
			if size[0] == 1568 {
				loop, found := tt.Find("聆听方式：带字幕听")
				if !found || subtitles.Y >= loop.Y+loop.H {
					t.Fatalf("all controls should share one row in the reported window size: loop %+v, subtitles %+v", loop, subtitles)
				}
			}
			for _, sidebar := range []bool{true, false} {
				translation, found := tt.Find(a.segment().Translation)
				if !found || translation.Y+translation.H >= float32(size[1]) || sidebar && translation.X >= search.X {
					t.Fatalf("translation should fit in the page: %+v, present %t, sidebar %t", translation, found, sidebar)
				}
				if sidebar {
					if translation.Y < subtitles.Y+subtitles.H {
						t.Fatalf("translation should fit below the controls with the list open: %+v, subtitles %+v", translation, subtitles)
					}
					saveScreenshot(t, tt, "study-captions", size)
					studyClick(t, tt, "收起句子列表")
					subtitles, _ = tt.Find("双语")
				} else if translation.Y < bottom(subtitles) {
					t.Fatalf("the folded audio stage should hold the translation below the controls: %+v", translation)
				}
			}
			if err := tt.Click("双语"); err != nil || !tt.HasText("翻译中 · 140 / 395 句") || !tt.HasText("暂停翻译") {
				t.Fatalf("the subtitle menu must carry the translation progress and its pause: %v, %v", err, tt.Texts())
			}
			chooseErr := tt.ChooseMenuItem("原文")
			if chooseErr != nil || a.subtitleView != 1 {
				t.Fatalf("subtitle display menu should still work: %v, mode %d", chooseErr, a.subtitleView)
			}
		})
	}
}

func TestStudySpaceTogglesPlaybackAndPreservesTyping(t *testing.T) {
	// Leave ample silence between key events even when headless audio runs
	// faster than real time. The one-second lookup clip can end before KeyRepeat.
	a := studyAppWithAudio(t, 600)
	tt := newTester(a, 1120, 760)
	tt.KeyDown(ui.KeySpace)
	if !a.player.Playing() {
		t.Fatal("space did not start playback")
	}
	tt.KeyRepeat(0, ui.KeySpace)
	tt.KeyUp(ui.KeySpace)
	if !a.player.Playing() {
		t.Fatal("holding space toggled playback again")
	}
	tt.Key(0, ui.KeySpace)
	if a.player.Playing() {
		t.Fatal("space did not pause playback")
	}
	studyClick(t, tt, "字幕搜索")
	tt.Type("new")
	tt.TypeKey(0, ui.KeySpace, " ")
	tt.Type("idea")
	if a.query != "new idea" || a.player.Playing() {
		t.Fatalf("space in search: query %q, playing %t", a.query, a.player.Playing())
	}
	a.setMode(study.Dictation)
	tt.Frame()
	studyClick(t, tt, "第 1 个词")
	tt.Type("a")
	tt.TypeKey(0, ui.KeySpace, " ")
	tt.Type("word")
	if a.answer != "a word" || a.player.Playing() {
		t.Fatalf("space in dictation: answer %q, playing %t", a.answer, a.player.Playing())
	}
	a.openSettings(settingsAI)
	tt.Frame()
	studyClick(t, tt, "快捷键")
	if !tt.HasText("播放 / 暂停") || !tt.HasText("空格键") {
		t.Fatal("playback shortcut is missing from settings")
	}
	tt.Key(0, ui.KeySpace)
	if a.player.Playing() {
		t.Fatal("study shortcut started playback outside the study page")
	}
}

func TestStudyClickOnVideoTogglesPlayback(t *testing.T) {
	a := lookupApp(t)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 160, 90))); err != nil {
		t.Fatal(err)
	}
	decoder, err := ui.NewAPNGDecoder(encoded.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	picture, err := ui.NewVideoPlayer(decoder)
	if err != nil {
		t.Fatal(err)
	}
	defer picture.Close()
	picture.Pause()
	tt := ui.NewTester(func(c *ui.Context) {
		stage := ui.Box(c).Fill()
		hover := stage.Hovered()
		stage.Children(func() {
			a.studyVideo(c, picture, true, a.player.Playing())
			a.collapseButton(c, hover)
		})
	}, 640, 360)
	frame, found := tt.Find("英语原声媒体")
	if !found {
		t.Fatal("video frame missing")
	}
	tt.ClickAt(frame.X+frame.W/2, frame.Y+frame.H/2)
	if !a.player.Playing() {
		t.Fatal("clicking the picture did not start playback")
	}
	tt.ClickAt(frame.X+frame.W/2, frame.Y+frame.H/2)
	if a.player.Playing() {
		t.Fatal("clicking the picture did not pause playback")
	}
	studyClick(t, tt, "收起到播放栏")
	if a.page == pageStudy || a.player.Playing() {
		t.Fatal("the corner button should leave the playback page without toggling playback")
	}
}

func TestAudioSeekSliderWaitsForRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "speech.wav")
	if err := os.WriteFile(path, testWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	player, err := playback.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer player.Close()
	a := &app{player: player, items: []library.Item{{
		Episode: study.Episode{Segments: []study.Segment{{ID: "first", End: 1}}},
		Session: study.Session{Mode: study.Watch, SegmentID: "first"},
	}}}
	tester := ui.NewTester(a.stageControls, 640, 100)
	slider, ok := tester.Find("播放位置")
	if !ok {
		t.Fatal("seek slider not found")
	}
	midY := slider.Y + slider.H/2
	tester.Press(slider.X+slider.W/4, midY)
	tester.Move(slider.X+slider.W/2, midY)
	if player.Position() != 0 || a.item().Session.Position != 0 {
		t.Fatal("dragging moved the audio or its saved position")
	}
	tester.Release(slider.X+slider.W/2, midY)
	if pos := player.Position().Seconds(); pos < .49 || pos > .51 || player.Playing() {
		t.Fatalf("released while paused: position %v, playing %t", pos, player.Playing())
	}

	player.Play()
	tester.Press(slider.X+slider.W/4, midY)
	if player.Playing() {
		t.Fatal("the audio kept playing after the press")
	}
	tester.CancelPress()
	if !player.Playing() || a.item().Session.Position < .49 {
		t.Fatal("canceling did not restore playback at the original position")
	}
	tester.Press(slider.X+slider.W/4, midY)
	tester.Move(slider.X+slider.W*3/4, midY)
	tester.Release(slider.X+slider.W*3/4, midY)
	if pos := a.item().Session.Position; pos < .72 || pos > .78 || !player.Playing() {
		t.Fatalf("released while playing: position %v, playing %t", pos, player.Playing())
	}
}

// Previous and next sentence start playing the sentence they move to, whether
// or not the media was playing before.
func TestStudyPreviousAndNextSentenceAutoPlay(t *testing.T) {
	a := studyApp(t)
	a.seek(2, false)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	for _, label := range []string{"下一句", "上一句"} {
		a.player.Pause()
		before := a.segment().ID
		studyClick(t, tt, label)
		if a.segment().ID == before {
			t.Fatalf("%s did not move to another sentence", label)
		}
		if !a.player.Playing() {
			t.Fatalf("%s did not start playing the sentence", label)
		}
	}
}

// Replay is a button of the practice modes only: watching has the loop and the
// sentence list, and replay is off while the loop repeats the sentence.
func TestReplayIsOfferedInPracticeModesOnly(t *testing.T) {
	for _, tc := range []struct {
		mode study.Mode
		want bool
	}{{study.Watch, false}, {study.Shadow, true}, {study.Dictation, true}} {
		a := studyApp(t)
		a.setMode(tc.mode)
		tt := ui.NewTester(a.view, 1340, 900)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		_, found := tt.AccessByRole(ui.RoleButton, "重听本句")
		if found != tc.want {
			t.Fatalf("%s: replay shown %t, want %t", tc.mode, found, tc.want)
		}
		if !tc.want {
			continue
		}
		a.item().Session.Loop = true
		tt.Frame()
		if replay, _ := tt.AccessByRole(ui.RoleButton, "重听本句"); !replay.Disabled {
			t.Fatalf("%s: replay must be off while the loop is on", tc.mode)
		}
	}
}
