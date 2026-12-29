package main

import (
	"testing"

	"earloop/internal/tools"
)

func TestFilterEntries(t *testing.T) {
	all := tools.MirrorEntries()

	gotAll, err := filterEntries(all, "all", "")
	if err != nil || len(gotAll) != len(all) {
		t.Fatalf("scope=all: len=%d err=%v, want %d", len(gotAll), err, len(all))
	}

	models, err := filterEntries(all, "models", "")
	if err != nil || len(models) != 11 {
		t.Fatalf("scope=models: len=%d err=%v, want 11", len(models), err)
	}
	for _, e := range models {
		if e.Category != "models" {
			t.Errorf("unexpected non-model entry: %s", e.Key)
		}
	}

	byKey, err := filterEntries(all, "all", "models/whisper/ggml-base-q5_1.bin,tools/bun/v1.4.5/bun-darwin-aarch64.zip")
	if err != nil || len(byKey) != 2 {
		t.Fatalf("key filter: len=%d err=%v, want 2", len(byKey), err)
	}

	if _, err := filterEntries(all, "invalid", ""); err == nil {
		t.Fatal("expected error for invalid scope")
	}
}
