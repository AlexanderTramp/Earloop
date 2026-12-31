package desktop

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"earloop/internal/netx"
)

const (
	regionDetectTimeout = 1200 * time.Millisecond
	regionDialTimeout   = 900 * time.Millisecond
)

type regionEndpoints struct {
	globalProbeURL string
	traceURL       string
}

var defaultRegionEndpoints = regionEndpoints{
	globalProbeURL: "https://www.gstatic.com/generate_204",
	traceURL:       "https://www.cloudflare.com/cdn-cgi/trace",
}

// newRegionDetectClient builds a lightweight HTTP client that respects the
// system proxy but skips DoH fallback so unreachable hosts fail quickly.
func newRegionDetectClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = netx.ProxyFunc
	transport.DialContext = (&net.Dialer{Timeout: regionDialTimeout}).DialContext
	transport.TLSHandshakeTimeout = regionDialTimeout
	transport.DisableKeepAlives = true
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// autoDetectRegion probes the network in the background on first launch and
// automatically picks regionChina or regionGlobal if the learner has not
// chosen manually yet.
func (a *app) autoDetectRegion() {
	if !a.needsSetup || a.closed {
		return
	}
	a.detectingRegion = true
	detect := a.regionDetect
	if detect == nil {
		client := newRegionDetectClient()
		endpoints := defaultRegionEndpoints
		detect = func(ctx context.Context) string {
			return detectRegion(ctx, client, endpoints)
		}
	}
	started := time.Now()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), regionDetectTimeout)
		defer cancel()
		region := detect(ctx)
		if remaining := setupMinDisplay - time.Since(started); remaining > 0 {
			timer := time.NewTimer(remaining)
			<-timer.C
		}
		a.post(func() {
			a.detectingRegion = false
			if a.closed || !a.needsSetup || a.prefs.Region != "" {
				return
			}
			a.chooseRegion(region)
		})
	}()
}

// detectRegion races a lightweight global reachability probe and a Cloudflare
// trace lookup, falling back to local timezone/locale hints. It never blocks
// past ctx's deadline.
func detectRegion(ctx context.Context, client *http.Client, endpoints regionEndpoints) string {
	type globalResult struct {
		reachable bool
	}
	type traceResult struct {
		country string
	}

	probeCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	globalCh := make(chan globalResult, 1)
	traceCh := make(chan traceResult, 1)

	go func() {
		req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, endpoints.globalProbeURL, nil)
		if err != nil {
			globalCh <- globalResult{reachable: false}
			return
		}
		resp, err := client.Do(req)
		if err != nil {
			globalCh <- globalResult{reachable: false}
			return
		}
		resp.Body.Close()
		globalCh <- globalResult{reachable: resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK}
	}()

	go func() {
		req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, endpoints.traceURL, nil)
		if err != nil {
			traceCh <- traceResult{}
			return
		}
		resp, err := client.Do(req)
		if err != nil {
			traceCh <- traceResult{}
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			traceCh <- traceResult{}
			return
		}
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(http.MaxBytesReader(nil, resp.Body, 4096))
		traceCh <- traceResult{country: parseTraceCountry(buf.Bytes())}
	}()

	var (
		globalDone, traceDone bool
		globalOK              bool
		traceCountry          string
	)
	for !(globalDone && traceDone) {
		select {
		case res := <-globalCh:
			globalDone = true
			globalOK = res.reachable
			if globalOK {
				return regionGlobal
			}
			// Global probe failed fast: if trace already said CN, we are done.
			if traceDone && traceCountry == "CN" {
				return regionChina
			}
		case res := <-traceCh:
			traceDone = true
			traceCountry = res.country
			if traceCountry != "" && traceCountry != "CN" {
				return regionGlobal
			}
			// If trace says CN and global probe already failed, return immediately.
			if traceCountry == "CN" && globalDone && !globalOK {
				return regionChina
			}
		case <-ctx.Done():
			if traceCountry == "CN" {
				return regionChina
			}
			if traceCountry != "" {
				return regionGlobal
			}
			return regionFromLocal()
		}
	}

	if traceCountry == "CN" {
		return regionChina
	}
	if traceCountry != "" {
		return regionGlobal
	}
	return regionFromLocal()
}

func parseTraceCountry(data []byte) string {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if val, ok := strings.CutPrefix(line, "loc="); ok {
			return strings.ToUpper(strings.TrimSpace(val))
		}
	}
	return ""
}

// regionFromLocal infers the region from timezone and locale without any
// network calls.
func regionFromLocal() string {
	now := time.Now()
	return regionFromEnv(now.Location().String(), func() int {
		_, off := now.Zone()
		return off
	}(), os.Getenv("LC_ALL"), os.Getenv("LANG"))
}

func regionFromEnv(tzName string, utcOffsetSec int, lcAll, lang string) string {
	switch tzName {
	case "Asia/Shanghai", "Asia/Chongqing", "Asia/Harbin", "Asia/Urumqi", "PRC":
		return regionChina
	}
	locale := strings.ToLower(strings.TrimSpace(lcAll))
	if locale == "" {
		locale = strings.ToLower(strings.TrimSpace(lang))
	}
	if utcOffsetSec == 8*3600 && (strings.HasPrefix(locale, "zh_cn") || strings.HasPrefix(locale, "zh-cn") || strings.HasPrefix(locale, "zh-hans")) {
		return regionChina
	}
	return regionGlobal
}
