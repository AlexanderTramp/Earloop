package transcribe

import "testing"

func TestLanguageFollowsTheScriptOfTheTitle(t *testing.T) {
	for text, want := range map[string]string{
		"元宇宙批评 · 机核游戏频道":  "zh",
		"S2E2 平凡故事 · 不在场": "zh",
		"Fill Me In":      "en",
		"":                "en",
		"Learn 中":         "en",
	} {
		if got := Language(text); got != want {
			t.Errorf("Language(%q) = %s, want %s", text, got, want)
		}
	}
	if got := Language("Episode 12", "硅谷早知道"); got != "zh" {
		t.Errorf("the show name counts too: %s", got)
	}
}
