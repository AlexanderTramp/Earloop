package desktop

import (
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"earloop/internal/playback"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// These are synthetic native-renderer fixtures: invented subtitles and silent
// WAV media, not evidence of real speech recognition or microphone quality.
func focusPageApp(t *testing.T) *app {
	t.Helper()
	a := focusTransportApp(t)
	a.exitFocus()
	a.prefs.Lookup = false
	for i := range a.item().Episode.Segments {
		a.item().Episode.Segments[i].Translation = fmt.Sprintf("合成测试译文 %d", i+1)
	}
	a.enterFocus()
	return a
}

func focusPageClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
}

func focusPageLacks(t *testing.T, tt *ui.Tester, labels ...string) {
	t.Helper()
	for _, label := range labels {
		if tt.HasText(label) {
			t.Fatalf("unexpected default content %q", label)
		}
	}
}

// Feedback snapshots use the real text/speech graders with synthetic input;
// recording integration is covered separately by the command-fixture test.
func focusPageLayoutScene(t *testing.T, scene string) (*app, string, []string) {
	t.Helper()
	a := focusPageApp(t)
	switch scene {
	case "dictation", "dictation-feedback":
		a.setMode(study.Dictation)
		if scene == "dictation-feedback" {
			a.answer = a.segment().Text
			a.gradeAnswer()
			return a, "通过了，听下一句", []string{"查看原句", "重新听写"}
		}
		return a, "检查答案", []string{"查看原句"}
	case "shadow", "shadow-feedback":
		if !shadowSupported {
			t.Skip("shadowing unsupported")
		}
		a.setMode(study.Shadow)
		if scene == "shadow-feedback" {
			s := a.segment()
			speech := study.GradeSpeech(s.Text, []study.TimedWord{{Text: s.Text, Start: 0, End: s.End - s.Start}}, s.End-s.Start)
			a.shadow = shadow{stage: shadowDone, segmentID: s.ID, speech: &speech, file: writeMedia(t, "take.wav", testWAV())}
			return a, "再读一遍", []string{"播放原音", "回放我的录音", "对比播放"}
		}
		return a, "跟读本句", []string{"播放原音", "回放我的录音"}
	case "completion":
		a.seek(4, false)
		a.advanceSentence(false)
		return a, "", nil
	default:
		return a, "继续练习", nil
	}
}

func focusPageNear(t *testing.T, name string, got, want float32) {
	t.Helper()
	if delta := got - want; delta < -1 || delta > 1 {
		t.Fatalf("%s = %.1f, want %.1f", name, got, want)
	}
}

func focusPageControlRow(t *testing.T, tt *ui.Tester, center, gap float32, labels ...string) ui.Rect {
	t.Helper()
	var first, last ui.Rect
	for i, label := range labels {
		control, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok || control.Bounds.W <= 0 || control.Bounds.H <= 0 {
			t.Fatalf("missing visible control %q: %+v", label, control)
		}
		r := control.Bounds
		if i == 0 {
			first = r
		} else {
			focusPageNear(t, label+" row Y", r.Y, first.Y)
			focusPageNear(t, label+" height", r.H, first.H)
			focusPageNear(t, label+" gap", r.X-last.X-last.W, gap)
		}
		last = r
	}
	row := ui.Rect{X: first.X, Y: first.Y, W: last.X + last.W - first.X, H: first.H}
	focusPageNear(t, "control row center", row.X+row.W/2, center)
	return row
}

func TestFocusPageControlGeometry(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, scene := range []string{"listening", "dictation", "dictation-feedback", "shadow", "shadow-feedback", "completion"} {
			t.Run(fmt.Sprintf("%s-%dx%d", scene, size[0], size[1]), func(t *testing.T) {
				a, primaryLabel, secondary := focusPageLayoutScene(t, scene)
				tt := ui.NewTester(a.view, size[0], size[1])
				a.item().Session.Rate = 1.75
				tt.Frame()
				center := float32(size[0]) / 2
				if scene == "completion" {
					row := focusPageControlRow(t, tt, center, space3, "再听一遍", "结束练习")
					focusPageNear(t, "completion action height", row.H, heightLarge)
					return
				}
				primary, ok := tt.AccessByRole(ui.RoleButton, primaryLabel)
				if !ok {
					t.Fatalf("missing primary action: %+v", primary)
				}
				if scene == "shadow-feedback" {
					focusPageControlRow(t, tt, center, space2, "播放原音", "再读一遍", "回放我的录音", "对比播放")
				} else if strings.HasPrefix(scene, "dictation") {
					focusPageControlRow(t, tt, center, space2, "播放原句", primaryLabel)
				} else {
					focusPageNear(t, "primary action center", primary.Bounds.X+primary.Bounds.W/2, center)
				}
				focusPageNear(t, "primary action height", primary.Bounds.H, heightLarge)
				controls := append([]string{"上一句"}, secondary...)
				if scene != "dictation-feedback" {
					controls = append(controls, "下一句")
				}
				if scene == "watch" {
					controls = append(controls, "重听本句")
				}
				for _, label := range controls {
					control, ok := tt.AccessByRole(ui.RoleButton, label)
					if !ok {
						t.Fatalf("missing control %q", label)
					}
					focusPageNear(t, label+" alignment", control.Bounds.Y+control.Bounds.H/2, primary.Bounds.Y+primary.Bounds.H/2)
				}
				toggle, toggleOK := tt.AccessByRole(ui.RoleToggleButton, "显示译文")
				bookmark, bookmarkOK := tt.AccessByRole(ui.RoleToggleButton, "收藏本句")
				rate, rateOK := tt.AccessByRole(ui.RoleMenuButton, "播放速度 1.75×")
				if !toggleOK || !bookmarkOK || !rateOK ||
					toggle.Bounds.X+toggle.Bounds.W > primary.Bounds.X ||
					bookmark.Bounds.X+bookmark.Bounds.W > primary.Bounds.X ||
					rate.Bounds.X < primary.Bounds.X+primary.Bounds.W {
					t.Fatal("icons must stay left of the centered transport and buttons right of it")
				}
				focusPageNear(t, "translation alignment", toggle.Bounds.Y+toggle.Bounds.H/2, primary.Bounds.Y+primary.Bounds.H/2)
				focusPageNear(t, "bookmark alignment", bookmark.Bounds.Y+bookmark.Bounds.H/2, primary.Bounds.Y+primary.Bounds.H/2)
				next, _ := tt.AccessByRole(ui.RoleButton, "下一句")
				for _, label := range secondary {
					if strings.HasPrefix(scene, "shadow") {
						break
					}
					control, _ := tt.AccessByRole(ui.RoleButton, label)
					if label == "查看原句" || label == "重新听写" {
						// Answer actions are icons: they sit with the other icons,
						// left of the centered transport.
						if control.Bounds.W != heightLarge || control.Bounds.X+control.Bounds.W > primary.Bounds.X {
							t.Fatalf("%q must be a left-hand icon: %+v", label, control.Bounds)
						}
						continue
					}
					if control.Bounds.X < next.Bounds.X+next.Bounds.W {
						t.Fatalf("%q overlaps centered transport at the widest rate label", label)
					}
				}
			})
		}
	}
}

func TestFocusPageDefaultStartPauseResume(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusPageApp(t)
			tt := ui.NewTester(a.view, size[0], size[1])
			if !tt.HasText(a.segment().Text) || !tt.HasText("第 2 / 5 句") {
				t.Fatal("focus must show its one current sentence and local count")
			}
			focusPageLacks(t, tt, a.segment().Translation, a.item().Episode.Segments[0].Text,
				"字幕搜索", "播放位置", "单句循环", "AB 循环", "生词本", "已下载", "播放列表", "查看上下文", "查词", "更多")
			for _, control := range []struct {
				label string
				role  ui.Role
			}{{"继续练习", ui.RoleButton}, {"下一句", ui.RoleButton}, {"语法分析", ui.RoleButton}} {
				node, ok := tt.AccessByRole(control.role, control.label)
				if !ok || node.Bounds.Y < 0 || node.Bounds.Y+node.Bounds.H > float32(size[1]) {
					t.Fatalf("%q is not visible at %v: %+v", control.label, size, node)
				}
			}
			for _, scope := range []string{"普通", "专注"} {
				if node, ok := tt.Find(scope); !ok || node.Y < 0 || node.Y+node.H > 80 || node.X+node.W > float32(size[0]) {
					t.Fatalf("scope switch %q is not at the top right of %v: %+v", scope, size, node)
				}
			}
			focusPageClick(t, tt, "继续练习")
			if !a.player.Playing() {
				t.Fatal("start must use the native transport")
			}
			focusPageClick(t, tt, "暂停")
			if a.player.Playing() || !tt.HasText("继续练习") {
				t.Fatal("pause must expose resume, not a second start")
			}
			focusPageClick(t, tt, "继续练习")
			if !a.player.Playing() {
				t.Fatal("resume did not play")
			}
			focusPageClick(t, tt, "暂停")
		})
	}
}

func TestFocusPageExplicitEntryExitRetainsPlayerAndDraft(t *testing.T) {
	a := focusPageApp(t)
	a.exitFocus()
	p := a.player
	tt := ui.NewTester(a.view, 1120, 760)
	focusPageClick(t, tt, "专注")
	if a.page != pageFocus || a.player != p || p.Playing() {
		t.Fatal("explicit entry must reuse the paused native player")
	}
	a.setMode(study.Dictation)
	a.seek(2, false)
	a.seekToPosition(11.25)
	a.answer = "a preserved synthetic draft"
	a.saveDraft()
	position := a.item().Session.Position
	tt.Frame()
	focusPageClick(t, tt, "普通")
	if a.page != pageStudy || a.player != p || a.answer != "a preserved synthetic draft" || a.item().Session.Position != position {
		t.Fatal("exit must retain the same player, position and draft")
	}
	focusPageClick(t, tt, "专注")
	if a.page != pageFocus || a.player != p || a.segment().ID != "3" || a.answer != "a preserved synthetic draft" {
		t.Fatal("resume must reopen the same sentence and draft")
	}
}

func TestFocusPageDictationPrivacyGradingAndPassNext(t *testing.T) {
	a := focusPageApp(t)
	a.setMode(study.Dictation)
	tt := ui.NewTester(a.view, 1120, 760)
	expected := a.segment().Text
	focusPageLacks(t, tt, expected, a.segment().Translation)
	focusPageLacks(t, tt, "查词", "查看上下文", "语法分析")
	a.openFocusAuxiliary("segmentation")
	tt.Frame()
	focusPageLacks(t, tt, expected)
	focusPageClick(t, tt, "返回练习")
	focusPageClick(t, tt, "第 1 个词")
	tt.Type("a deliberately wrong answer")
	focusPageClick(t, tt, "检查答案")
	if a.grade == nil || a.dictationPassed() || !tt.HasText(expected) {
		t.Fatal("checking must grade the real answer before revealing the key")
	}
	focusPageLacks(t, tt, "通过了，听下一句")
	focusPageClick(t, tt, "重新听写")
	focusPageClick(t, tt, "暂停")
	focusPageLacks(t, tt, expected)
	focusPageClick(t, tt, "第 1 个词")
	tt.Type(expected)
	focusPageClick(t, tt, "检查答案")
	if !a.dictationPassed() || !tt.HasText("文本匹配率 100%") {
		t.Fatal("the matching answer must pass the existing grader")
	}
	focusPageClick(t, tt, "通过了，听下一句")
	if a.segment().ID != "3" || a.grade != nil || a.revealed || a.answer != "" || a.item().Session.Drafts["2"] != expected {
		t.Fatal("pass-next must move once, hide the new key, and retain the previous draft")
	}
	focusPageLacks(t, tt, a.segment().Text, a.segment().Translation)
	a.player.Pause()
}

func TestFocusPageMethodsAndAuxiliariesPreserveTask(t *testing.T) {
	a := focusPageApp(t)
	a.seek(2, false)
	a.seekToPosition(11.25)
	a.answer = "the current synthetic draft"
	a.saveDraft()
	p, position := a.player, a.item().Session.Position
	tt := ui.NewTester(a.view, 1120, 760)
	focusPageClick(t, tt, "显示译文")
	if !tt.HasText(a.segment().Translation) {
		t.Fatal("explicit translation did not open")
	}
	focusPageClick(t, tt, "显示译文")
	focusPageLacks(t, tt, a.segment().Translation)
	for _, open := range []func(){
		func() { a.openFocusAuxiliary("segmentation") },
		func() { a.openFocusAuxiliary("grammar") },
	} {
		open()
		tt.Frame()
		if a.player != p || a.focus.Auxiliary == "" {
			t.Fatal("auxiliary must use existing task and player")
		}
		focusPageClick(t, tt, "返回练习")
		if a.segment().ID != "3" || a.item().Session.Position != position || a.answer != "the current synthetic draft" || a.player != p {
			t.Fatal("auxiliary return changed the sentence, position or draft")
		}
	}
	for _, mode := range offeredModes() {
		focusPageClick(t, tt, mode.name)
		if a.item().Session.Mode != mode.value || a.answer != "the current synthetic draft" || a.segment().ID != "3" || a.player != p {
			t.Fatalf("method %s lost shared session state", mode.name)
		}
		focusPageLacks(t, tt, "查看上下文", "查词")
	}
}

func TestFocusPageShadowUsesRecordingAndGradingFlow(t *testing.T) {
	if !shadowSupported {
		t.Skip("native shadowing is not supported on this platform")
	}
	a := focusPageApp(t)
	useShadowFixtures(t, a)
	a.exitFocus()
	a.item().Episode.Segments[1].Text = "Spoken line."
	a.enterFocus()
	a.setMode(study.Shadow)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Key(0, ui.KeySpace)
	if !a.player.Playing() || a.shadow.stage != shadowIdle {
		t.Fatal("space should play only the original")
	}
	tt.Key(0, ui.KeySpace)
	if a.player.Playing() {
		t.Fatal("space should pause the original")
	}
	focusVideoScreenshot(t, tt, "focus-shadow-idle", [2]int{1120, 760})
	tt.Key(0, ui.KeyR)
	if a.shadow.stage != shadowListening || !a.player.Playing() {
		t.Fatal("shadow action must play the actual original before recording")
	}
	a.player.Pause()
	a.beginRecording()
	if a.shadow.rec == nil || a.shadow.stage != shadowRecording {
		t.Fatalf("fixture recording did not open: %s", a.err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyR)
	if a.shadow.stage != shadowDone || a.shadow.speech == nil || !gradePassed(&a.shadow.speech.Grade) || a.shadow.file == "" {
		t.Fatalf("recording result was not graded through the existing flow: %+v; %s", a.shadow, a.err)
	}
	for _, label := range []string{"准确度", "流利度", "完整度", "回放我的录音", "对比播放", "再读一遍", "读对了，跟读下一句"} {
		if !tt.HasText(label) {
			t.Fatalf("missing supported shadow action/result %q", label)
		}
	}
	focusPageLacks(t, tt, "Spoken line.", "你说的：“Spoken line.”")
	for _, size := range [][2]int{{1120, 760}, {1340, 900}} {
		view := ui.NewTester(a.view, size[0], size[1])
		replay, replayOK := view.Find("回放我的录音")
		compare, compareOK := view.Find("对比播放")
		prev, prevOK := view.Find("上一句")
		next, nextOK := view.Find("下一句")
		if !replayOK || !compareOK || !prevOK || !nextOK || replay.X < prev.X+prev.W || compare.X < replay.X+replay.W || next.X < compare.X+compare.W || replay.Y != compare.Y {
			t.Fatalf("recording actions are outside the main transport at %v: prev=%+v, replay=%+v, compare=%+v, next=%+v", size, prev, replay, compare, next)
		}
		focusVideoScreenshot(t, view, "focus-shadow-playback", size)
	}
	tt.Key(0, ui.KeyS)
	if a.shadow.stage != shadowDone {
		t.Fatal("recording replay discarded feedback")
	}
	focusPageClick(t, tt, "对比播放")
	if a.shadow.stage != shadowComparing || !a.player.Playing() {
		t.Fatal("comparison must start the shared original/recording flow")
	}
	a.resetShadow()
	a.player.Pause()
}

func TestFocusPageVideoToggleKeepsNativePlayer(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is needed to generate a synthetic native video fixture")
	}
	a := focusPageApp(t)
	a.exitFocus()
	media := filepath.Join(t.TempDir(), "synthetic-focus-video.mp4")
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "testsrc=size=160x90:rate=10:duration=2", "-pix_fmt", "yuv420p", "-c:v", "libx264", media).CombinedOutput(); err != nil {
		t.Fatalf("generate synthetic video: %v: %s", err, out)
	}
	a.player.Close()
	a.player, err = playback.Open(media)
	if err != nil {
		t.Fatal(err)
	}
	p := a.player
	a.playerOpened = time.Now()
	// The generated video is only two seconds; use its actual sentence range.
	a.item().Episode.Segments = []study.Segment{{ID: "video", Start: 0, End: 2, Text: "Synthetic video sentence."}}
	a.item().Session.SegmentID = "video"
	a.item().Session.Position = 0
	a.enterFocus()
	defaultView := ui.NewTester(a.view, 1340, 900)
	if _, ok := defaultView.Find("英语原声媒体"); !ok || !a.focus.Video {
		t.Fatal("a video episode must show its video on focus entry")
	}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a.setMode(study.Watch)
		tt := ui.NewTester(a.view, size[0], size[1])
		if !a.focus.Video {
			focusPageClick(t, tt, "展开视频")
		}
		if _, ok := tt.Find("英语原声媒体"); !ok || !a.focus.Video || a.player != p {
			t.Fatal("expanded video is not shown")
		}
		focusPageClick(t, tt, "收起视频")
		if _, ok := tt.Find("专注媒体载入"); !ok {
			t.Fatal("collapsed video must still build the same native transport to become ready")
		}
		focusPageClick(t, tt, "展开视频")
		if !a.focus.Video || a.player != p {
			t.Fatal("expanding video recreated the player")
		}
		for _, mode := range []study.Mode{study.Watch, study.Dictation, study.Shadow} {
			a.setMode(mode)
			tt.Frame()
			r, ok := tt.Find("英语原声媒体")
			if !ok || r.H < 220 {
				t.Fatalf("expanded video is missing or still thumbnail-sized: %+v", r)
			}
			focusPageNear(t, "landscape video aspect ratio", r.W, r.H*stageRatio)
			focusPageNear(t, "landscape video center", r.X+r.W/2, float32(size[0])/2)
			replayLabel := "重听本句"
			if mode == study.Dictation {
				replayLabel = "播放原句"
			}
			if mode == study.Shadow {
				replayLabel = "播放原音"
			}
			for _, control := range []struct {
				label string
				role  ui.Role
			}{{"上一句", ui.RoleButton}, {replayLabel, ui.RoleButton}, {"下一句", ui.RoleButton}, {"收起视频", ui.RoleToggleButton}} {
				info, ok := tt.AccessByRole(control.role, control.label)
				if !ok || info.Bounds.Y < r.Y+r.H || info.Bounds.Y+info.Bounds.H > float32(size[1]) {
					t.Fatalf("video pushes %q outside first screen: %+v", control.label, info.Bounds)
				}
			}
			if mode == study.Watch {
				focusVideoScreenshot(t, tt, "native-page", size)
			}
		}
		a.setMode(study.Watch)
		tt.Frame()
		chooseMethod(t, a, tt, "关键词盲听")
		if _, ok := tt.Find("英语原声媒体"); !ok || a.player != p || tt.HasText("Synthetic video sentence.") {
			t.Fatal("keyword blind listening must retain the video and conceal the sentence")
		}
		focusVideoScreenshot(t, tt, "focus-keyword-video", size)
		focusPageClick(t, tt, "普通")
		if _, ok := tt.Find("英语原声媒体"); !ok || a.player != p || tt.HasText("Synthetic video sentence.") {
			t.Fatal("returning to playback must retain keyword blindness and video")
		}
		focusVideoScreenshot(t, tt, "study-keyword-video", size)
		chooseMethod(t, a, tt, "完全盲听")
		if _, ok := tt.Find("英语原声媒体"); !ok || tt.HasText("听觉空间") || tt.HasText("Synthetic video sentence.") {
			t.Fatal("complete blind listening must keep the video and hide only the sentence")
		}
		focusVideoScreenshot(t, tt, "study-complete-blind-video", size)
		a.enterFocus()
		tt.Frame()
		chooseMethod(t, a, tt, "完全盲听")
		if _, ok := tt.Find("英语原声媒体"); !ok || tt.HasText("听觉空间") || tt.HasText("Synthetic video sentence.") {
			t.Fatal("focus complete blind listening must keep the video")
		}
		focusVideoScreenshot(t, tt, "focus-complete-blind-video", size)
		chooseMethod(t, a, tt, "带字幕听")
		a.enterFocus()
		tt.Frame()
		if _, ok := tt.Find("英语原声媒体"); !ok {
			t.Fatal("focus practice must show a video episode's picture on entry")
		}
		a.setMode(study.Dictation)
		tt.Frame()
		for _, label := range []string{"听音填空", "听音选词", "整句听写"} {
			chooseMethod(t, a, tt, label)
			if _, ok := tt.Find("英语原声媒体"); !ok || a.player != p || tt.HasText("Synthetic video sentence.") {
				t.Fatalf("%s must retain focus video and conceal the answer", label)
			}
		}
		focusPageClick(t, tt, "普通")
		for _, label := range []string{"听音填空", "听音选词", "整句听写"} {
			chooseMethod(t, a, tt, label)
			if _, ok := tt.Find("英语原声媒体"); !ok || a.player != p || tt.HasText("听觉空间") || tt.HasText("Synthetic video sentence.") {
				t.Fatalf("%s must retain playback video and conceal the answer", label)
			}
		}
		if video, ok := tt.Find("英语原声媒体"); !ok || video.H <= 0 || video.W/video.H < stageRatio-.05 || video.W/video.H > stageRatio+.05 {
			t.Fatalf("the playback video must be as tall as its picture, with no band above or below it: %+v", video)
		}
		focusVideoScreenshot(t, tt, "study-dictation-video", size)
		a.enterFocus()
		tt.Frame()
		focusPageClick(t, tt, "收起视频")
		tt.Frame()
		if a.focus.Video || a.player != p || a.item().Session.SegmentID != "video" {
			t.Fatal("collapsing video changed the player or sentence")
		}
	}
}

func TestFocusPageEndScreenReplacesTaskAndOffersReplay(t *testing.T) {
	for _, mode := range []study.Mode{study.Watch, study.Dictation, study.Shadow} {
		t.Run(string(mode), func(t *testing.T) {
			if mode == study.Shadow && !shadowSupported {
				t.Skip("shadowing unsupported")
			}
			a := focusPageApp(t)
			a.setMode(mode)
			a.seek(4, false)
			a.advanceSentence(false)
			tt := ui.NewTester(a.view, 1120, 760)
			if !a.focus.Finished || a.player.Playing() || !tt.HasText("整集已听完") {
				t.Fatal("the end must show the end screen without autoplay")
			}
			focusPageLacks(t, tt, a.segment().Text, "第 1 个词", "跟读本句", "语音纠正断句", "下一句", "已掌握", "继续下一段")
			focusPageClick(t, tt, "再听一遍")
			if a.index() != 0 || a.focus.Finished || !a.player.Playing() {
				t.Fatal("replay must restart the episode on the same transport")
			}
			a.player.Pause()
		})
	}
}

func TestFocusPageEndScreenAtPendingAndEOF(t *testing.T) {
	for _, pending := range []bool{false, true} {
		t.Run(fmt.Sprintf("pending=%t", pending), func(t *testing.T) {
			a := focusPageApp(t)
			if pending {
				a.item().Episode.Pending = &study.Pending{Done: 27, Total: 60, Language: "en"}
			}
			a.seek(4, true)
			a.player.Seek(seconds(27))
			a.seekSettles = time.Time{}
			tt := ui.NewTester(a.view, 1120, 760)
			if !a.focus.Finished || a.player.Playing() || a.item().Session.Position != 27 {
				t.Fatal("decoder EOF must end and pause the episode")
			}
			status := "可以从头再练一遍，或回到整集。"
			if pending {
				status = "后面的字幕还在准备，准备好后可以继续练习。"
			}
			if !tt.HasText(status) {
				t.Fatal("the end screen must distinguish pending recognition from the episode's end")
			}
			focusPageClick(t, tt, "结束练习")
			if a.page != pageStudy {
				t.Fatal("ending focus must return to the normal page")
			}
		})
	}
}

func TestFocusPageNativeScreenshots(t *testing.T) {
	dir := os.Getenv("EARLOOP_FOCUS_PAGE_SCREENSHOT_DIR")
	if dir == "" {
		t.Skip("EARLOOP_FOCUS_PAGE_SCREENSHOT_DIR is not set")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, scene := range []string{"listening", "dictation", "dictation-feedback", "shadow", "shadow-feedback", "completion"} {
			t.Run(fmt.Sprintf("%s-%dx%d", scene, size[0], size[1]), func(t *testing.T) {
				a, _, _ := focusPageLayoutScene(t, scene)
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.Frame()
				f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%dx%d.png", strings.ToLower(scene), size[0], size[1])))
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

// The scope switch sits at the same place on the playback page and the focus
// page, so the header does not jump when the learner changes scope.
func TestFocusPageHeaderMatchesPlaybackPage(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, bar := range []ui.TitleBar{{}, macBar} {
			t.Run(fmt.Sprintf("%dx%d/left=%v", size[0], size[1], bar.Left), func(t *testing.T) {
				a := focusPageApp(t)
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.SetTitleBar(bar)
				tt.Frame()
				focus, ok := tt.Find("专注")
				if !ok {
					t.Fatal("missing scope switch on the focus page")
				}
				focusPageClick(t, tt, "普通")
				tt.Frame()
				tt.Advance(300 * time.Millisecond)
				playback, ok := tt.Find("专注")
				if !ok {
					t.Fatal("missing scope switch on the playback page")
				}
				focusPageNear(t, "scope switch Y", focus.Y, playback.Y)
				focusPageNear(t, "scope switch height", focus.H, playback.H)
			})
		}
	}
}

func TestFocusPageHeaderNavigation(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusPageApp(t)
			a.seek(2, false)
			a.seekToPosition(11.25)
			a.answer = "navigation draft"
			a.saveDraft()
			p, segment, position := a.player, a.item().Session.SegmentID, a.item().Session.Position
			tt := ui.NewTester(a.view, size[0], size[1])
			checkHeader := func(backLabel, title string) {
				t.Helper()
				heading, titleOK := tt.Find(title)
				if backLabel == "" {
					// The practice itself carries no title.
					if titleOK {
						t.Fatalf("the practice header must have no title: %+v", heading)
					}
					return
				}
				back, ok := tt.AccessByRole(ui.RoleButton, backLabel)
				if !ok || !titleOK || back.Bounds.X >= float32(size[0])/4 || back.Bounds.Y < 0 || back.Bounds.Y+back.Bounds.H > 80 || heading.X <= back.Bounds.X+back.Bounds.W {
					t.Fatalf("back/title not in the top-left navigation row: %+v / %+v", back.Bounds, heading)
				}
				focusPageNear(t, "navigation title alignment", heading.Y+heading.H/2, back.Bounds.Y+back.Bounds.H/2)
			}
			checkHeader("", "专注练习")
			for _, tool := range []struct{ action, title, scene string }{
				{"语法分析", "语法分析", "grammar"},
			} {
				focusPageClick(t, tt, tool.action)
				checkHeader("返回练习", tool.title)
				if _, ok := tt.AccessByRole(ui.RoleButton, "返回整集"); ok {
					t.Fatal("tool page exposes competing parent-level back actions")
				}
				if dir := os.Getenv("EARLOOP_FOCUS_PAGE_SCREENSHOT_DIR"); dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
					f, err := os.Create(filepath.Join(dir, fmt.Sprintf("navigation-%s-%dx%d.png", tool.scene, size[0], size[1])))
					if err != nil {
						t.Fatal(err)
					}
					err = png.Encode(f, tt.Image())
					closeErr := f.Close()
					if err != nil || closeErr != nil {
						t.Fatalf("save navigation screenshot: %v %v", err, closeErr)
					}
				}
				focusPageClick(t, tt, "返回练习")
				tt.Frame()
				checkHeader("", "专注练习")
				if a.page != pageFocus || a.focus.Auxiliary != "" || a.player != p || a.item().Session.SegmentID != segment || a.item().Session.Position != position || a.answer != "navigation draft" {
					t.Fatal("tool back navigated out of practice or changed its task")
				}
			}
			focusPageClick(t, tt, "普通")
			if a.page != pageStudy || a.player != p || a.answer != "navigation draft" || a.item().Session.Position != position {
				t.Fatal("parent back lost the shared player/draft/position")
			}
		})
	}
}
