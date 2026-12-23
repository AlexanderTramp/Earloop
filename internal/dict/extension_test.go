package dict

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestExtension(t *testing.T, payload any) string {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ext.json.gz")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExtensionAddsWordsAfterTheCoreDictionary(t *testing.T) {
	d := load(t)
	t.Cleanup(UnloadExtension)
	UnloadExtension()
	if ExtensionReady() {
		t.Fatal("extension is ready before it was loaded")
	}
	if _, ok := d.Lookup("Santa"); ok {
		t.Fatal("core dictionary unexpectedly has Santa")
	}
	path := writeTestExtension(t, map[string]any{
		"v": 1,
		"entries": map[string]any{
			"santa":  []any{"'sæntə", "n. 圣诞老人", 0, 0},
			"emerge": []any{"wrong", "should not replace the core"},
		},
		"inflections": map[string]string{"santas": "santa"},
	})
	if err := LoadExtensionFile(path); err != nil {
		t.Fatal(err)
	}
	if !ExtensionReady() {
		t.Fatal("extension not ready after loading")
	}
	e, ok := d.Lookup("Santa")
	if !ok || e.Lemma != "santa" || e.Meaning != "n. 圣诞老人" || e.CEFR != "" || len(e.Examples) != 0 {
		t.Fatalf("extended Santa = %+v, %v", e, ok)
	}
	if e, ok := d.Lookup("santas"); !ok || e.Lemma != "santa" {
		t.Fatalf("extended inflection = %+v, %v", e, ok)
	}
	if e, ok := d.Lookup("emerge"); !ok || e.Meaning == "should not replace the core" {
		t.Fatalf("core entry was replaced: %+v, %v", e, ok)
	}
	UnloadExtension()
	if _, ok := d.Lookup("Santa"); ok || ExtensionReady() {
		t.Fatal("extension remained after unload")
	}
}

func TestExtensionRefusesInvalidPacksAndKeepsTheOldOne(t *testing.T) {
	d := load(t)
	t.Cleanup(UnloadExtension)
	UnloadExtension()
	good := writeTestExtension(t, map[string]any{
		"v":       1,
		"entries": map[string]any{"santa": []any{"", "n. 圣诞老人"}},
	})
	if err := LoadExtensionFile(good); err != nil {
		t.Fatal(err)
	}
	bad := writeTestExtension(t, map[string]any{"v": 1, "entries": map[string]any{}})
	if err := LoadExtensionFile(bad); err == nil {
		t.Fatal("empty pack was accepted")
	}
	if e, ok := d.Lookup("santa"); !ok || e.Meaning != "n. 圣诞老人" {
		t.Fatalf("old pack was lost after a bad load: %+v, %v", e, ok)
	}
}

func TestPublishedExtensionPackFindsProperNamesMissingFromCore(t *testing.T) {
	d := load(t)
	t.Cleanup(UnloadExtension)
	UnloadExtension()
	if err := LoadExtensionFile("../../site/dict/ecdict-ext-v1.json.gz"); err != nil {
		t.Fatal(err)
	}
	for token, meaning := range map[string]string{
		"Santa":    "圣诞老人",
		"Michelle": "米歇尔",
		"Aubrey":   "奥布里",
		"Neil":     "尼尔",
	} {
		e, ok := d.Lookup(token)
		if !ok || !strings.Contains(e.Meaning, meaning) {
			t.Fatalf("published pack Lookup(%q) = %+v, %v", token, e, ok)
		}
	}
	if _, ok := d.Lookup("qzxv"); ok {
		t.Fatal("published pack found a made-up word")
	}
}
