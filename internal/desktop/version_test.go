package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestFallbackAppVersionMatchesManifest(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "mygo.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if fallbackAppVersion != manifest.Version {
		t.Fatalf("fallbackAppVersion = %q, mygo.json version = %q", fallbackAppVersion, manifest.Version)
	}
}
