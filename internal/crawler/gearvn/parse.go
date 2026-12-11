package gearvn

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/LiLQD/DeltaPrice/internal/product"
	"golang.org/x/net/html"
)

type schemaProduct struct {
	Type   json.RawMessage `json:"@type"`
	URL    string          `json:"url"`
	Name   string          `json:"name"`
	SKU    string          `json:"sku"`
	Brand  json.RawMessage `json:"brand"`
	Offers json.RawMessage `json:"offers"`
}

type schemaOffer struct {
	Type                 json.RawMessage `json:"@type"`
	URL                  string          `json:"url"`
	Price                json.RawMessage `json:"price"`
	Currency             string          `json:"priceCurrency"`
	Availability         string          `json:"availability"`
	Specification        json.RawMessage `json:"priceSpecification"`
	EligibleCustomerType json.RawMessage `json:"eligibleCustomerType"`
	EligibleQuantity     json.RawMessage `json:"eligibleQuantity"`
	Membership           json.RawMessage `json:"validForMemberTier"`
}

type priceSpecification struct {
	Type       json.RawMessage `json:"@type"`
	Price      json.RawMessage `json:"price"`
	Currency   string          `json:"priceCurrency"`
	PriceType  string          `json:"priceType"`
	Membership json.RawMessage `json:"validForMemberTier"`
}

func hasType(raw json.RawMessage, want string) bool {
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return single == want || single == "https://schema.org/"+want
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil {
		for _, s := range many {
			if s == want || s == "https://schema.org/"+want {
				return true
			}
		}
	}
	return false
}

func objects(raw json.RawMessage) ([]json.RawMessage, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, nil
	}
	if raw[0] == '[' {
		var list []json.RawMessage
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, err
		}
		return list, nil
	}
	if raw[0] != '{' {
		return nil, fmt.Errorf("expected JSON object or array")
	}
	return []json.RawMessage{raw}, nil
}

// collectProducts walks only JSON-LD roots and @graph, never recommendation
// properties or nested offers. Encoding/json bounds nesting before this walk.
func collectProducts(raw json.RawMessage, depth int) ([]schemaProduct, error) {
	if depth > 32 {
		return nil, fmt.Errorf("JSON-LD graph nesting too deep")
	}
	list, err := objects(raw)
	if err != nil {
		return nil, err
	}
	var out []schemaProduct
	for _, item := range list {
		var node struct {
			Type  json.RawMessage `json:"@type"`
			Graph json.RawMessage `json:"@graph"`
		}
		if err := json.Unmarshal(item, &node); err != nil {
			return nil, err
		}
		if hasType(node.Type, "Product") {
			var p schemaProduct
			if err := json.Unmarshal(item, &p); err != nil {
				return nil, err
			}
			out = append(out, p)
		}
		if len(node.Graph) > 0 {
			nested, err := collectProducts(node.Graph, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, nested...)
		}
	}
	return out, nil
}

var integer = regexp.MustCompile(`^[0-9]+$`)
var displayedMoney = regexp.MustCompile(`^(?:[0-9]+|[1-9][0-9]{0,2}(?:\.[0-9]{3})+)đ$`)

func parsePrice(raw json.RawMessage) (int64, error) {
	s := string(bytes.TrimSpace(raw))
	if strings.HasPrefix(s, `"`) {
		if err := json.Unmarshal(raw, &s); err != nil {
			return 0, err
		}
	}
	if !integer.MatchString(s) {
		return 0, fmt.Errorf("price must be an integer VND amount")
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("price must be positive and fit int64")
	}
	return n, nil
}

func present(raw json.RawMessage) bool { return len(raw) > 0 && string(bytes.TrimSpace(raw)) != "null" }

// Parse extracts only the primary offer for the fetched canonical listing.
// JavaScript and Next.js hydration payloads are never evaluated or decoded.
func Parse(r io.Reader, pageURL string, observedAt time.Time) (*product.Observation, error) {
	if _, err := ValidateURL(pageURL); err != nil {
		return nil, err
	}
	doc, err := html.Parse(r)
	if err != nil {
		return nil, fmt.Errorf("parse HTML: %w", err)
	}
	var canonicals []string
	var products []schemaProduct
	var parseErr error
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		if n.Data == "link" && token(attr(n, "rel"), "canonical") {
			canonicals = append(canonicals, attr(n, "href"))
		}
		if n.Data == "script" && strings.EqualFold(strings.TrimSpace(attr(n, "type")), "application/ld+json") {
			p, e := collectProducts(json.RawMessage(text(n)), 0)
			if e != nil {
				parseErr = fmt.Errorf("invalid JSON-LD: %w", e)
			}
			products = append(products, p...)
		}
	})
	if parseErr != nil {
		return nil, parseErr
	}
	if len(canonicals) != 1 || canonicals[0] != pageURL {
		return nil, fmt.Errorf("missing, ambiguous, or mismatched canonical URL")
	}
	var matches []schemaProduct
	for _, p := range products {
		if p.URL == pageURL {
			matches = append(matches, p)
		}
	}
	if len(matches) != 1 {
		return nil, fmt.Errorf("expected one matching Product, got %d", len(matches))
	}
	p := matches[0]
	if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.SKU) == "" {
		return nil, fmt.Errorf("Product requires name and SKU")
	}
	list, err := objects(p.Offers)
	if err != nil {
		return nil, fmt.Errorf("invalid offers: %w", err)
	}
	var offers []schemaOffer
	for _, raw := range list {
		var o schemaOffer
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, fmt.Errorf("invalid Offer: %w", err)
		}
		if o.URL == pageURL && hasType(o.Type, "Offer") {
			offers = append(offers, o)
		}
	}
	if len(offers) != 1 {
		return nil, fmt.Errorf("expected one matching Offer, got %d", len(offers))
	}
	o := offers[0]
	if o.Currency != "VND" {
		return nil, fmt.Errorf("offer currency must be VND")
	}
	if present(o.EligibleCustomerType) || present(o.EligibleQuantity) || present(o.Membership) {
		return nil, fmt.Errorf("conditional Offer is unsupported")
	}
	price, err := parsePrice(o.Price)
	if err != nil {
		return nil, err
	}
	result := &product.Observation{
		Retailer:     "gearvn",
		URL:          pageURL,
		SKU:          p.SKU,
		Name:         p.Name,
		Currency:     "VND",
		SellingPrice: &product.Price{VND: price, Source: "jsonld:Product.offers.price"},
		Stock:        product.Unknown,
		StockSource:  "jsonld:Product.offers.availability",
		ObservedAt:   observedAt.UTC(),
	}
	if len(p.Brand) > 0 {
		var brand struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(p.Brand, &result.Brand) != nil && json.Unmarshal(p.Brand, &brand) == nil {
			result.Brand = brand.Name
		}
	}
	switch o.Availability {
	case "https://schema.org/InStock", "http://schema.org/InStock":
		result.Stock = product.InStock
	case "https://schema.org/OutOfStock", "http://schema.org/OutOfStock":
		result.Stock = product.OutOfStock
	default:
		result.Warnings = append(result.Warnings, "availability_missing_or_unrecognized")
	}
	specs, err := objects(o.Specification)
	if err != nil {
		result.Warnings = append(result.Warnings, "invalid_structured_reference_price")
	} else {
		for _, raw := range specs {
			var s priceSpecification
			if json.Unmarshal(raw, &s) != nil || !hasType(s.Type, "UnitPriceSpecification") || s.PriceType != "https://schema.org/StrikethroughPrice" {
				continue
			}
			v, e := parsePrice(s.Price)
			if e != nil || s.Currency != "VND" || present(s.Membership) {
				result.Warnings = append(result.Warnings, "invalid_structured_reference_price")
				continue
			}
			if result.StructuredReferencePrice != nil {
				return nil, fmt.Errorf("ambiguous structured reference price")
			}
			result.StructuredReferencePrice = &product.Price{VND: v, Source: "jsonld:Product.offers.priceSpecification.StrikethroughPrice"}
		}
	}
	ref, visible, err := visiblePrices(doc, p.Name, p.SKU)
	if err != nil {
		return nil, err
	}
	if visible != nil && *visible != price {
		return nil, fmt.Errorf("visible selling price conflicts with JSON-LD")
	}
	if ref != nil {
		result.ReferencePrice = &product.Price{VND: *ref, Source: "html:primary_product_price.line-through"}
	} else {
		result.Warnings = append(result.Warnings, "displayed_reference_price_unavailable")
	}
	if result.ReferencePrice != nil && result.StructuredReferencePrice != nil && result.ReferencePrice.VND != result.StructuredReferencePrice.VND {
		result.Warnings = append(result.Warnings, "reference_price_sources_differ")
	}
	return result, nil
}

func walk(n *html.Node, f func(*html.Node)) {
	f(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, f)
	}
}
func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
func token(s, want string) bool {
	for _, v := range strings.Fields(s) {
		if v == want {
			return true
		}
	}
	return false
}
func text(n *html.Node) string {
	var b strings.Builder
	walk(n, func(c *html.Node) {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	})
	return b.String()
}
func normalized(s string) string { return strings.Join(strings.Fields(s), " ") }

func visibleText(n *html.Node) string {
	if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style" || n.Data == "template" || n.Data == "noscript" || attr(n, "aria-hidden") == "true") {
		return ""
	}
	for _, a := range n.Attr {
		if a.Key == "hidden" {
			return ""
		}
	}
	if n.Type == html.TextNode {
		return n.Data
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(visibleText(c))
	}
	return b.String()
}

// primaryRegion requires the observed semantic boundary as well as the product
// heading and standalone SKU. It never expands the search to body/html.
func primaryRegion(doc *html.Node, name, sku string) *html.Node {
	var regions []*html.Node
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode || attr(n, "data-product-summary-region") != "true" || hiddenAncestor(n) {
			return
		}
		headings, hasSKU := 0, false
		walkPrimary(n, n, func(c *html.Node) {
			if c.Type == html.ElementNode && c.Data == "h1" && normalized(visibleText(c)) == normalized(name) {
				headings++
			}
			if c.Type == html.TextNode && strings.TrimSpace(c.Data) == sku {
				hasSKU = true
			}
		})
		if headings == 1 && hasSKU {
			regions = append(regions, n)
		}
	})
	if len(regions) != 1 {
		return nil
	}
	return regions[0]
}

func hiddenAncestor(n *html.Node) bool {
	for ; n != nil; n = n.Parent {
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style" || n.Data == "template" || n.Data == "noscript" || attr(n, "aria-hidden") == "true") {
			return true
		}
		for _, a := range n.Attr {
			if a.Key == "hidden" {
				return true
			}
		}
	}
	return false
}

// Content slots, nested product regions and links are separate offers/content,
// even if embedded inside the summary. None can supply the primary price.
func walkPrimary(n, root *html.Node, visit func(*html.Node)) {
	if hiddenAncestor(n) {
		return
	}
	if n != root && n.Type == html.ElementNode && (n.Data == "section" || n.Data == "aside" || n.Data == "a" || attr(n, "data-content-slot") != "" || attr(n, "data-product-summary-region") != "") {
		return
	}
	visit(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walkPrimary(c, root, visit)
	}
}

func visiblePrices(doc *html.Node, name, sku string) (*int64, *int64, error) {
	region := primaryRegion(doc, name, sku)
	if region == nil {
		return nil, nil, nil
	}
	var blocks []*html.Node
	walkPrimary(region, region, func(n *html.Node) {
		if n.Type != html.ElementNode || (n.Data != "p" && n.Data != "div") {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && c.Data == "span" && !hiddenAncestor(c) && token(attr(c, "class"), "text-[length:var(--font-size-22)]") {
				blocks = append(blocks, n)
				break
			}
		}
	})
	if len(blocks) == 0 {
		return nil, nil, nil
	}
	if len(blocks) != 1 {
		return nil, nil, fmt.Errorf("ambiguous primary selling price")
	}
	var selling, reference *int64
	referenceCount := 0
	referenceInvalid := false
	for c := blocks[0].FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode || c.Data != "span" || hiddenAncestor(c) {
			continue
		}
		value := strings.TrimSpace(visibleText(c))
		isSelling := token(attr(c, "class"), "text-[length:var(--font-size-22)]")
		isReference := token(attr(c, "class"), "line-through")
		if isSelling {
			if selling != nil || isReference || !displayedMoney.MatchString(value) {
				return nil, nil, fmt.Errorf("invalid or ambiguous primary selling price")
			}
			v, err := displayedPrice(value)
			if err != nil {
				return nil, nil, err
			}
			selling = &v
		} else if isReference {
			referenceCount++
			if !displayedMoney.MatchString(value) {
				referenceInvalid = true
				continue
			}
			v, err := displayedPrice(value)
			if err != nil {
				referenceInvalid = true
				continue
			}
			reference = &v
		} else if displayedMoney.MatchString(value) {
			// An unlabelled money span is not a second selling price. Its role is
			// ambiguous, so only the optional reference is discarded.
			referenceInvalid = true
		}
	}
	if referenceInvalid || referenceCount != 1 {
		reference = nil
	}
	return reference, selling, nil
}

func displayedPrice(s string) (int64, error) {
	return parsePrice(json.RawMessage(strings.ReplaceAll(strings.TrimSuffix(s, "đ"), ".", "")))
}
