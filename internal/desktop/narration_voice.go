package desktop

import (
	"fmt"
	"os"
	"path/filepath"

	"earloop/internal/kokoro"
	"earloop/internal/tools"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Voice ids of the document narration menu: the four local Kokoro voices and
// Microsoft Edge online.
const (
	narrationVoiceHeart   = "af_heart"
	narrationVoiceMichael = "am_michael"
	narrationVoiceEmma    = "bf_emma"
	narrationVoiceGeorge  = "bm_george"
	narrationVoiceEdge    = "edge"
)

var narrationVoiceOrder = []string{
	narrationVoiceHeart, narrationVoiceMichael, narrationVoiceEmma, narrationVoiceGeorge, narrationVoiceEdge,
}

// narrationVoiceChoice maps an empty or unknown preference to af_heart.
func narrationVoiceChoice(voice string) string {
	switch voice {
	case narrationVoiceMichael, narrationVoiceEmma, narrationVoiceGeorge, narrationVoiceEdge:
		return voice
	default:
		return narrationVoiceHeart
	}
}

// narrationVoiceID is the Kokoro speaker id of a voice, or -1 for Microsoft
// Edge online. Empty and unknown voices use af_heart.
func narrationVoiceID(voice string) int {
	switch narrationVoiceChoice(voice) {
	case narrationVoiceMichael:
		return kokoro.SIDMichael
	case narrationVoiceEmma:
		return kokoro.SIDEmma
	case narrationVoiceGeorge:
		return kokoro.SIDGeorge
	case narrationVoiceEdge:
		return -1
	default:
		return kokoro.SIDHeart
	}
}

// narrationVoiceLabel is the learner-facing name of a voice with its accent
// and gender, or the online service's name. Local voices are marked offline
// by the menu itself.
func narrationVoiceLabel(voice string) string {
	switch narrationVoiceChoice(voice) {
	case narrationVoiceMichael:
		return "美式男声 · Michael"
	case narrationVoiceEmma:
		return "英式女声 · Emma"
	case narrationVoiceGeorge:
		return "英式男声 · George"
	case narrationVoiceEdge:
		return "Microsoft Edge 在线"
	default:
		return "美式女声 · Heart"
	}
}

// narrationVoiceMenu is the select button that chooses and saves the document
// narration voice.
func (a *app) narrationVoiceMenu(c *ui.Context, key string) {
	choice := narrationVoiceChoice(a.prefs.NarrationVoice)
	ui.Row(c.Key(key + "-control")).Gap(space2).AlignItems(ui.Center).Children(func() {
		if choice != narrationVoiceEdge {
			caption(c, "Kokoro 离线")
		}
		b := selectButton(c, key, narrationVoiceLabel(choice)).Height(heightLarge).Label("朗读音色").Tooltip("朗读音色")
		b.PopoverMenuButton(func(m *ui.Menu) {
			for _, voice := range narrationVoiceOrder {
				if voice == narrationVoiceEdge {
					m.Separator()
				}
				if m.Item(narrationVoiceLabel(voice)).Radio(choice == voice).Chosen() {
					a.prefs.NarrationVoice = voice
					a.savePreferences()
				}
			}
		})
	})
}

// bundledSherpaPath finds the sherpa-onnx runtime shipped inside the app's
// resources, so a packaged build skips downloading the development fallback.
func bundledSherpaPath() (string, bool) {
	resources, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return "", false
	}
	for _, name := range []string{"libsherpa-onnx-c-api.dylib", "sherpa-onnx-c-api.dll"} {
		path := filepath.Join(resources, "offline-speech", name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Size() > 0 {
			return path, true
		}
	}
	return "", false
}

// narrationModelRow is the one row showing the offline narration model's
// status and action in the document narration card.
func (a *app) narrationModelRow(c *ui.Context) {
	var step learningComponent
	found := false
	for _, candidate := range a.components.steps {
		if candidate.name == tools.KokoroModel {
			step, found = candidate, true
			break
		}
	}
	if !found {
		_, ready := a.toolbox().Find(tools.KokoroModel)
		step = learningComponent{name: tools.KokoroModel, label: "离线朗读模型", ready: ready}
	}
	status := "已就绪"
	switch {
	case step.ready:
		status = "已就绪"
	case step.err != nil:
		status = "准备失败"
	case a.components.busy && step.queued && step.status != "":
		status = step.status
	case a.components.busy && step.queued:
		status = "等待下载"
	default:
		if asset, ok := a.toolbox().Assets[tools.KokoroModel]; ok {
			status = "未安装，约 " + fmt.Sprintf("%d MB", (asset.Size+(1<<20)-1)>>20)
		} else {
			status = "当前系统暂不支持自动安装"
		}
	}
	settingRow(c, "离线朗读模型", status, func() {
		switch {
		case step.ready:
			return
		case a.components.busy && step.queued:
			ui.Column(c).Width(160).Gap(space1).Children(func() {
				if step.status != "" && step.fraction > 0 {
					progressBar(c, step.fraction)
				} else if step.status != "" {
					ui.Spinner(c)
				}
			})
		case step.err != nil:
			if !a.components.busy {
				button(c, "retry-narration-model", "重试", "refresh", secondaryButton).
					Height(heightLarge).Label("重试离线朗读模型").OnClick(func() { a.retryComponent(tools.KokoroModel) })
			}
		default:
			if !a.components.busy {
				if _, ok := a.toolbox().Assets[tools.KokoroModel]; ok {
					button(c, "download-narration-model", "立即下载", "download", secondaryButton).
						Height(heightLarge).Label("下载离线朗读模型").OnClick(func() { a.prepareNarrationComponents() })
				}
			}
		}
	})
}
