package crawler

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LiLQD/DeltaPrice/internal/crawler/gearvn"
)

const productURL = "https://gearvn.com/products/test-product"

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testFetcher(t *testing.T, h http.HandlerFunc) *Fetcher {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	f, err := NewFetcher(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)
	// Only this test transport rewrites the destination. Production has no
	// configurable host, proxy, resolver, or insecure TLS escape hatch.
	base := server.Client().Transport
	f.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		cl := r.Clone(r.Context())
		u, _ := url.Parse(server.URL)
		cl.URL = u.ResolveReference(&url.URL{Path: r.URL.Path})
		resp, e := base.RoundTrip(cl)
		if resp != nil {
			resp.Request = r
		}
		return resp, e
	})
	f.config.Interval = 0
	return f
}

func kind(t *testing.T, err error, want string) {
	t.Helper()
	var f *Failure
	if !errors.As(err, &f) || f.Kind != want {
		t.Fatalf("want %s, got %v", want, err)
	}
}

func TestStatusOutcomesAndRetryBudget(t *testing.T) {
	for _, tt := range []struct {
		status   int
		kind     string
		attempts int
	}{{401, "access_denied", 1}, {403, "access_denied", 1}, {429, "throttled", 1}, {404, "not_found", 1}, {410, "not_found", 1}, {500, "http_error", 2}, {502, "http_error", 2}, {503, "http_error", 2}, {504, "http_error", 2}, {501, "http_error", 1}} {
		t.Run(fmt.Sprint(tt.status), func(t *testing.T) {
			var calls atomic.Int32
			f := testFetcher(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(tt.status)
			})
			_, _, err := f.get(context.Background(), productURL)
			kind(t, err, tt.kind)
			if int(calls.Load()) != tt.attempts || f.requests != tt.attempts {
				t.Fatalf("calls=%d requests=%d", calls.Load(), f.requests)
			}
			if tt.status == 429 {
				var e *Failure
				errors.As(err, &e)
				if e.RetryAfter == "" {
					t.Fatal("missing retry-after")
				}
			}
		})
	}
}

func TestTransientRecovery(t *testing.T) {
	var calls atomic.Int32
	f := testFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html>ok</html>")
	})
	b, final, e := f.get(context.Background(), productURL)
	if e != nil || string(b) != "<html>ok</html>" || final != productURL || f.requests != 2 {
		t.Fatalf("%s %s %v requests=%d", b, final, e, f.requests)
	}
}

func TestRedirectValidationAndAccounting(t *testing.T) {
	for _, location := range []string{"http://gearvn.com/products/other", "https://127.0.0.1/products/other", "https://gearvn.com/api/products", "https://gearvn.com/products/other?variant=2", "https://evil.test/products/other"} {
		t.Run(location, func(t *testing.T) {
			f := testFetcher(t, func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Location", location); w.WriteHeader(302) })
			_, _, e := f.get(context.Background(), productURL)
			kind(t, e, "invalid_url")
			if f.requests != 1 {
				t.Fatal("followed unsafe redirect")
			}
		})
	}
	f := testFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/products/test-product" {
			http.Redirect(w, r, "/products/other", 302)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "ok")
	})
	_, final, e := f.get(context.Background(), productURL)
	if e != nil || final != gearvn.Origin+"/products/other" || f.requests != 2 {
		t.Fatal(final, e, f.requests)
	}
	f.config.MaxRequests = 2
	_, _, e = f.get(context.Background(), productURL)
	kind(t, e, "budget_exhausted")
	loop := testFetcher(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/products/test-product", 302) })
	_, _, e = loop.get(context.Background(), productURL)
	kind(t, e, "invalid_url")
	if loop.requests != 4 {
		t.Fatal(loop.requests)
	}
}

func TestResponseLimitsAndContent(t *testing.T) {
	for _, tt := range []struct {
		name, contentType, body, kind string
		limit                         int64
	}{
		{"large", "text/html", "12345", "invalid_content", 4},
		{"json", "application/json", "{}", "invalid_content", 1024},
		{"charset", "text/html; charset=windows-1252", "<html>", "invalid_content", 1024},
		{"challenge", "text/html", "<title>Just a moment...</title>", "access_denied", 1024},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := testFetcher(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tt.contentType)
				fmt.Fprint(w, tt.body)
			})
			f.config.MaxBodyBytes = tt.limit
			_, _, e := f.get(context.Background(), productURL)
			kind(t, e, tt.kind)
			if f.requests != 1 {
				t.Fatal("retried content failure")
			}
		})
	}
}

func TestDecompressedBodyLimit(t *testing.T) {
	f := testFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Content-Encoding", "gzip")
		z := gzip.NewWriter(w)
		fmt.Fprint(z, strings.Repeat("a", 4096))
		z.Close()
	})
	f.config.MaxBodyBytes = 128
	_, _, err := f.get(context.Background(), productURL)
	kind(t, err, "invalid_content")
}

func TestTimeoutCancellationAndPacing(t *testing.T) {
	f := testFetcher(t, func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	f.client.Timeout = 20 * time.Millisecond
	_, _, err := f.get(context.Background(), productURL)
	kind(t, err, "timeout")
	if f.requests != 1 {
		t.Fatal("retried timeout")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err = f.get(ctx, productURL)
	kind(t, err, "cancelled")
	if f.requests != 1 {
		t.Fatal("request after cancellation")
	}
	f = testFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "ok")
	})
	f.config.Interval = 40 * time.Millisecond
	if _, _, e := f.get(context.Background(), productURL); e != nil {
		t.Fatal(e)
	}
	first := f.lastStart
	if _, _, e := f.get(context.Background(), productURL); e != nil {
		t.Fatal(e)
	}
	if f.lastStart.Sub(first) < f.config.Interval {
		t.Fatal("request pacing violated")
	}
	ctx, cancel = context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	_, _, err = f.get(ctx, productURL)
	kind(t, err, "timeout")
	if f.requests != 2 {
		t.Fatal("started request during cancelled pacing")
	}
}

func TestRetryAfterAndRunDeadline(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	for _, tt := range []struct {
		s    string
		want time.Duration
	}{{"12", 12 * time.Second}, {now.Add(30 * time.Second).Format(http.TimeFormat), 30 * time.Second}, {"invalid", 0}, {"-1", 0}, {"999999999999", 365 * 24 * time.Hour}} {
		if got := retryDelay(tt.s, now); got != tt.want {
			t.Fatalf("%q: %v", tt.s, got)
		}
	}
	f := testFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(503)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	_, _, err := f.get(ctx, productURL)
	kind(t, err, "timeout")
	if f.requests != 1 {
		t.Fatal("ignored retry-after")
	}
}

func TestSSRFAndPinnedDial(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "192.0.2.1", "198.18.0.1", "198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1", "::", "::1", "fc00::1", "fe80::1", "ff02::1", "::ffff:127.0.0.1", "64:ff9b::a00:1", "2001:db8::1", "2002:7f00:1::", "::127.0.0.1", "3fff::1"} {
		if publicIP(netip.MustParseAddr(s)) {
			t.Fatal("allowed special address", s)
		}
	}
	for _, s := range []string{"1.1.1.1", "8.8.8.8", "2606:4700::1111"} {
		if !publicIP(netip.MustParseAddr(s)) {
			t.Fatal("rejected public address", s)
		}
	}
	called := false
	_, err := dialChecked(context.Background(), "tcp", "443", []netip.Addr{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("127.0.0.1")}, func(context.Context, string, string) (net.Conn, error) { called = true; return nil, io.EOF })
	kind(t, err, "invalid_url")
	if called {
		t.Fatal("dialed mixed public/private DNS answer")
	}
	_, err = dialChecked(context.Background(), "tcp", "443", []netip.Addr{netip.MustParseAddr("1.1.1.1")}, func(ctx context.Context, network, address string) (net.Conn, error) {
		called = true
		if address != "1.1.1.1:443" {
			t.Fatal("DNS was not pinned", address)
		}
		return nil, io.EOF
	})
	if !called || !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	for _, target := range []string{"evil.test:443", "gearvn.com:80", "127.0.0.1:443"} {
		_, err := publicDialContext(context.Background(), "tcp", target)
		kind(t, err, "invalid_url")
	}
	f, _ := NewFetcher(DefaultConfig())
	defer f.Close()
	if f.client.Transport.(*http.Transport).Proxy != nil {
		t.Fatal("environment proxy enabled")
	}
}

func TestBodyClosedAndNetworkRetry(t *testing.T) {
	f, _ := NewFetcher(DefaultConfig())
	defer f.Close()
	f.config.Interval = 0
	closed := false
	f.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/html"}}, Body: &trackedBody{Reader: strings.NewReader("ok"), closed: &closed}, Request: r}, nil
	})
	if _, _, e := f.get(context.Background(), productURL); e != nil || !closed {
		t.Fatal(e, closed)
	}
	f.requests = 0
	f.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF })
	_, _, err := f.get(context.Background(), productURL)
	kind(t, err, "network")
	if f.requests != 2 {
		t.Fatal(f.requests)
	}
}

type trackedBody struct {
	*strings.Reader
	closed *bool
}

func (b *trackedBody) Close() error { *b.closed = true; return nil }

func TestConfigLimits(t *testing.T) {
	if e := DefaultConfig().Validate(); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*Config){func(c *Config) { c.Interval = time.Second }, func(c *Config) { c.RequestTimeout = 0 }, func(c *Config) { c.RunTimeout = 4 * time.Minute }, func(c *Config) { c.MaxRequests = 11 }, func(c *Config) { c.MaxBodyBytes = 6 << 20 }, func(c *Config) { c.Retries = 2 }} {
		c := DefaultConfig()
		mutate(&c)
		if _, e := NewFetcher(c); e == nil {
			t.Fatal("accepted unsafe config", c)
		}
	}
}
