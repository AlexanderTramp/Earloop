package appupdate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckVersionsAndPlatformInstallers(t *testing.T) {
	tag := "v1.10.0"
	var assets []asset
	for _, platform := range []string{"macos-arm64.dmg", "macos-x86_64.dmg", "windows-x86_64-setup.exe"} {
		name := "Earloop-1.10.0-offline-" + platform
		assets = append(assets, asset{Name: name, URL: ReleasesURL + "/download/v1.10.0/" + name})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("Authorization") != "" {
			t.Error("release checks should use the public JSON API without credentials")
		}
		json.NewEncoder(w).Encode(map[string]any{"tag_name": tag, "assets": assets})
	}))
	defer server.Close()
	client := Client{HTTP: server.Client(), Endpoint: server.URL}
	for _, test := range []struct {
		current string
		newer   bool
	}{{"1.9.9", true}, {"1.10.0", false}, {"1.11.0", false}, {"0.99.99", true}, {"2.0.0", false}} {
		release, err := client.Check(context.Background(), test.current)
		if err != nil || release.Newer != test.newer || release.URL != ReleasesURL+"/tag/v1.10.0" {
			t.Fatalf("current %s: release=%+v, err=%v", test.current, release, err)
		}
		for _, platform := range []struct{ os, arch, suffix string }{
			{"darwin", "arm64", "macos-arm64.dmg"},
			{"darwin", "amd64", "macos-x86_64.dmg"},
			{"windows", "amd64", "windows-x86_64-setup.exe"},
		} {
			if url := release.DownloadURL(platform.os, platform.arch); !strings.HasSuffix(url, platform.suffix) {
				t.Fatalf("wrong installer for %s/%s: %s", platform.os, platform.arch, url)
			}
		}
		if url := release.DownloadURL("linux", "amd64"); url != "" {
			t.Fatalf("unsupported platform received an installer: %s", url)
		}
	}
}

func TestCheckRejectsUnavailableOrInvalidReleases(t *testing.T) {
	for _, test := range []struct {
		name, body, message string
		status              int
	}{
		{"private", `{}`, "私有", 404},
		{"limited", `{}`, "限制", 403},
		{"too many requests", `{}`, "限制", 429},
		{"server error", `{}`, "HTTP 503", 503},
		{"html", `<html>unavailable</html>`, "有效", 200},
		{"draft", `{"tag_name":"v2.0.0","draft":true}`, "正式版本", 200},
		{"prerelease", `{"tag_name":"v2.0.0","prerelease":true}`, "正式版本", 200},
		{"bad version", `{"tag_name":"v2.0.0-preview"}`, "版本号", 200},
		{"oversized", strings.Repeat(" ", (2<<20)+1), "无法读取", 200},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
				w.Write([]byte(test.body))
			}))
			defer server.Close()
			_, err := (Client{HTTP: server.Client(), Endpoint: server.URL}).Check(context.Background(), "1.0.0")
			if err == nil || !strings.Contains(err.Error(), test.message) {
				t.Fatalf("expected %q, got %v", test.message, err)
			}
		})
	}
}

func TestMissingOrExternalInstallerFallsBackToReleasePage(t *testing.T) {
	release := Release{Version: "1.0.0", assets: []asset{{
		Name: "Earloop-1.0.0-macos-arm64.dmg", URL: "https://unrelated.example/installer.dmg",
	}}}
	if release.DownloadURL("darwin", "arm64") != "" || release.DownloadURL("windows", "amd64") != "" {
		t.Fatal("offered an absent or unrelated installer")
	}
}

func TestDownloadURLAcceptsBothEditions(t *testing.T) {
	for _, name := range []string{"Earloop-1.0.0-offline-macos-arm64.dmg", "Earloop-1.0.0-macos-arm64.dmg"} {
		release := Release{Version: "1.0.0", assets: []asset{{Name: name, URL: ReleasesURL + "/download/v1.0.0/" + name}}}
		if got := release.DownloadURL("darwin", "arm64"); !strings.HasSuffix(got, name) {
			t.Fatalf("%s: got %q", name, got)
		}
	}
}
