// Package netx builds HTTP clients that still work when the system DNS
// answers with addresses that cannot be reached. Some networks poison the
// names of sites such as bbc.co.uk; the answer is a wrong address that makes
// every request time out. When connecting by the system's answer fails, the
// dialer asks public DNS-over-HTTPS services for the real addresses and
// connects to those, keeping the original host name for TLS.
package netx

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// DefaultResolvers are DNS-over-HTTPS JSON endpoints, tried in order. The
// first two are reachable from mainland China, the others elsewhere.
var DefaultResolvers = []string{
	"https://dns.alidns.com/resolve",
	"https://doh.pub/resolve",
	"https://dns.google/resolve",
	"https://cloudflare-dns.com/dns-query",
}

const (
	defaultDoHQueryTimeout = 2500 * time.Millisecond
	defaultDoHBudget       = 8 * time.Second
)

// Dialer connects by the system's DNS answer first and falls back to
// DNS-over-HTTPS. The zero value is not usable; use NewDialer.
type Dialer struct {
	// Attempt bounds each connection attempt, so a poisoned address fails
	// fast enough to try the real ones.
	Attempt time.Duration
	// DoHBudget bounds the entire DNS-over-HTTPS fallback phase so unreachable
	// hosts do not stall for tens of seconds across resolvers.
	DoHBudget time.Duration
	// Resolvers are the DNS-over-HTTPS endpoints to ask.
	Resolvers []string

	base   func(ctx context.Context, network, addr string) (net.Conn, error)
	lookup *http.Client // plain client: asking DNS must not need DNS fallback
	mu     sync.Mutex
	known  map[string]string // host -> an address that worked via DoH
}

// NewDialer returns a Dialer using DefaultResolvers.
func NewDialer() *Dialer {
	base := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	return &Dialer{
		Attempt:   6 * time.Second,
		DoHBudget: defaultDoHBudget,
		Resolvers: DefaultResolvers,
		base:      base.DialContext,
		lookup:    &http.Client{Timeout: defaultDoHQueryTimeout},
		known:     map[string]string{},
	}
}

// NewClient returns an HTTP client using the system proxy (when configured)
// and a fallback DoH Dialer when connecting directly. Explicit proxy
// environment variables take precedence over the operating system proxy.
func NewClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = ProxyFunc
	transport.DialContext = NewDialer().DialContext
	return &http.Client{Transport: transport}
}

// DialContext implements the dial function of http.Transport.
func (d *Dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || !worthResolving(host) {
		return d.base(ctx, network, addr)
	}
	if ip := d.remembered(host); ip != "" {
		if conn, err := d.try(ctx, network, net.JoinHostPort(ip, port)); err == nil {
			return conn, nil
		}
	}
	conn, firstErr := d.try(ctx, network, addr)
	if firstErr == nil {
		return conn, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	budget := d.DoHBudget
	if budget <= 0 {
		budget = defaultDoHBudget
	}
	dohCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	tried := map[string]bool{}
	for _, endpoint := range d.Resolvers {
		if dohCtx.Err() != nil {
			break
		}
		// One service's answer can itself be unreachable; ask the next.
		for _, ip := range d.query(dohCtx, endpoint, host) {
			if tried[ip] {
				continue
			}
			tried[ip] = true
			if conn, err := d.try(dohCtx, network, net.JoinHostPort(ip, port)); err == nil {
				d.remember(host, ip)
				return conn, nil
			}
			if dohCtx.Err() != nil {
				break
			}
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, firstErr
}

func (d *Dialer) try(ctx context.Context, network, addr string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, d.Attempt)
	defer cancel()
	return d.base(ctx, network, addr)
}

// worthResolving reports whether host is a public-looking name; addresses
// and single-label or local names never go through DoH.
func worthResolving(host string) bool {
	return net.ParseIP(host) == nil && strings.Contains(host, ".") && !strings.HasSuffix(host, ".local") && !strings.HasSuffix(host, ".localhost")
}

func (d *Dialer) remembered(host string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.known[host]
}

func (d *Dialer) remember(host, ip string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.known[host] = ip
}

// maxCandidates bounds how many fallback addresses are tried per connection.
const maxCandidates = 4

// query asks one DoH endpoint for host's IPv4 addresses.
func (d *Dialer) query(ctx context.Context, endpoint, host string) []string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?type=A&name="+host, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept", "application/dns-json")
	resp, err := d.lookup.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var answer struct {
		Answer []struct {
			Type int    `json:"type"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	if json.NewDecoder(resp.Body).Decode(&answer) != nil {
		return nil
	}
	var ips []string
	for _, a := range answer.Answer {
		if a.Type == 1 && net.ParseIP(a.Data) != nil && len(ips) < maxCandidates {
			ips = append(ips, a.Data)
		}
	}
	return ips
}
