package appupdate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckVersionsAndPlatformInstallers(t *testing.T) {
	tag := "v1.10.0"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("X-GitHub-Api-Version") != "" {
			t.Error("release checks must not send API credentials or API headers")
		}
		if !strings.HasSuffix(r.URL.Path, "/releases/latest") {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		http.Redirect(w, r, "https://github.com/AlexanderTramp/Earloop/releases/tag/"+tag, http.StatusFound)
	}))
	defer server.Close()
	client := Client{HTTP: server.Client(), Endpoint: server.URL + "/releases/latest"}
	for _, test := range []struct {
		current string
		newer   bool
	}{{"1.9.9", true}, {"1.10.0", false}, {"1.11.0", false}, {"0.99.99", true}, {"2.0.0", false}} {
		release, err := client.Check(context.Background(), test.current)
		if err != nil || release.Newer != test.newer || release.URL != ReleasesURL+"/tag/v1.10.0" {
			t.Fatalf("current %s: release=%+v, err=%v", test.current, release, err)
		}
		for _, platform := range []struct{ os, arch, suffix string }{
			{"darwin", "arm64", "Earloop-1.10.0-macos-arm64.dmg"},
			{"darwin", "amd64", "Earloop-1.10.0-macos-x86_64.dmg"},
			{"windows", "amd64", "Earloop-1.10.0-windows-x86_64-setup.exe"},
		} {
			want := ReleasesURL + "/download/v1.10.0/" + platform.suffix
			if url := release.DownloadURL(platform.os, platform.arch); url != want {
				t.Fatalf("wrong installer for %s/%s: got %s, want %s", platform.os, platform.arch, url, want)
			}
		}
		if url := release.DownloadURL("linux", "amd64"); url != "" {
			t.Fatalf("unsupported platform received an installer: %s", url)
		}
	}
}

func TestCheckRejectsUnavailableOrInvalidReleases(t *testing.T) {
	for _, test := range []struct {
		name, location, message string
		status                  int
	}{
		{"private", "", "私有", 404},
		{"limited", "", "限制", 403},
		{"too many requests", "", "限制", 429},
		{"server error", "", "HTTP 503", 503},
		{"html", "", "有效", 200},
		{"missing location", "", "有效", 302},
		{"not a tag", "https://github.com/AlexanderTramp/Earloop/releases", "有效", 302},
		{"nested path", "https://github.com/AlexanderTramp/Earloop/releases/tag/v2.0.0/assets", "有效", 302},
		{"bad version", "https://github.com/AlexanderTramp/Earloop/releases/tag/v2.0.0-preview", "版本号", 302},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if test.location != "" {
					w.Header().Set("Location", test.location)
				}
				w.WriteHeader(test.status)
				w.Write([]byte(`<html>unavailable</html>`))
			}))
			defer server.Close()
			_, err := (Client{HTTP: server.Client(), Endpoint: server.URL}).Check(context.Background(), "1.0.0")
			if err == nil || !strings.Contains(err.Error(), test.message) {
				t.Fatalf("expected %q, got %v", test.message, err)
			}
		})
	}
}

func TestDownloadURLSupportsAllPlatforms(t *testing.T) {
	release := Release{Version: "1.0.0", URL: ReleasesURL + "/tag/v1.0.0"}
	for _, test := range []struct{ os, arch, name string }{
		{"darwin", "arm64", "Earloop-1.0.0-macos-arm64.dmg"},
		{"darwin", "amd64", "Earloop-1.0.0-macos-x86_64.dmg"},
		{"windows", "amd64", "Earloop-1.0.0-windows-x86_64-setup.exe"},
	} {
		got := release.DownloadURL(test.os, test.arch)
		if want := ReleasesURL + "/download/v1.0.0/" + test.name; got != want {
			t.Fatalf("%s/%s: got %q, want %q", test.os, test.arch, got, want)
		}
	}
	if got := release.DownloadURL("linux", "amd64"); got != "" {
		t.Fatalf("unsupported platform received %q", got)
	}
}

func TestCheckUsesLatestJSONAndMirrorDownloadBase(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"version": "1.2.26",
			"tag": "v1.2.26",
			"url": "https://github.com/AlexanderTramp/Earloop/releases/tag/v1.2.26",
			"downloadBase": "https://assets.alexgilfoyle.uk/releases/v1.2.26"
		}`))
	}))
	defer srv.Close()

	client := Client{HTTP: srv.Client(), LatestMetadata: srv.URL}
	rel, err := client.checkLatestJSON(context.Background(), srv.URL, "1.2.25")
	if err != nil {
		t.Fatal(err)
	}
	if !rel.Newer || rel.Version != "1.2.26" {
		t.Fatalf("unexpected release: %+v", rel)
	}
	want := "https://assets.alexgilfoyle.uk/releases/v1.2.26/Earloop-1.2.26-macos-arm64.dmg"
	if got := rel.DownloadURL("darwin", "arm64"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if rel.DownloadURL("windows", "amd64") != "https://assets.alexgilfoyle.uk/releases/v1.2.26/Earloop-1.2.26-windows-x86_64-setup.exe" {
		t.Fatalf("unexpected windows URL: %q", rel.DownloadURL("windows", "amd64"))
	}
}

func TestNormalizeDownloadBase(t *testing.T) {
	cases := map[string]string{
		"https://assets.alexgilfoyle.uk/releases/v1.2.29/": "https://assets.alexgilfoyle.uk/releases/v1.2.29",
		"assets.alexgilfoyle.uk/releases/v1.2.29":          "https://assets.alexgilfoyle.uk/releases/v1.2.29",
		"  assets.alexgilfoyle.uk/releases/v1.2.29/  ":     "https://assets.alexgilfoyle.uk/releases/v1.2.29",
		"http://assets.alexgilfoyle.uk/releases/v1.2.29":   "",
		"javascript:alert(1)":                              "",
		"not-a-host":                                       "",
		"":                                                 "",
	}
	for in, want := range cases {
		if got := NormalizeDownloadBase(in); got != want {
			t.Fatalf("NormalizeDownloadBase(%q) = %q, want %q", in, got, want)
		}
	}
}
