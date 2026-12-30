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
	if err != nil || len(models) != 8 {
		t.Fatalf("scope=models: len=%d err=%v, want 8", len(models), err)
	}
	for _, e := range models {
		if e.Category != "models" {
			t.Errorf("unexpected non-model entry: %s", e.Key)
		}
	}

	byKey, err := filterEntries(all, "all", "models/whisper/ggml-small-q5_1.bin,tools/bun/v1.4.5/bun-darwin-aarch64.zip")
	if err != nil || len(byKey) != 2 {
		t.Fatalf("key filter: len=%d err=%v, want 2", len(byKey), err)
	}

	if _, err := filterEntries(all, "invalid", ""); err == nil {
		t.Fatal("expected error for invalid scope")
	}
}

func TestBuildNCEManifest(t *testing.T) {
	m := buildNCEManifest("")
	if m.VisualCommit == "" || len(m.ArchiveURLs) < 2 {
		t.Fatalf("bad visual-nce archive metadata: %+v", m)
	}
	if len(m.Audio) != 556 {
		t.Fatalf("audio count = %d, want 556", len(m.Audio))
	}
	if len(m.Images) == 0 {
		t.Fatal("images empty")
	}
	filtered := buildNCEManifest("nce/audio/NCE1/NCE1.jpg")
	if len(filtered.Audio) != 1 || len(filtered.Images) != 0 {
		t.Fatalf("filtered = audio %d, images %d", len(filtered.Audio), len(filtered.Images))
	}
}

func TestBuildVOALLEManifest(t *testing.T) {
	all := buildVOALLEManifest("")
	if len(all) != 82 {
		t.Fatalf("voa-lle count = %d, want 82", len(all))
	}
	filtered := buildVOALLEManifest("voa-lle:L1:01,voa-lle/l2/01-4XaAE5NRHVM")
	if len(filtered) != 2 {
		t.Fatalf("filtered count = %d, want 2", len(filtered))
	}
}
