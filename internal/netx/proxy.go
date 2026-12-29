package netx

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const systemProxyCacheTTL = 5 * time.Second

type systemProxyConfig struct {
	httpURL  *url.URL
	httpsURL *url.URL
	socksURL *url.URL
	bypass   []string
}

func (c systemProxyConfig) empty() bool {
	return c.httpURL == nil && c.httpsURL == nil && c.socksURL == nil
}

func (c systemProxyConfig) forScheme(scheme string) *url.URL {
	switch strings.ToLower(scheme) {
	case "https":
		if c.httpsURL != nil {
			return c.httpsURL
		}
		if c.httpURL != nil {
			return c.httpURL
		}
		return c.socksURL
	case "http":
		if c.httpURL != nil {
			return c.httpURL
		}
		return c.socksURL
	default:
		return c.socksURL
	}
}

var (
	proxyCacheMu   sync.Mutex
	proxyCacheAt   time.Time
	proxyCacheData systemProxyConfig
	proxyLoader    = loadSystemProxy
)

func cachedSystemProxy() systemProxyConfig {
	proxyCacheMu.Lock()
	defer proxyCacheMu.Unlock()
	if !proxyCacheAt.IsZero() && time.Since(proxyCacheAt) < systemProxyCacheTTL {
		return proxyCacheData
	}
	cfg := proxyLoader()
	proxyCacheData = cfg
	proxyCacheAt = time.Now()
	return cfg
}

// HasProxy reports whether an explicit proxy environment variable or an
// operating system proxy is currently configured.
func HasProxy() bool {
	if _, ok := loadEnvProxy(); ok {
		return true
	}
	return !cachedSystemProxy().empty()
}

// ProxyFunc resolves the proxy for req. Explicit environment variables take
// precedence over the operating system proxy. Loopback and local names always
// connect directly.
func ProxyFunc(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	host := req.URL.Hostname()
	if isAlwaysDirectHost(host) {
		return nil, nil
	}
	if envCfg, ok := loadEnvProxy(); ok {
		if matchesBypass(host, envCfg.bypass) {
			return nil, nil
		}
		return envCfg.forScheme(req.URL.Scheme), nil
	}
	cfg := cachedSystemProxy()
	if cfg.empty() || matchesBypass(host, cfg.bypass) {
		return nil, nil
	}
	return cfg.forScheme(req.URL.Scheme), nil
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func loadEnvProxy() (systemProxyConfig, bool) {
	httpRaw := firstEnv("HTTP_PROXY", "http_proxy")
	httpsRaw := firstEnv("HTTPS_PROXY", "https_proxy")
	allRaw := firstEnv("ALL_PROXY", "all_proxy")
	if httpRaw == "" && httpsRaw == "" && allRaw == "" {
		return systemProxyConfig{}, false
	}
	var cfg systemProxyConfig
	if httpRaw != "" {
		cfg.httpURL = normalizeProxyURL(httpRaw, "http")
	}
	if httpsRaw != "" {
		cfg.httpsURL = normalizeProxyURL(httpsRaw, "http")
	}
	if allRaw != "" {
		if allURL := normalizeProxyURL(allRaw, "http"); allURL != nil {
			if strings.HasPrefix(strings.ToLower(allURL.Scheme), "socks") {
				cfg.socksURL = allURL
			} else {
				if cfg.httpURL == nil {
					cfg.httpURL = allURL
				}
				if cfg.httpsURL == nil {
					cfg.httpsURL = allURL
				}
			}
		}
	}
	if noProxy := firstEnv("NO_PROXY", "no_proxy"); noProxy != "" {
		for _, entry := range strings.Split(noProxy, ",") {
			if e := strings.TrimSpace(entry); e != "" {
				cfg.bypass = append(cfg.bypass, e)
			}
		}
	}
	return cfg, true
}

// ProxyEnv appends the system proxy settings to base when base does not
// already define any proxy environment variable. Child processes such as
// yt-dlp can then follow the operating system proxy on Windows and macOS.
func ProxyEnv(base []string) []string {
	if hasProxyEnv(base) {
		return base
	}
	cfg := cachedSystemProxy()
	if cfg.empty() {
		return base
	}
	out := append([]string(nil), base...)
	add := func(key, val string) {
		if val == "" {
			return
		}
		out = append(out, key+"="+val, strings.ToLower(key)+"="+val)
	}
	if u := cfg.forScheme("http"); u != nil {
		add("HTTP_PROXY", proxyEnvURL(u))
	}
	if u := cfg.forScheme("https"); u != nil {
		add("HTTPS_PROXY", proxyEnvURL(u))
	}
	if cfg.httpURL == nil && cfg.httpsURL == nil && cfg.socksURL != nil {
		add("ALL_PROXY", proxyEnvURL(cfg.socksURL))
	}
	if noProxy := formatNoProxy(cfg.bypass); noProxy != "" {
		add("NO_PROXY", noProxy)
	}
	return out
}

func proxyEnvURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	// Use socks5h for child tools (such as yt-dlp) so DNS resolution also
	// goes through the proxy instead of hitting poisoned local DNS.
	if strings.EqualFold(u.Scheme, "socks5") {
		cp := *u
		cp.Scheme = "socks5h"
		return cp.String()
	}
	return u.String()
}

func hasProxyEnv(env []string) bool {
	for _, entry := range env {
		key, val, ok := strings.Cut(entry, "=")
		if !ok || strings.TrimSpace(val) == "" {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(key)) {
		case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY":
			return true
		}
	}
	return false
}

func formatNoProxy(bypass []string) string {
	seen := map[string]bool{
		"localhost": true,
		"127.0.0.1": true,
		"::1":       true,
	}
	list := []string{"localhost", "127.0.0.1", "::1"}
	for _, raw := range bypass {
		rule := strings.TrimSpace(raw)
		if rule == "" || strings.EqualFold(rule, "<local>") || rule == "*" {
			continue
		}
		rule = strings.TrimPrefix(rule, "*.")
		key := strings.ToLower(rule)
		if !seen[key] {
			seen[key] = true
			list = append(list, rule)
		}
	}
	return strings.Join(list, ",")
}

func isAlwaysDirectHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" || h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") {
		return true
	}
	if ip, err := netip.ParseAddr(h); err == nil {
		return ip.IsLoopback()
	}
	return false
}

// parseWindowsProxy parses HKCU Internet Settings values.
func parseWindowsProxy(enabled bool, server, override string) systemProxyConfig {
	if !enabled {
		return systemProxyConfig{}
	}
	server = strings.TrimSpace(server)
	if server == "" {
		return systemProxyConfig{}
	}
	var cfg systemProxyConfig
	if !strings.Contains(server, "=") {
		u := normalizeProxyURL(server, "http")
		if u == nil {
			return systemProxyConfig{}
		}
		if strings.HasPrefix(strings.ToLower(u.Scheme), "socks") {
			cfg.socksURL = u
		} else {
			cfg.httpURL = u
			cfg.httpsURL = u
		}
	} else {
		for _, part := range strings.Split(server, ";") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			k, v, ok := strings.Cut(part, "=")
			if !ok {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "http":
				cfg.httpURL = normalizeProxyURL(v, "http")
			case "https":
				cfg.httpsURL = normalizeProxyURL(v, "http")
			case "socks", "socks5", "socks5h":
				cfg.socksURL = normalizeProxyURL(v, "socks5")
			}
		}
	}
	for _, entry := range strings.Split(override, ";") {
		if e := strings.TrimSpace(entry); e != "" {
			cfg.bypass = append(cfg.bypass, e)
		}
	}
	return cfg
}

// parseMacOSProxy parses the output of `scutil --proxy`.
func parseMacOSProxy(output string) systemProxyConfig {
	values := map[string]string{}
	var exceptions []string
	inExceptions := false
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if inExceptions {
			if trimmed == "}" {
				inExceptions = false
				continue
			}
			if _, val, ok := strings.Cut(trimmed, ":"); ok {
				if e := strings.TrimSpace(val); e != "" {
					exceptions = append(exceptions, e)
				}
			}
			continue
		}
		if strings.HasPrefix(trimmed, "ExceptionsList") && strings.Contains(trimmed, "<array>") {
			inExceptions = true
			continue
		}
		k, v, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		values[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	build := func(enableKey, hostKey, portKey, scheme string) *url.URL {
		if values[enableKey] != "1" {
			return nil
		}
		host := values[hostKey]
		if host == "" {
			return nil
		}
		port := values[portKey]
		if port != "" && port != "0" {
			if _, err := strconv.Atoi(port); err == nil {
				host = net.JoinHostPort(host, port)
			}
		}
		return normalizeProxyURL(host, scheme)
	}
	cfg := systemProxyConfig{
		httpURL:  build("HTTPEnable", "HTTPProxy", "HTTPPort", "http"),
		httpsURL: build("HTTPSEnable", "HTTPSProxy", "HTTPSPort", "http"),
		socksURL: build("SOCKSEnable", "SOCKSProxy", "SOCKSPort", "socks5"),
		bypass:   exceptions,
	}
	return cfg
}

func normalizeProxyURL(raw, defaultScheme string) *url.URL {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if !strings.Contains(s, "://") {
		s = defaultScheme + "://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return nil
	}
	// Go's http.Transport handles "socks5" natively; rewrite "socks"/"socks5h"
	// to "socks5" so it does not fail with an unsupported proxy scheme error.
	switch strings.ToLower(u.Scheme) {
	case "socks", "socks5h":
		u.Scheme = "socks5"
	case "http", "https", "socks5":
	default:
		return nil
	}
	return u
}

func matchesBypass(host string, rules []string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return false
	}
	ip, ipErr := netip.ParseAddr(h)
	isIP := ipErr == nil
	for _, raw := range rules {
		rule := strings.ToLower(strings.TrimSpace(raw))
		if rule == "" {
			continue
		}
		if rule == "*" {
			return true
		}
		if rule == "<local>" {
			if !isIP && !strings.Contains(h, ".") {
				return true
			}
			continue
		}
		if isIP {
			if prefix, ok := parseLoosePrefix(rule); ok && prefix.Contains(ip) {
				return true
			}
			if ruleIP, err := netip.ParseAddr(rule); err == nil && ruleIP == ip {
				return true
			}
			continue
		}
		if strings.HasPrefix(rule, "*.") {
			suffix := rule[1:] // ".example.com"
			if strings.HasSuffix(h, suffix) || h == suffix[1:] {
				return true
			}
			continue
		}
		if strings.HasPrefix(rule, ".") {
			if strings.HasSuffix(h, rule) || h == rule[1:] {
				return true
			}
			continue
		}
		if h == rule || strings.HasSuffix(h, "."+rule) {
			return true
		}
	}
	return false
}

// parseLoosePrefix accepts standard CIDR ("169.254.0.0/16") as well as
// macOS scutil shorthand ("169.254/16", "10/8").
func parseLoosePrefix(rule string) (netip.Prefix, bool) {
	addr, bits, ok := strings.Cut(rule, "/")
	if !ok {
		return netip.Prefix{}, false
	}
	if p, err := netip.ParsePrefix(rule); err == nil {
		return p, true
	}
	if strings.Contains(addr, ":") {
		return netip.Prefix{}, false
	}
	parts := strings.Split(addr, ".")
	if len(parts) < 1 || len(parts) > 4 {
		return netip.Prefix{}, false
	}
	for len(parts) < 4 {
		parts = append(parts, "0")
	}
	p, err := netip.ParsePrefix(strings.Join(parts, ".") + "/" + bits)
	if err != nil {
		return netip.Prefix{}, false
	}
	return p, true
}
