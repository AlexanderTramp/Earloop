package netx

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseWindowsProxy(t *testing.T) {
	if cfg := parseWindowsProxy(false, "127.0.0.1:7890", ""); !cfg.empty() {
		t.Fatalf("disabled proxy should be empty: %+v", cfg)
	}

	single := parseWindowsProxy(true, "127.0.0.1:7890", "localhost;127.*;*.internal;<local>")
	if got := single.forScheme("http"); got == nil || got.String() != "http://127.0.0.1:7890" {
		t.Fatalf("http proxy = %v", got)
	}
	if got := single.forScheme("https"); got == nil || got.String() != "http://127.0.0.1:7890" {
		t.Fatalf("https proxy = %v", got)
	}
	if len(single.bypass) != 4 {
		t.Fatalf("bypass = %v", single.bypass)
	}

	multi := parseWindowsProxy(true, "http=127.0.0.1:8080;https=127.0.0.1:8443;socks=127.0.0.1:1080", "")
	if got := multi.forScheme("http"); got == nil || got.String() != "http://127.0.0.1:8080" {
		t.Fatalf("multi http = %v", got)
	}
	if got := multi.forScheme("https"); got == nil || got.String() != "http://127.0.0.1:8443" {
		t.Fatalf("multi https = %v", got)
	}

	socksOnly := parseWindowsProxy(true, "socks=127.0.0.1:1080", "")
	if got := socksOnly.forScheme("https"); got == nil || got.String() != "socks5://127.0.0.1:1080" {
		t.Fatalf("socks only = %v", got)
	}
}

func TestParseMacOSProxy(t *testing.T) {
	sample := `<dictionary> {
  ExceptionsList : <array> {
    0 : *.local
    1 : 169.254/16
    2 : example.internal
  }
  HTTPEnable : 1
  HTTPPort : 7890
  HTTPProxy : 127.0.0.1
  HTTPSEnable : 1
  HTTPSPort : 7890
  HTTPSProxy : 127.0.0.1
  SOCKSEnable : 0
  SOCKSPort : 7891
  SOCKSProxy : 127.0.0.1
}`
	cfg := parseMacOSProxy(sample)
	if got := cfg.forScheme("http"); got == nil || got.String() != "http://127.0.0.1:7890" {
		t.Fatalf("http = %v", got)
	}
	if got := cfg.forScheme("https"); got == nil || got.String() != "http://127.0.0.1:7890" {
		t.Fatalf("https = %v", got)
	}
	if cfg.socksURL != nil {
		t.Fatalf("disabled socks should be nil: %v", cfg.socksURL)
	}
	wantBypass := []string{"*.local", "169.254/16", "example.internal"}
	if !slices.Equal(cfg.bypass, wantBypass) {
		t.Fatalf("bypass = %v, want %v", cfg.bypass, wantBypass)
	}

	socksSample := `<dictionary> {
  SOCKSEnable : 1
  SOCKSPort : 1086
  SOCKSProxy : 127.0.0.1
}`
	scfg := parseMacOSProxy(socksSample)
	if got := scfg.forScheme("https"); got == nil || got.String() != "socks5://127.0.0.1:1086" {
		t.Fatalf("socks https = %v", got)
	}
}

func TestMatchesBypass(t *testing.T) {
	rules := []string{"<local>", "*.corp.example", "169.254/16", "10.0.0.0/8", ".direct.org"}
	cases := map[string]bool{
		"intranet":         true,
		"api.corp.example": true,
		"corp.example":     true,
		"sub.direct.org":   true,
		"169.254.12.34":    true,
		"10.2.3.4":         true,
		"feeds.bbci.co.uk": false,
		"www.youtube.com":  false,
		"8.8.8.8":          false,
	}
	for host, want := range cases {
		if got := matchesBypass(host, rules); got != want {
			t.Errorf("matchesBypass(%q) = %v, want %v", host, got, want)
		}
	}
}

func withFakeSystemProxy(t *testing.T, cfg systemProxyConfig) {
	t.Helper()
	proxyCacheMu.Lock()
	oldLoader, oldAt, oldData := proxyLoader, proxyCacheAt, proxyCacheData
	proxyLoader = func() systemProxyConfig { return cfg }
	proxyCacheAt = time.Time{}
	proxyCacheData = systemProxyConfig{}
	proxyCacheMu.Unlock()
	t.Cleanup(func() {
		proxyCacheMu.Lock()
		proxyLoader, proxyCacheAt, proxyCacheData = oldLoader, oldAt, oldData
		proxyCacheMu.Unlock()
	})
}

func TestProxyFuncPriorityAndLoopback(t *testing.T) {
	proxyURL, _ := url.Parse("http://127.0.0.1:7890")
	withFakeSystemProxy(t, systemProxyConfig{
		httpURL:  proxyURL,
		httpsURL: proxyURL,
		bypass:   []string{"skip.example.com"},
	})
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("ALL_PROXY", "")

	req, _ := http.NewRequest(http.MethodGet, "https://github.com/test", nil)
	got, err := ProxyFunc(req)
	if err != nil || got == nil || got.String() != "http://127.0.0.1:7890" {
		t.Fatalf("expected system proxy, got %v, err=%v", got, err)
	}

	for _, direct := range []string{"http://127.0.0.1:8080/", "http://localhost:3000/", "http://[::1]:9000/", "https://skip.example.com/"} {
		r, _ := http.NewRequest(http.MethodGet, direct, nil)
		if u, err := ProxyFunc(r); err != nil || u != nil {
			t.Fatalf("%s should bypass proxy, got %v, err=%v", direct, u, err)
		}
	}

	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:9999")
	got, err = ProxyFunc(req)
	if err != nil || got == nil || got.String() != "http://127.0.0.1:9999" {
		t.Fatalf("env proxy should take precedence, got %v, err=%v", got, err)
	}
}

func TestProxyEnvSocksUsesRemoteDNS(t *testing.T) {
	socksURL, _ := url.Parse("socks5://127.0.0.1:1080")
	withFakeSystemProxy(t, systemProxyConfig{
		socksURL: socksURL,
		bypass:   []string{"<local>", "*.internal"},
	})
	base := []string{"PATH=/usr/bin"}
	env := ProxyEnv(base)
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "HTTPS_PROXY=socks5h://127.0.0.1:1080") || !strings.Contains(joined, "ALL_PROXY=socks5h://127.0.0.1:1080") {
		t.Fatalf("expected socks5h in env, got %v", env)
	}
	if !strings.Contains(joined, "NO_PROXY=localhost,127.0.0.1,::1,internal") {
		t.Fatalf("expected NO_PROXY in env, got %v", env)
	}

	explicit := []string{"HTTPS_PROXY=http://127.0.0.1:8888"}
	if got := ProxyEnv(explicit); !slices.Equal(got, explicit) {
		t.Fatalf("explicit env must not be modified: %v", got)
	}
}

func TestHasProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("ALL_PROXY", "")
	t.Setenv("http_proxy", "")
	t.Setenv("https_proxy", "")
	t.Setenv("all_proxy", "")
	withFakeSystemProxy(t, systemProxyConfig{})
	if HasProxy() {
		t.Fatal("expected HasProxy() == false with no env or system proxy")
	}
	u, _ := url.Parse("http://127.0.0.1:7890")
	withFakeSystemProxy(t, systemProxyConfig{httpsURL: u})
	if !HasProxy() {
		t.Fatal("expected HasProxy() == true with system proxy")
	}
	withFakeSystemProxy(t, systemProxyConfig{})
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:9999")
	if !HasProxy() {
		t.Fatal("expected HasProxy() == true with env proxy")
	}
}
