package desktop

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestFocusPageTranslationSwitchPersistsAcrossTasks(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusPageApp(t)
			tt := ui.NewTester(a.view, size[0], size[1])
			checkTranslation := func(on bool) {
				t.Helper()
				toggle, ok := tt.AccessByRole(ui.RoleToggleButton, "显示译文")
				if !ok || toggle.Checked != on {
					t.Fatalf("translation switch lost its setting: %+v", toggle)
				}
				if text := a.segment().Translation; text == "" || tt.HasText(text) != on {
					t.Fatalf("switch does not control current sentence translation: %q", text)
				}
			}
			checkTranslation(false)
			focusPageClick(t, tt, "显示译文")
			checkTranslation(true)
			focusTranslationScreenshot(t, tt, "translation-on", size)
			first := a.segment().ID
			focusPageClick(t, tt, "下一句")
			if a.segment().ID == first {
				t.Fatal("next did not change the practice sentence")
			}
			checkTranslation(true)
			focusTranslationScreenshot(t, tt, "translation-next", size)
			focusPageClick(t, tt, "上一句")
			checkTranslation(true)
			for _, mode := range offeredModes() {
				focusPageClick(t, tt, mode.name)
				checkTranslation(true)
			}
			focusPageClick(t, tt, "观看聆听")
			focusPageClick(t, tt, "显示译文")
			checkTranslation(false)
			focusPageClick(t, tt, "下一句")
			checkTranslation(false)
			focusPageClick(t, tt, "显示译文")
			checkTranslation(true)
			for range 3 {
				if a.item().Session.Practice.Completed {
					break
				}
				focusPageClick(t, tt, "下一句")
			}
			if !a.item().Session.Practice.Completed {
				t.Fatal("fixture did not reach the range end")
			}
			focusPageClick(t, tt, "继续下一段")
			checkTranslation(true)
		})
	}
}

func TestFocusPageTranslationSwitchRefreshesArrivingTranslations(t *testing.T) {
	for _, grouped := range []bool{false, true} {
		t.Run(fmt.Sprintf("grouped=%t", grouped), func(t *testing.T) {
			var a *app
			if grouped {
				a = completeSentenceApp(t)
			} else {
				a = focusPageApp(t)
			}
			a.exitFocus()
			a.prefs.AutoTranslate = false
			ep := &a.item().Episode
			for i := range ep.Segments {
				ep.Segments[i].Translation = ""
			}
			a.enterFocus()
			before := a.segment()
			spans := append([]study.PracticeSpan(nil), a.item().Session.FocusSpans...)
			first, last := a.sentenceBounds()
			ids, translations := make([]string, last-first+1), make([]string, last-first+1)
			for i := range ids {
				ids[i] = ep.Segments[first+i].ID
				translations[i] = fmt.Sprintf("第%d块译文", i+1)
			}
			tt := ui.NewTester(a.view, 1120, 760)
			focusPageClick(t, tt, "显示译文")
			if !tt.HasText("本句暂无译文") {
				t.Fatal("missing translation must leave the switch usable and explain the absence")
			}
			if grouped {
				if len(ids) < 2 {
					t.Fatal("fixture must exercise a multi-cue prompt")
				}
				half := len(ids) / 2
				a.applyTranslations(ep.ID, ep.TranscriptVersion, ids[:half], translations[:half])
				tt.Frame()
				if !tt.HasText("本句暂无译文") || tt.HasText(strings.Join(translations[:half], " ")) {
					t.Fatal("partial cue translations masquerade as a complete prompt translation")
				}
			}
			a.applyTranslations(ep.ID, ep.TranscriptVersion, ids, translations)
			tt.Frame()
			toggle, ok := tt.AccessByRole(ui.RoleToggleButton, "显示译文")
			if !ok || !toggle.Checked || !tt.HasText(strings.Join(translations, " ")) || tt.HasText("本句暂无译文") {
				t.Fatal("arriving translation was not shown without toggling again")
			}
			after := a.segment()
			if after.ID != before.ID || after.Text != before.Text || after.Start != before.Start || after.End != before.End || !reflect.DeepEqual(a.item().Session.FocusSpans, spans) {
				t.Fatal("translation arrival changed frozen words, identity or audio boundaries")
			}
		})
	}
}

func focusTranslationScreenshot(t *testing.T, tt *ui.Tester, scene string, size [2]int) {
	t.Helper()
	dir := os.Getenv("EARLOOP_FOCUS_PAGE_SCREENSHOT_DIR")
	if dir == "" {
		return
	}
	tt.Advance(250 * time.Millisecond)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%dx%d.png", scene, size[0], size[1])))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, tt.Image())
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("save translation screenshot: %v %v", err, closeErr)
	}
}
