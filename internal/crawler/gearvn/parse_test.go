package gearvn

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LiLQD/DeltaPrice/internal/product"
)

const testURL = "https://gearvn.com/products/test-product"

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name + ".html")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func synthetic(body string) string {
	return `<html><head><link rel="canonical" href="` + testURL + `"><script type="application/ld+json">` + body + `</script></head><body></body></html>`
}
func sample() map[string]any {
	return map[string]any{"@type": "Product", "url": testURL, "name": "Test product", "sku": "TEST-1", "offers": map[string]any{"@type": "Offer", "url": testURL, "price": 100000, "priceCurrency": "VND", "availability": "https://schema.org/InStock"}}
}
func encode(t *testing.T, v any) string {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}

func TestRecordedProducts(t *testing.T) {
	for _, tt := range []struct {
		name, url, sku                 string
		selling, reference, structured int64
	}{
		{"monitor", "https://gearvn.com/products/man-hinh-asus-proart-pa279crv-27-ips-4k-usbc-chuyen-do-hoa", "MAN-ASU-PROART-PA279CRV", 11990000, 16990000, 12990000},
		{"laptop", "https://gearvn.com/products/laptop-gaming-acer-aspire-7-a715-59g-59rd", "LAP-ACER-ASPIRE-7-A715-59G-59RD", 23590000, 35990000, 35990000},
	} {
		t.Run(tt.name, func(t *testing.T) {
			at := time.Date(2026, 12, 11, 20, 0, 0, 0, time.FixedZone("ICT", 7*3600))
			got, err := Parse(strings.NewReader(fixture(t, tt.name)), tt.url, at)
			if err != nil {
				t.Fatal(err)
			}
			if got.SKU != tt.sku || got.URL != tt.url || got.Stock != product.InStock || got.Currency != "VND" || !got.ObservedAt.Equal(at) || got.ObservedAt.Location() != time.UTC {
				t.Fatalf("bad identity/state: %+v", got)
			}
			if got.SellingPrice == nil || got.SellingPrice.VND != tt.selling || got.SellingPrice.Source != "jsonld:Product.offers.price" {
				t.Fatalf("selling: %+v", got.SellingPrice)
			}
			if got.ReferencePrice == nil || got.ReferencePrice.VND != tt.reference || got.ReferencePrice.Source != "html:primary_product_price.line-through" {
				t.Fatalf("reference: %+v", got.ReferencePrice)
			}
			if got.StructuredReferencePrice == nil || got.StructuredReferencePrice.VND != tt.structured {
				t.Fatalf("structured: %+v", got.StructuredReferencePrice)
			}
			if got.ProductID != "" || got.VariantID != "" {
				t.Fatal("fabricated internal identity")
			}
			if (tt.name == "monitor") != contains(got.Warnings, "reference_price_sources_differ") {
				t.Fatalf("warnings: %v", got.Warnings)
			}
		})
	}
}
func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestJSONLDShapesAndStock(t *testing.T) {
	for _, shape := range []string{"object", "array", "graph"} {
		for _, stock := range []struct {
			raw  string
			want product.Stock
		}{{"https://schema.org/InStock", product.InStock}, {"https://schema.org/OutOfStock", product.OutOfStock}, {"https://schema.org/PreOrder", product.Unknown}, {"", product.Unknown}} {
			t.Run(shape+stock.raw, func(t *testing.T) {
				p := sample()
				p["@type"] = []string{"Thing", "Product"}
				o := p["offers"].(map[string]any)
				o["availability"] = stock.raw
				o["price"] = "9007199254740993"
				p["offers"] = []any{o}
				var root any = p
				if shape == "array" {
					root = []any{map[string]any{"@type": "BreadcrumbList"}, p}
				}
				if shape == "graph" {
					root = map[string]any{"@graph": []any{p}}
				}
				got, e := Parse(strings.NewReader(synthetic(encode(t, root))), testURL, time.Now())
				if e != nil {
					t.Fatal(e)
				}
				if got.Stock != stock.want || got.SellingPrice.VND != 9007199254740993 || got.ReferencePrice != nil {
					t.Fatalf("bad result: %+v", got)
				}
			})
		}
	}
}

func TestInvalidProduct(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"missing name", func(p map[string]any) { delete(p, "name") }},
		{"missing sku", func(p map[string]any) { delete(p, "sku") }},
		{"wrong product url", func(p map[string]any) { p["url"] = testURL + "-other" }},
		{"missing offer", func(p map[string]any) { delete(p, "offers") }},
		{"multiple variants", func(p map[string]any) { p["offers"] = []any{p["offers"], p["offers"]} }},
		{"aggregate offer", func(p map[string]any) { p["offers"].(map[string]any)["@type"] = "AggregateOffer" }},
		{"offer mismatch", func(p map[string]any) { p["offers"].(map[string]any)["url"] = testURL + "-other" }},
		{"currency", func(p map[string]any) { p["offers"].(map[string]any)["priceCurrency"] = "USD" }},
		{"member", func(p map[string]any) { p["offers"].(map[string]any)["validForMemberTier"] = "Gold" }},
		{"quantity", func(p map[string]any) { p["offers"].(map[string]any)["eligibleQuantity"] = 2 }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			p := sample()
			tt.mutate(p)
			if got, e := Parse(strings.NewReader(synthetic(encode(t, p))), testURL, time.Now()); e == nil || got != nil {
				t.Fatalf("accepted invalid product: %+v %v", got, e)
			}
		})
	}
	for _, v := range []any{nil, 0, -1, 1.5, "1e6", "100.00", "12.000", "9223372036854775808", "NaN", true} {
		t.Run(encode(t, v), func(t *testing.T) {
			p := sample()
			p["offers"].(map[string]any)["price"] = v
			if _, e := Parse(strings.NewReader(synthetic(encode(t, p))), testURL, time.Now()); e == nil {
				t.Fatalf("accepted price %v", v)
			}
		})
	}
	for _, body := range []string{`{`, `true`, `{"@graph":true}`, encode(t, []any{sample(), sample()})} {
		if _, e := Parse(strings.NewReader(synthetic(body)), testURL, time.Now()); e == nil {
			t.Fatalf("accepted invalid JSON-LD %s", body)
		}
	}
}

func TestCanonicalAndUnrelatedOffers(t *testing.T) {
	p := sample()
	other := sample()
	other["url"] = testURL + "-other"
	p["offers"] = []any{p["offers"], map[string]any{"@type": "Offer", "url": testURL + "-accessory", "price": 1, "priceCurrency": "VND"}}
	body := synthetic(encode(t, []any{other, p}))
	if got, e := Parse(strings.NewReader(body), testURL, time.Now()); e != nil || got.SellingPrice.VND != 100000 {
		t.Fatalf("%+v %v", got, e)
	}
	for _, changed := range []string{strings.Replace(body, `rel="canonical"`, `rel="alternate"`, 1), strings.Replace(body, `href="`+testURL, `href="`+testURL+"-wrong", 1), strings.Replace(body, "</head>", `<link rel="canonical" href="`+testURL+`"></head>`, 1)} {
		if _, e := Parse(strings.NewReader(changed), testURL, time.Now()); e == nil {
			t.Fatal("accepted bad canonical")
		}
	}
}

func TestNumericPricePreservesInt64(t *testing.T) {
	p := sample()
	p["offers"].(map[string]any)["price"] = json.Number("9007199254740993")
	got, err := Parse(strings.NewReader(synthetic(encode(t, p))), testURL, time.Now())
	if err != nil || got.SellingPrice.VND != 9007199254740993 {
		t.Fatalf("lost integer precision: %+v %v", got, err)
	}
}

func TestOptionalReferenceAndHiddenSKU(t *testing.T) {
	p := sample()
	p["offers"].(map[string]any)["priceSpecification"] = map[string]any{
		"@type": "UnitPriceSpecification", "priceType": "https://schema.org/StrikethroughPrice", "price": "bad", "priceCurrency": "VND",
	}
	got, err := Parse(strings.NewReader(synthetic(encode(t, p))), testURL, time.Now())
	if err != nil || got.StructuredReferencePrice != nil || !contains(got.Warnings, "invalid_structured_reference_price") {
		t.Fatalf("invalid optional price: %+v %v", got, err)
	}
	body := fixture(t, "monitor")
	url := "https://gearvn.com/products/man-hinh-asus-proart-pa279crv-27-ips-4k-usbc-chuyen-do-hoa"
	body = strings.Replace(body, "<span>MAN-ASU-PROART-PA279CRV</span>", "<script>MAN-ASU-PROART-PA279CRV</script>", 1)
	got, err = Parse(strings.NewReader(body), url, time.Now())
	if err != nil || got.ReferencePrice != nil {
		t.Fatalf("hidden SKU must not identify visible price block: %+v %v", got, err)
	}
}

func TestVisiblePriceSafety(t *testing.T) {
	body := fixture(t, "monitor")
	url := "https://gearvn.com/products/man-hinh-asus-proart-pa279crv-27-ips-4k-usbc-chuyen-do-hoa"
	if _, e := Parse(strings.NewReader(strings.Replace(body, "11.990.000đ", "10.990.000đ", 1)), url, time.Now()); e == nil {
		t.Fatal("accepted conflicting selling price")
	}
	// A recommendation and a bundle outside the primary heading's container
	// cannot replace the product reference price.
	body = strings.Replace(body, "</body>", `<div><p><span>1đ</span><span class="line-through">2đ</span>(Đã bao gồm VAT)</p></div></body>`, 1)
	got, e := Parse(strings.NewReader(body), url, time.Now())
	if e != nil || got.ReferencePrice.VND != 16990000 {
		t.Fatalf("%+v %v", got, e)
	}
	for _, changed := range []string{strings.Replace(body, "text-[length:var(--font-size-22)]", "", 1), strings.Replace(body, "line-through", "", 1)} {
		got, e := Parse(strings.NewReader(changed), url, time.Now())
		if e != nil || got.ReferencePrice != nil {
			t.Fatalf("ambiguous reference must stay unknown: %+v %v", got, e)
		}
	}
}
