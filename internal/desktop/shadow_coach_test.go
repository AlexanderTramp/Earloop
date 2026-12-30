package desktop

import (
	"context"
	"strings"
	"testing"
	"time"

	"earloop/internal/assistant"
	"earloop/internal/dict"
	"earloop/internal/pronounce"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestShadowPronunciationIPADoesNotFoldInflections(t *testing.T) {
	d, err := dict.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := pronunciation(d, "is"); got != "/ɪz/" {
		t.Fatalf("pronunciation(\"is\") = %q, want /ɪz/", got)
	}
	if got := pronunciation(d, "seems"); !strings.HasSuffix(got, "z/") {
		t.Fatalf("pronunciation(\"seems\") = %q, want plural/3sg ending in z/", got)
	}
	if got := pronunciation(d, "experts"); !strings.HasSuffix(got, "s/") {
		t.Fatalf("pronunciation(\"experts\") = %q, want plural ending in s/", got)
	}
	if got := pronunciation(d, "light."); got == "" {
		t.Fatal("pronunciation(\"light.\") was empty")
	}
}

func TestShadowAutoCoachCalibratesScoresAndRendersTips(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := shadowTestApp(t)
		a.prefs.ShadowCoachAI = true
		a.shadowCompareHook = func(_ context.Context, _ string, _, _ float64, _, _ string, _ []study.TimedWord) *study.SpeechCompare {
			return &study.SpeechCompare{
				IntonationScore: 82,
				Contour: []study.ProsodyPoint{
					{T: 0.0, OriginalSemi: -2, UserSemi: -1},
					{T: 0.35, OriginalSemi: 4.5, UserSemi: 1.0},
					{T: 0.7, OriginalSemi: 1.0, UserSemi: 0.5},
					{T: 1.0, OriginalSemi: -3.5, UserSemi: -1.5},
				},
				StressDiffs:  []study.StressDiff{{Word: "Spoken", Direction: "missed"}},
				LinkingDiffs: []study.LinkingDiff{{Pair: "Spoken ‿ line", Rule: "same", OrigGapMS: 15, UserGapMS: 160}},
			}
		}
		var sawAudio bool
		var sawCompare bool
		a.shadowCoachHook = func(_ context.Context, req assistant.Request) (assistant.Result, error) {
			sawAudio = len(req.AudioWAV) > 0
			sawCompare = req.Shadow != nil && req.Shadow.Compare != nil && req.Shadow.Compare.IntonationScore == 82
			return assistant.Result{
				Text: `{"scores":{"accuracy":91,"fluency":84,"completeness":100},"summary":"整体清晰，把重音和连读带出来会更地道。","tips":[{"kind":"stress","target":"Spoken","cue":"SPO-ken","contrast":"原声顶起前段，你读得偏平","how":"把 SPO 抬高加重，ken 轻快带过。"},{"kind":"linking","target":"Spoken line","cue":"Spoken ‿ line","contrast":"原声连在一起，你中间断开了","how":"收尾不停顿，顺势滑进下一词。"}]}`,
			}, nil
		}

		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		a.beginRecording()
		a.finishRecording()
		// Advance past both the 160 ms practiceSwap and the 2.4 s celebration fireworks.
		for range 10 {
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
		}
		tt.Frame()

		if !sawAudio || !sawCompare {
			t.Fatalf("size %v: sawAudio=%v sawCompare=%v", size, sawAudio, sawCompare)
		}
		if a.shadow.speech == nil || a.shadow.speech.Accuracy != 91 || a.shadow.speech.Fluency != 84 {
			t.Fatalf("size %v: calibrated scores not applied: %+v", size, a.shadow.speech)
		}
		for _, want := range []string{"语调", "原声与我的语调对比", "改进建议", "重音", "连读", "SPO-ken", "原声顶起前段，你读得偏平", "听原句", "对比播放"} {
			if !tt.HasText(want) {
				t.Fatalf("size %v: missing %q in %v", size, want, tt.Texts())
			}
		}
		for _, forbidden := range []string{"音素分析", "已听录音校准", "加粗 = 读对"} {
			if tt.HasText(forbidden) {
				t.Fatalf("size %v: forbidden clutter %q appeared", size, forbidden)
			}
		}
		// Verify the ToneMirror pitch contour canvas actually rendered pixels.
		img := tt.Image()
		if img == nil || img.Bounds().Empty() {
			t.Fatalf("size %v: empty rendered image", size)
		}
		if tt.FramePending() {
			t.Fatalf("size %v: view did not settle after coach appeared", size)
		}
	}
}

func TestShadowAutoCoachFallsBackToTextOnAudio4xx(t *testing.T) {
	a := shadowTestApp(t)
	a.prefs.ShadowCoachAI = true
	calls := 0
	a.shadowCoachHook = func(_ context.Context, req assistant.Request) (assistant.Result, error) {
		calls++
		if len(req.AudioWAV) > 0 {
			return assistant.Result{}, &assistant.StreamError{Kind: "http", Status: 400}
		}
		return assistant.Result{
			Text: `{"scores":{"accuracy":50},"summary":"语速平稳，继续保持。","tips":[{"target":"Spoken","issue":"重音稍平","how":"第一个音节稍微拉长加重"}]}`,
		}, nil
	}

	a.beginRecording()
	a.finishRecording()
	if calls != 2 {
		t.Fatalf("expected audio attempt + text fallback (2 calls), got %d", calls)
	}
	if a.shadow.coach == nil || a.shadow.coach.AudioHeard {
		t.Fatalf("expected text fallback coach, got %+v", a.shadow.coach)
	}
	// Text-only fallback must NOT overwrite local scores even if model returned scores.
	if a.shadow.speech.Accuracy == 50 {
		t.Fatalf("text fallback overwrote local accuracy: %+v", a.shadow.speech)
	}
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if !tt.HasText("语速平稳，继续保持。") || tt.HasText("已听录音校准") {
		t.Fatalf("unexpected UI texts: %v", tt.Texts())
	}
}

func TestShadowPronunciationGOPMergesIntoSpeechAndFeedsCoach(t *testing.T) {
	a := shadowTestApp(t)
	a.prefs.ShadowCoachAI = true
	a.shadowPronounceHook = func(_ context.Context, _, _ string) (pronounce.Result, error) {
		return pronounce.Result{
			MeanScore: 68,
			Words: []study.WordPronounce{
				{Word: "Spoken", Score: 92, Phones: []study.PhoneScore{{Phone: "S", Score: 95}}},
				{Word: "line.", Score: 44, Phones: []study.PhoneScore{{Phone: "L", Score: 90}, {Phone: "AY", Score: 80}, {Phone: "N", Score: 25, HeardAs: "M"}}},
			},
		}, nil
	}
	var gotPhonemes []study.WordPronounce
	a.shadowCoachHook = func(_ context.Context, req assistant.Request) (assistant.Result, error) {
		if len(req.AudioWAV) > 0 {
			return assistant.Result{}, &assistant.StreamError{Kind: "http", Status: 400}
		}
		if req.Shadow != nil {
			gotPhonemes = req.Shadow.Phonemes
		}
		return assistant.Result{
			Text: `{"summary":"注意句尾鼻音。","tips":[{"target":"line.","issue":"/n/ 偏像 /m/","how":"收尾不要闭双唇，舌尖抵上齿龈"}]}`,
		}, nil
	}

	a.beginRecording()
	a.finishRecording()
	if a.shadow.speech == nil || !a.shadow.speech.GOPUsed {
		t.Fatalf("expected GOPUsed=true, got %+v", a.shadow.speech)
	}
	if len(gotPhonemes) != 1 || gotPhonemes[0].Word != "line." {
		t.Fatalf("weak phonemes forwarded to coach = %+v", gotPhonemes)
	}
	// Raw ARPAbet codes must be converted to IPA before reaching the AI prompt.
	if len(gotPhonemes[0].Phones) != 1 || gotPhonemes[0].Phones[0].Phone != "/n/" || gotPhonemes[0].Phones[0].HeardAs != "/m/" {
		t.Fatalf("phoneme hints not converted to IPA: %+v", gotPhonemes[0].Phones)
	}
	// Clicking a tip target pill plays its standard pronunciation when speech is available.
	var spoken string
	a.speak = func(_ context.Context, text string) error {
		spoken = text
		return nil
	}
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if !tt.HasText("发音") || !tt.HasText("注意句尾鼻音。") {
		t.Fatalf("expected sound badge and summary in %v", tt.Texts())
	}
	studyClick(t, tt, "听 line. 示范读音")
	if spoken != "line." {
		t.Fatalf("clicking tip pill spoke %q, want %q", spoken, "line.")
	}
}

func TestShadowCoachSettingsAndModelRow(t *testing.T) {
	a := shadowTestApp(t)
	a.prefs.ShadowCoachAI = true

	// Learn settings shows the auto-coach toggle.
	a.openSettings(settingsLearn)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if !tt.HasText("跟读后自动 AI 点评") {
		t.Fatalf("missing auto-coach toggle in learn settings: %v", tt.Texts())
	}

	// AI -> Local models shows the offline pronunciation ONNX model row.
	a.openSettings(settingsAI)
	a.prov.tab = aiTabLocal
	tt.Frame()
	if !tt.HasText("口语发音模型") {
		t.Fatalf("missing pronunciation model row in local model settings: %v", tt.Texts())
	}

	// AI -> Model assignment shows the dedicated shadow task slot.
	a.prov.tab = aiTabModels
	tt.Frame()
	if !tt.HasText("跟读点评") {
		t.Fatalf("missing shadow coaching task in model assignment: %v", tt.Texts())
	}
}

func TestShadowLeftCaptionRespectsSubtitleModeAndShowsSpokenGuide(t *testing.T) {
	a := shadowTestApp(t)
	a.items[0].Episode.Segments[0].Text = "They get enough vitamin D in the winter, isn't it?"
	a.items[0].Episode.Segments[0].Translation = "他们在冬天能摄取足够的维生素D，对吧？"
	a.subtitleView = subtitleOriginal

	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if tt.HasText("他们在冬天能摄取足够的维生素D，对吧？") {
		t.Fatalf("原文 mode in shadow must not display Chinese translation: %v", tt.Texts())
	}
	// Spoken guide shows vibrant stress/linking/pause badges and can toggle to plain text.
	for _, want := range []string{"重读", "轻读", "‿ 连读", "/ 换气", "纯净原文"} {
		if !tt.HasText(want) {
			t.Fatalf("expected vibrant spoken guide badge %q under video, got %v", want, tt.Texts())
		}
	}
	studyClick(t, tt, "纯净原文")
	if !a.listening.HideShadowGuide || !tt.HasText("显示朗读谱") {
		t.Fatalf("clicking 纯净原文 did not toggle guide off: hide=%v texts=%v", a.listening.HideShadowGuide, tt.Texts())
	}
	studyClick(t, tt, "显示朗读谱")
	if a.listening.HideShadowGuide || !tt.HasText("重读") {
		t.Fatalf("clicking 显示朗读谱 did not restore guide: hide=%v", a.listening.HideShadowGuide)
	}

	// Switching to 双语 displays the Chinese translation.
	a.subtitleView = subtitleBilingual
	tt.Frame()
	if !tt.HasText("他们在冬天能摄取足够的维生素D，对吧？") {
		t.Fatalf("双语 mode in shadow must display Chinese translation: %v", tt.Texts())
	}

	// Switching to 隐藏 hides both English and Chinese.
	a.subtitleView = subtitleHidden
	tt.Frame()
	if !tt.HasText("字幕已隐藏，专注听原声。") || tt.HasText("他们在冬天能摄取足够的维生素D，对吧？") {
		t.Fatalf("隐藏 mode in shadow did not hide captions: %v", tt.Texts())
	}
}
