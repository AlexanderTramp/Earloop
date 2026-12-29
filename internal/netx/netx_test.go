package netx

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// poisoned makes every named host unreachable, as a poisoned DNS answer does,
// while addresses connect normally.
func poisoned(d *Dialer) {
	real := d.base
	d.base = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if host, _, _ := net.SplitHostPort(addr); net.ParseIP(host) == nil {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return real(ctx, network, addr)
	}
}

func TestFallsBackToDNSOverHTTPSWhenTheSystemAnswerIsUnreachable(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, r.Host) }))
	defer site.Close()
	port := strings.Split(site.Listener.Addr().String(), ":")[1]
	queries := 0
	doh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries++
		if r.URL.Query().Get("name") != "feeds.example.org" {
			t.Errorf("asked for %q", r.URL.Query().Get("name"))
		}
		fmt.Fprint(w, `{"Answer":[{"type":5,"data":"alias.example.org."},{"type":1,"data":"127.0.0.1"}]}`)
	}))
	defer doh.Close()

	d := NewDialer()
	d.Attempt = 50 * time.Millisecond
	d.Resolvers = []string{"http://127.0.0.1:1/unreachable", doh.URL}
	poisoned(d)
	transport := &http.Transport{DialContext: d.DialContext}
	client := &http.Client{Transport: transport}
	for range 2 {
		resp, err := client.Get("http://feeds.example.org:" + port + "/")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(body) != "feeds.example.org:"+port {
			t.Fatalf("the original host name must stay in the request: %q", body)
		}
		transport.CloseIdleConnections()
	}
	if queries != 1 {
		t.Fatalf("a working address must be remembered, but DoH was asked %d times", queries)
	}
}

func TestReportsTheSystemErrorWhenNothingWorks(t *testing.T) {
	d := NewDialer()
	d.Attempt = 30 * time.Millisecond
	d.Resolvers = []string{"http://127.0.0.1:1/none"}
	poisoned(d)
	if _, err := d.DialContext(context.Background(), "tcp", "nowhere.example.org:80"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestAddressesAndLocalNamesSkipDNSOverHTTPS(t *testing.T) {
	for host, want := range map[string]bool{"127.0.0.1": false, "localhost": false, "printer.local": false, "bbc.co.uk": true} {
		if worthResolving(host) != want {
			t.Errorf("%s: want %v", host, want)
		}
	}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer site.Close()
	u, _ := url.Parse(site.URL)
	resp, err := NewClient().Get("http://" + u.Host + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func TestDefaultResolversOrderAndDoHBudget(t *testing.T) {
	want := []string{
		"https://dns.alidns.com/resolve",
		"https://doh.pub/resolve",
		"https://dns.google/resolve",
		"https://cloudflare-dns.com/dns-query",
	}
	if len(DefaultResolvers) != len(want) {
		t.Fatalf("DefaultResolvers = %v, want %v", DefaultResolvers, want)
	}
	for i := range want {
		if DefaultResolvers[i] != want[i] {
			t.Fatalf("DefaultResolvers[%d] = %q, want %q", i, DefaultResolvers[i], want[i])
		}
	}
	slowDoH := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer slowDoH.Close()

	d := NewDialer()
	d.Attempt = 20 * time.Millisecond
	d.DoHBudget = 120 * time.Millisecond
	d.Resolvers = []string{slowDoH.URL, slowDoH.URL}
	poisoned(d)

	start := time.Now()
	if _, err := d.DialContext(context.Background(), "tcp", "nowhere.example.org:80"); err == nil {
		t.Fatal("expected an error")
	}
	if elapsed := time.Since(start); elapsed > 600*time.Millisecond {
		t.Fatalf("DoH fallback took %v, expected bounded by DoHBudget", elapsed)
	}
}
