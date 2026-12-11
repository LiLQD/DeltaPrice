package gearvn

import (
	"strings"
	"testing"
	"time"
)

const monitorURL = "https://gearvn.com/products/man-hinh-asus-proart-pa279crv-27-ips-4k-usbc-chuyen-do-hoa"

func TestReferencePriceCannotEscapePrimaryRegion(t *testing.T) {
	body := strings.Replace(fixture(t, "monitor"), "text-[length:var(--font-size-22)]", "text-[length:var(--font-size-23)]", 1)
	recommendation := `<div><h2>Another product</h2><p><span class="text-[length:var(--font-size-22)]">11.990.000đ</span><span class="line-through">99.990.000đ</span></p></div>`
	body = strings.Replace(body, "</body>", recommendation+"</body>", 1)
	got, err := Parse(strings.NewReader(body), monitorURL, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.ReferencePrice != nil || !contains(got.Warnings, "displayed_reference_price_unavailable") {
		t.Fatalf("unsupported primary layout borrowed recommendation: %+v", got)
	}
}

func TestSellingConflictSurvivesReferenceFailures(t *testing.T) {
	for _, change := range []struct {
		name   string
		mutate func(string) string
	}{
		{"missing class", func(s string) string { return strings.Replace(s, "line-through", "", 1) }},
		{"malformed price", func(s string) string { return strings.Replace(s, "16.990.000đ", "not a price", 1) }},
		{"duplicate reference", func(s string) string {
			return strings.Replace(s, "</p>", `<span class="line-through">17.990.000đ</span></p>`, 1)
		}},
	} {
		t.Run(change.name, func(t *testing.T) {
			body := strings.Replace(fixture(t, "monitor"), "11.990.000đ", "10.990.000đ", 1)
			got, err := Parse(strings.NewReader(change.mutate(body)), monitorURL, time.Now())
			if err == nil || got != nil {
				t.Fatalf("conflicting visible selling evidence accepted: %+v %v", got, err)
			}
		})
	}
}

func TestPrimaryRegionBoundaries(t *testing.T) {
	for _, change := range []struct {
		name    string
		mutate  func(string) string
		unknown bool
	}{
		{"missing boundary", func(s string) string { return strings.Replace(s, `data-product-summary-region="true"`, "", 1) }, true},
		{"bundle slot", func(s string) string {
			return strings.Replace(s, "</p>", `</p><section data-content-slot="after_price"><div><span class="text-[length:var(--font-size-22)]">250.000đ</span><span class="line-through">490.000đ</span></div></section>`, 1)
		}, false},
		{"nested offer", func(s string) string {
			return strings.Replace(s, "</p>", `</p><a href="/products/accessory"><div><span class="text-[length:var(--font-size-22)]">250.000đ</span></div></a>`, 1)
		}, false},
		{"hidden price", func(s string) string {
			return strings.Replace(s, "</p>", `</p><div hidden><span class="text-[length:var(--font-size-22)]">1đ</span></div>`, 1)
		}, false},
	} {
		t.Run(change.name, func(t *testing.T) {
			got, err := Parse(strings.NewReader(change.mutate(fixture(t, "monitor"))), monitorURL, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if change.unknown {
				if got.ReferencePrice != nil || !contains(got.Warnings, "displayed_reference_price_unavailable") {
					t.Fatalf("unverified region: %+v", got)
				}
			} else if got.ReferencePrice == nil || got.ReferencePrice.VND != 16990000 {
				t.Fatalf("incorrect primary price: %+v", got)
			}
		})
	}
}
