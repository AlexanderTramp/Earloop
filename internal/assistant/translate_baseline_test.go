package assistant

import (
	"strings"
	"testing"
)

func TestDefaultOnlineTranslationKeepsTheOldProtocol(t *testing.T) {
	r := Request{Kind: "translate_batch", Lines: []string{"Hello.", "Bye."}}
	system, user, err := prompt(r)
	if err != nil {
		t.Fatal(err)
	}
	if system != subtitleTranslationPrompt || user != `["Hello.","Bye."]` {
		t.Fatalf("default prompt changed: %q %q", system, user)
	}
}

func TestOfflineTranslationPromptStaysPlainText(t *testing.T) {
	system, user, err := prompt(Request{Kind: "translate_subtitle", Lines: []string{"The bank may cut rates."}})
	if err != nil || system != "" || !strings.HasPrefix(user, "请将以下字幕翻译成简体中文。") ||
		!strings.HasSuffix(user, "\n\nThe bank may cut rates.") {
		t.Fatalf("offline prompt changed: %q %q %v", system, user, err)
	}
}
