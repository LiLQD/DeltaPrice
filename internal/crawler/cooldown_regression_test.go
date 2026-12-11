package crawler

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func response(r *http.Request, status int, headers http.Header, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader(body)), Request: r}
}

func TestCooldownAfterDisabledOrExhaustedRetries(t *testing.T) {
	for _, retries := range []int{0, 1} {
		for _, date := range []bool{false, true} {
			t.Run(fmt.Sprintf("retries=%d/date=%v", retries, date), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					f, err := NewFetcher(DefaultConfig())
					if err != nil {
						t.Fatal(err)
					}
					defer f.Close()
					f.config.Retries = retries
					var blockedAt, nextAt time.Time
					attempts := 0
					f.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
						if r.URL.Path == "/robots.txt" {
							return response(r, 200, http.Header{"Content-Type": []string{"text/plain"}}, "User-agent: *\nAllow: /\n"), nil
						}
						if r.URL.Path == "/products/test-product" {
							attempts++
							h := http.Header{}
							if attempts == retries+1 {
								blockedAt = time.Now()
								v := "10"
								if date {
									v = blockedAt.Add(10 * time.Second).UTC().Format(http.TimeFormat)
								}
								h.Set("Retry-After", v)
							}
							return response(r, 503, h, ""), nil
						}
						nextAt = time.Now()
						return response(r, 404, http.Header{}, ""), nil
					})
					var out bytes.Buffer
					summary, err := Run(context.Background(), f, []string{productURL, productURL + "-other"}, &out)
					if err == nil || summary.Failed != 2 {
						t.Fatalf("unexpected run %+v %v output=%s", summary, err, out.String())
					}
					if nextAt.Sub(blockedAt) < 10*time.Second {
						t.Fatalf("next URL requested after %v despite 10s cooldown", nextAt.Sub(blockedAt))
					}
				})
			})
		}
	}
}

func TestRedirectCooldown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, _ := NewFetcher(DefaultConfig())
		defer f.Close()
		var first, next time.Time
		f.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/products/test-product" {
				first = time.Now()
				return response(r, 302, http.Header{"Location": []string{"/products/other"}, "Retry-After": []string{"10"}}, ""), nil
			}
			next = time.Now()
			return response(r, 200, http.Header{"Content-Type": []string{"text/html"}}, "ok"), nil
		})
		if _, _, err := f.get(context.Background(), productURL); err != nil {
			t.Fatal(err)
		}
		if next.Sub(first) < 10*time.Second {
			t.Fatalf("redirect requested after %v despite 10s cooldown", next.Sub(first))
		}
	})
}

func TestCooldownBeyondRunBudgetStopsImmediately(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, _ := NewFetcher(DefaultConfig())
		defer f.Close()
		f.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/robots.txt" {
				return response(r, 200, http.Header{"Content-Type": []string{"text/plain"}}, "User-agent: *\nAllow: /\n"), nil
			}
			return response(r, 503, http.Header{"Retry-After": []string{"3600"}}, ""), nil
		})
		start := time.Now()
		var out bytes.Buffer
		s, err := Run(context.Background(), f, []string{productURL, productURL + "-other"}, &out)
		if err == nil || !s.Stopped || s.Requests != 2 || s.Failed != 1 || s.Skipped != 1 {
			t.Fatalf("cooldown not deferred: %+v %v", s, err)
		}
		if time.Since(start) >= time.Minute {
			t.Fatal("waited out impossible cooldown")
		}
	})
}

func TestCooldownWaitCanBeCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, _ := NewFetcher(DefaultConfig())
		defer f.Close()
		f.config.Retries = 0
		f.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return response(r, 503, http.Header{"Retry-After": []string{"10"}}, ""), nil
		})
		_, _, err := f.get(context.Background(), productURL)
		kind(t, err, "http_error")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() { time.Sleep(3 * time.Second); cancel() }()
		_, _, err = f.get(ctx, productURL+"-other")
		kind(t, err, "cancelled")
		if f.requests != 1 {
			t.Fatal("sent a request during cancelled cooldown")
		}
	})
}

func TestSuccessfulResponseRetainedBeforeCooldown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, _ := NewFetcher(DefaultConfig())
		defer f.Close()
		f.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return response(r, 200, http.Header{"Content-Type": []string{"text/html"}, "Retry-After": []string{"3600"}}, "ok"), nil
		})
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		body, _, err := f.get(ctx, productURL)
		if err != nil || string(body) != "ok" {
			t.Fatalf("discarded successful response: %s %v", body, err)
		}
		_, _, err = f.get(ctx, productURL+"-other")
		kind(t, err, "timeout")
		if f.requests != 1 {
			t.Fatal("sent request beyond cooldown budget")
		}
	})
}
