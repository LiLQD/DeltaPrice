package crawler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/LiLQD/DeltaPrice/internal/crawler/gearvn"
)

const UserAgent = "DeltaPrice/0.1 (+https://github.com/LiLQD/DeltaPrice)"

type Failure struct {
	Kind       string `json:"kind"`
	Message    string `json:"message"`
	RetryAfter string `json:"retry_after,omitempty"`
}

func (e *Failure) Error() string            { return e.Message }
func failure(kind, message string) *Failure { return &Failure{Kind: kind, Message: message} }

type Config struct {
	Interval       time.Duration
	RequestTimeout time.Duration
	RunTimeout     time.Duration
	MaxRequests    int
	MaxBodyBytes   int64
	Retries        int
}

func DefaultConfig() Config {
	return Config{
		Interval:       2 * time.Second,
		RequestTimeout: 25 * time.Second,
		RunTimeout:     3 * time.Minute,
		MaxRequests:    10,
		MaxBodyBytes:   5 << 20,
		Retries:        1,
	}
}
func (c Config) Validate() error {
	if c.Interval < 2*time.Second || c.RequestTimeout <= 0 || c.RequestTimeout > 25*time.Second || c.RunTimeout <= 0 || c.RunTimeout > 3*time.Minute || c.MaxRequests < 1 || c.MaxRequests > 10 || c.MaxBodyBytes < 1 || c.MaxBodyBytes > 5<<20 || c.Retries < 0 || c.Retries > 1 {
		return fmt.Errorf("configuration exceeds Phase 1 safety limits")
	}
	return nil
}

// Fetcher owns a single sequential run. Its counters and pacing are deliberately
// not shared across goroutines; the CLI never starts concurrent workers.
type Fetcher struct {
	client    *http.Client
	config    Config
	requests  int
	lastStart time.Time
	notBefore time.Time
	allowed   func(string) bool
}

func NewFetcher(c Config) (*Fetcher, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           publicDialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: c.RequestTimeout,
		IdleConnTimeout:       30 * time.Second,
		MaxConnsPerHost:       1,
		MaxIdleConnsPerHost:   1,
	}
	client := &http.Client{
		Transport:     transport,
		Timeout:       c.RequestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Fetcher{client: client, config: c}, nil
}
func (f *Fetcher) Close() { f.client.CloseIdleConnections() }

var specialNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
}

var globalIPv6 = netip.MustParsePrefix("2000::/3")
var documentationIPv6 = netip.MustParsePrefix("3fff::/20")

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	if ip.Is6() && (!globalIPv6.Contains(ip) || documentationIPv6.Contains(ip)) {
		return false
	}
	for _, p := range specialNetworks {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// Resolve once per connection and dial the checked numeric address, retaining
// the original hostname for HTTP Host and TLS certificate validation. There is
// no second DNS resolution between validation and connection (rebinding).
func publicDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host != "gearvn.com" || port != "443" {
		return nil, failure("invalid_url", "connection target rejected")
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, fmt.Errorf("resolve retailer: %w", err)
	}
	return dialChecked(ctx, network, port, ips, (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext)
}
func dialChecked(ctx context.Context, network, port string, ips []netip.Addr, dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	if len(ips) == 0 {
		return nil, failure("network", "retailer DNS returned no addresses")
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return nil, failure("invalid_url", "non-public retailer address rejected")
		}
	}
	var last error
	for _, ip := range ips {
		conn, err := dial(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, last
}

func wait(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
func classify(err error) *Failure {
	var f *Failure
	if errors.As(err, &f) {
		return f
	}
	if errors.Is(err, context.Canceled) {
		return failure("cancelled", "run cancelled")
	}
	var n net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &n) && n.Timeout()) {
		return failure("timeout", "request or run deadline exceeded")
	}
	return failure("network", "retailer request failed")
}

func (f *Fetcher) get(ctx context.Context, raw string) ([]byte, string, error) {
	if raw != gearvn.Origin+"/robots.txt" {
		if _, err := gearvn.ValidateURL(raw); err != nil {
			return nil, "", failure("invalid_url", err.Error())
		}
	}
	for redirects := 0; redirects <= 3; redirects++ {
		if f.allowed != nil && !f.allowed(raw) {
			return nil, "", failure("policy_denied", "robots policy disallows request")
		}
		var resp *http.Response
		for attempt := 0; attempt <= f.config.Retries; attempt++ {
			if f.requests >= f.config.MaxRequests {
				return nil, "", failure("budget_exhausted", "request budget exhausted")
			}
			if e := f.cooldownFailure(ctx); e != nil {
				return nil, "", e
			}
			nextStart := f.lastStart.Add(f.config.Interval)
			if f.notBefore.After(nextStart) {
				nextStart = f.notBefore
			}
			if err := wait(ctx, time.Until(nextStart)); err != nil {
				return nil, "", classify(err)
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
			if err != nil {
				return nil, "", failure("invalid_url", "invalid request URL")
			}
			req.Header.Set("User-Agent", UserAgent)
			req.Header.Set("Accept", "text/html,text/plain;q=0.9")
			f.requests++
			f.lastStart = time.Now()
			resp, err = f.client.Do(req)
			if err != nil {
				e := classify(err)
				if attempt < f.config.Retries && e.Kind == "network" && ctx.Err() == nil {
					if err := wait(ctx, time.Second+time.Duration(rand.IntN(500))*time.Millisecond); err != nil {
						return nil, "", classify(err)
					}
					continue
				}
				return nil, "", e
			}
			// Cooldowns belong to the retailer, not to a retry attempt. Remember
			// them for redirects and subsequent products, even with no retries.
			receivedAt := time.Now()
			if delay := retryDelay(resp.Header.Get("Retry-After"), receivedAt); delay > 0 {
				until := receivedAt.Add(delay)
				if until.After(f.notBefore) {
					f.notBefore = until
				}
			}
			if resp.StatusCode != 200 && resp.StatusCode != 429 && resp.StatusCode != 401 && resp.StatusCode != 403 {
				if e := f.cooldownFailure(ctx); e != nil {
					resp.Body.Close()
					return nil, "", e
				}
			}
			if (resp.StatusCode == 500 || resp.StatusCode == 502 || resp.StatusCode == 503 || resp.StatusCode == 504) && attempt < f.config.Retries {
				resp.Body.Close()
				delay := time.Second + time.Duration(rand.IntN(500))*time.Millisecond
				if err := wait(ctx, delay); err != nil {
					return nil, "", classify(err)
				}
				continue
			}
			break
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			resp.Body.Close()
			next, err := resp.Location()
			if err != nil || raw == gearvn.Origin+"/robots.txt" {
				return nil, "", failure("invalid_url", "redirect rejected")
			}
			if _, err := gearvn.ValidateURL(next.String()); err != nil {
				return nil, "", failure("invalid_url", "redirect target rejected")
			}
			raw = next.String()
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			kind := "http_error"
			switch resp.StatusCode {
			case 401, 403:
				kind = "access_denied"
			case 429:
				kind = "throttled"
			case 404, 410:
				kind = "not_found"
			}
			e := failure(kind, fmt.Sprintf("retailer returned HTTP %d", resp.StatusCode))
			if f.notBefore.After(time.Now()) {
				e.RetryAfter = f.notBefore.UTC().Format(time.RFC3339Nano)
			}
			return nil, "", e
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, f.config.MaxBodyBytes+1))
		resp.Body.Close()
		if err != nil {
			return nil, "", classify(err)
		}
		if int64(len(body)) > f.config.MaxBodyBytes {
			return nil, "", failure("invalid_content", "response body exceeds limit")
		}
		media, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
		want := "text/html"
		if raw == gearvn.Origin+"/robots.txt" {
			want = "text/plain"
		}
		if err != nil || media != want || (params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8")) {
			return nil, "", failure("invalid_content", "unexpected response content type or charset")
		}
		lower := strings.ToLower(string(body))
		if strings.Contains(lower, "<title>just a moment") || strings.Contains(lower, "<title>attention required!") {
			return nil, "", failure("access_denied", "retailer challenge page; run stopped")
		}
		return body, raw, nil
	}
	return nil, "", failure("invalid_url", "too many redirects")
}

func (f *Fetcher) cooldownFailure(ctx context.Context) *Failure {
	if err := ctx.Err(); err != nil {
		return classify(err)
	}
	if deadline, ok := ctx.Deadline(); ok && !f.notBefore.Before(deadline) {
		return &Failure{Kind: "timeout", Message: "retailer cooldown exceeds remaining run budget; run deferred", RetryAfter: f.notBefore.UTC().Format(time.RFC3339Nano)}
	}
	return nil
}

func retryDelay(s string, now time.Time) time.Duration {
	s = strings.TrimSpace(s)
	digits := s != ""
	for _, c := range s {
		if c < '0' || c > '9' {
			digits = false
			break
		}
	}
	if digits {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 365 * 24 * time.Hour
		}
		if n > 86400*365 {
			return 365 * 24 * time.Hour
		}
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(s); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return 0
}
