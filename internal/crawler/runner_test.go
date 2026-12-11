package crawler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestRunDeduplicationAndProvenance(t *testing.T) {
	b, e := os.ReadFile("gearvn/testdata/monitor.html")
	if e != nil {
		t.Fatal(e)
	}
	url := "https://gearvn.com/products/man-hinh-asus-proart-pa279crv-27-ips-4k-usbc-chuyen-do-hoa"
	f := testFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != UserAgent {
			t.Error("missing honest user agent")
		}
		if r.URL.Path == "/robots.txt" {
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprint(w, "User-agent: *\nAllow: /\nDisallow: /api/\n")
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write(b)
	})
	var out bytes.Buffer
	s, e := Run(context.Background(), f, []string{url, url}, &out)
	if e != nil || s.Requested != 2 || s.Unique != 1 || s.Requests != 2 || s.Succeeded != 1 || s.Failed != 0 {
		t.Fatalf("%+v %v", s, e)
	}
	var r Result
	if e := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &r); e != nil {
		t.Fatal(e)
	}
	if r.Failure != nil || r.Observation.ReferencePrice.VND != 16990000 || r.Observation.StructuredReferencePrice.VND != 12990000 {
		t.Fatalf("%+v", r)
	}
}

func TestRunStopsOnDenialAndPolicies(t *testing.T) {
	for _, tt := range []struct {
		name, robots string
		status       int
		kind         string
		requests     int
	}{{"blocked", "User-agent: *\nAllow: /", 403, "access_denied", 2}, {"throttled", "User-agent: *\nAllow: /", 429, "throttled", 2}, {"robots disallow", "User-agent: *\nDisallow: /products/", 200, "policy_denied", 1}} {
		t.Run(tt.name, func(t *testing.T) {
			f := testFetcher(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/robots.txt" {
					w.Header().Set("Content-Type", "text/plain")
					fmt.Fprint(w, tt.robots)
					return
				}
				w.WriteHeader(tt.status)
			})
			var out bytes.Buffer
			s, e := Run(context.Background(), f, []string{productURL, productURL + "-other"}, &out)
			if e == nil || s.Requests != tt.requests || !s.Stopped || s.Skipped != 1 || s.Failed != 1 {
				t.Fatalf("%+v %v", s, e)
			}
			var r Result
			if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &r); err != nil {
				t.Fatal(err)
			}
			if r.Observation != nil || r.Failure == nil || r.Failure.Kind != tt.kind {
				t.Fatalf("%+v", r)
			}
		})
	}
}

func TestRunInvalidPolicyAndInput(t *testing.T) {
	f := testFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, "not robots")
	})
	var out bytes.Buffer
	s, e := Run(context.Background(), f, []string{productURL}, &out)
	if e == nil || s.Requests != 1 || s.Skipped != 1 || !s.Stopped || out.Len() != 0 {
		t.Fatal(s, e)
	}
	for _, urls := range [][]string{nil, {"https://evil.test/products/thing"}, {productURL, productURL, productURL, productURL, productURL, productURL}} {
		before := f.requests
		if _, e := Run(context.Background(), f, urls, &out); e == nil || before != f.requests {
			t.Fatal("invalid input fetched", urls)
		}
	}
}

func TestRunParseFailureDoesNotInventObservation(t *testing.T) {
	f := testFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprint(w, "User-agent: *\nAllow: /")
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html>missing product</html>")
	})
	var out bytes.Buffer
	s, e := Run(context.Background(), f, []string{productURL, productURL + "-other"}, &out)
	if e == nil || s.Requests != 3 || s.Failed != 2 || s.Succeeded != 0 || s.Stopped {
		t.Fatalf("%+v %v", s, e)
	}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var r Result
		if e := json.Unmarshal([]byte(line), &r); e != nil {
			t.Fatal(e)
		}
		if r.Observation != nil || r.Failure.Kind != "parse_failure" {
			t.Fatalf("%+v", r)
		}
	}
}

func TestRedirectHonorsPolicyAndBudget(t *testing.T) {
	f := testFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprint(w, "User-agent: *\nAllow: /\nDisallow: /products/blocked\n")
			return
		}
		http.Redirect(w, r, "/products/blocked", 302)
	})
	var out bytes.Buffer
	s, err := Run(context.Background(), f, []string{productURL}, &out)
	if err == nil || !s.Stopped || s.Requests != 2 {
		t.Fatalf("redirect policy: %+v %v", s, err)
	}
	var result Result
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &result); err != nil {
		t.Fatal(err)
	}
	if result.Failure.Kind != "policy_denied" {
		t.Fatal(result.Failure)
	}

	f = testFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, "User-agent: *\nAllow: /\n")
	})
	f.config.MaxRequests = 1
	out.Reset()
	s, err = Run(context.Background(), f, []string{productURL, productURL + "-other"}, &out)
	if err == nil || !s.Stopped || s.Requests != 1 || s.Skipped != 1 || s.Failed != 1 {
		t.Fatalf("budget: %+v %v", s, err)
	}
}
