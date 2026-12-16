package tools

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

func writeAssetFile(t *testing.T, m *Manager, a Asset) string {
	t.Helper()
	path := m.path(a)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("tool"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCrispASRFallbackSwitchesWithoutChangingAssets(t *testing.T) {
	standard := crispASRWindowsAsset(false)
	legacy := crispASRWindowsAsset(true)
	m := &Manager{Dir: t.TempDir(), Assets: map[string]Asset{CrispASR: standard}}
	standardPath := writeAssetFile(t, m, standard)
	legacyPath := writeAssetFile(t, m, legacy)
	if !m.CanFallbackCrispASR() {
		t.Fatal("default Windows standard CrispASR must allow the fallback")
	}
	if p, ok := m.Find(CrispASR); !ok || p != standardPath {
		t.Fatalf("before fallback Find = %q, %v; want %q", p, ok, standardPath)
	}
	if !m.SwitchToLegacyCrispASR() {
		t.Fatal("SwitchToLegacyCrispASR refused the default standard asset")
	}
	if p, ok := m.Find(CrispASR); !ok || p != legacyPath {
		t.Fatalf("after fallback Find = %q, %v; want %q", p, ok, legacyPath)
	}
	if p, err := m.Ensure(context.Background(), CrispASR, nil); err != nil || p != legacyPath {
		t.Fatalf("after fallback Ensure = %q, %v; want %q", p, err, legacyPath)
	}
	if got := m.Assets[CrispASR]; !reflect.DeepEqual(got, standard) {
		t.Fatalf("fallback mutated Assets[CrispASR]: %+v, want %+v", got, standard)
	}
}

func TestCrispASRFallbackIgnoresOtherAssets(t *testing.T) {
	custom := Asset{Dir: "crispr-custom", Entry: "bin/crispasr"}
	legacy := crispASRWindowsAsset(true)
	for name, asset := range map[string]Asset{
		"custom":  custom,
		"upfront": legacy,
	} {
		t.Run(name, func(t *testing.T) {
			m := &Manager{Dir: t.TempDir(), Assets: map[string]Asset{CrispASR: asset}}
			path := writeAssetFile(t, m, asset)
			if m.CanFallbackCrispASR() {
				t.Fatal("only the default Windows standard asset may offer the fallback")
			}
			if m.SwitchToLegacyCrispASR() {
				t.Fatal("switch must refuse a non-standard asset")
			}
			if p, ok := m.Find(CrispASR); !ok || p != path {
				t.Fatalf("Find = %q, %v; want the configured asset %q", p, ok, path)
			}
			if got := m.Assets[CrispASR]; !reflect.DeepEqual(got, asset) {
				t.Fatalf("Assets changed: %+v, want %+v", got, asset)
			}
		})
	}
}

func TestCrispASRFallbackSwitchIsSafeWithConcurrentLookups(t *testing.T) {
	standard := crispASRWindowsAsset(false)
	legacy := crispASRWindowsAsset(true)
	m := &Manager{Dir: t.TempDir(), Assets: map[string]Asset{CrispASR: standard}}
	writeAssetFile(t, m, standard)
	legacyPath := writeAssetFile(t, m, legacy)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_, _ = m.Find(CrispASR)
			}
		}()
	}
	if !m.SwitchToLegacyCrispASR() {
		t.Fatal("switch failed")
	}
	wg.Wait()
	if p, ok := m.Find(CrispASR); !ok || p != legacyPath {
		t.Fatalf("Find after concurrent switch = %q, %v; want %q", p, ok, legacyPath)
	}
	if got := m.Assets[CrispASR]; !reflect.DeepEqual(got, standard) {
		t.Fatalf("Assets changed under concurrent lookups: %+v", got)
	}
}
