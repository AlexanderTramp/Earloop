package desktop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseTraceCountry(t *testing.T) {
	body := []byte("fl=12f\nh=www.cloudflare.com\nip=1.2.3.4\nloc=cn\n")
	if got := parseTraceCountry(body); got != "CN" {
		t.Fatalf("parseTraceCountry = %q, want CN", got)
	}
	if got := parseTraceCountry([]byte("no loc here")); got != "" {
		t.Fatalf("parseTraceCountry = %q, want empty", got)
	}
}

func TestRegionFromEnv(t *testing.T) {
	cases := []struct {
		tz     string
		offset int
		lcAll  string
		lang   string
		want   string
	}{
		{"Asia/Shanghai", 8 * 3600, "", "", regionChina},
		{"PRC", 8 * 3600, "", "", regionChina},
		{"Local", 8 * 3600, "zh_CN.UTF-8", "", regionChina},
		{"Local", 8 * 3600, "", "zh-Hans-CN", regionChina},
		{"Asia/Tokyo", 9 * 3600, "", "ja_JP.UTF-8", regionGlobal},
		{"Asia/Singapore", 8 * 3600, "", "en_SG.UTF-8", regionGlobal},
		{"America/Los_Angeles", -8 * 3600, "", "zh_CN.UTF-8", regionGlobal},
	}
	for _, tc := range cases {
		if got := regionFromEnv(tc.tz, tc.offset, tc.lcAll, tc.lang); got != tc.want {
			t.Fatalf("regionFromEnv(%q, %d, %q, %q) = %q, want %q", tc.tz, tc.offset, tc.lcAll, tc.lang, got, tc.want)
		}
	}
}

func TestDetectRegionGlobalProbeWinsFast(t *testing.T) {
	globalSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer globalSrv.Close()

	// Even if trace says CN (e.g. rule-based proxy in mainland China), reachable
	// global probe should immediately select global.
	traceSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("loc=CN\n"))
	}))
	defer traceSrv.Close()

	start := time.Now()
	got := detectRegion(context.Background(), globalSrv.Client(), regionEndpoints{
		globalProbeURL: globalSrv.URL,
		traceURL:       traceSrv.URL,
	})
	if got != regionGlobal {
		t.Fatalf("detectRegion = %q, want %q", got, regionGlobal)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("detectRegion took too long: %v", elapsed)
	}
}

func TestDetectRegionChinaWhenGlobalUnreachableAndTraceCN(t *testing.T) {
	globalSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer globalSrv.Close()

	traceSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("loc=CN\n"))
	}))
	defer traceSrv.Close()

	start := time.Now()
	got := detectRegion(context.Background(), globalSrv.Client(), regionEndpoints{
		globalProbeURL: globalSrv.URL,
		traceURL:       traceSrv.URL,
	})
	if got != regionChina {
		t.Fatalf("detectRegion = %q, want %q", got, regionChina)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("detectRegion took too long: %v", elapsed)
	}
}

func TestDetectRegionGlobalWhenTraceNonCN(t *testing.T) {
	globalSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer globalSrv.Close()

	traceSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("loc=US\n"))
	}))
	defer traceSrv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	got := detectRegion(ctx, globalSrv.Client(), regionEndpoints{
		globalProbeURL: globalSrv.URL,
		traceURL:       traceSrv.URL,
	})
	if got != regionGlobal {
		t.Fatalf("detectRegion = %q, want %q", got, regionGlobal)
	}
}

func TestDetectRegionTimeoutPrefersTraceCN(t *testing.T) {
	globalSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer globalSrv.Close()

	traceSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("loc=CN\n"))
	}))
	defer traceSrv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	got := detectRegion(ctx, globalSrv.Client(), regionEndpoints{
		globalProbeURL: globalSrv.URL,
		traceURL:       traceSrv.URL,
	})
	if got != regionChina {
		t.Fatalf("detectRegion = %q, want %q", got, regionChina)
	}
}
