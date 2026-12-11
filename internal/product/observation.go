// Package product holds observed retailer listings, not cross-retailer matches.
package product

import "time"

type Stock string

const (
	InStock    Stock = "in_stock"
	OutOfStock Stock = "out_of_stock"
	Unknown    Stock = "unknown"
)

// Price retains its extraction source. A nil price is unknown, never zero.
type Price struct {
	VND    int64  `json:"vnd"`
	Source string `json:"source"`
}

type Observation struct {
	Retailer                 string    `json:"retailer"`
	URL                      string    `json:"url"`
	SKU                      string    `json:"sku"`
	Name                     string    `json:"name"`
	Brand                    string    `json:"brand,omitempty"`
	ProductID                string    `json:"product_id,omitempty"`
	VariantID                string    `json:"variant_id,omitempty"`
	Currency                 string    `json:"currency"`
	SellingPrice             *Price    `json:"selling_price"`
	ReferencePrice           *Price    `json:"displayed_reference_price"`
	StructuredReferencePrice *Price    `json:"structured_reference_price"`
	Stock                    Stock     `json:"stock"`
	StockSource              string    `json:"stock_source"`
	ObservedAt               time.Time `json:"observed_at"`
	Warnings                 []string  `json:"warnings,omitempty"`
}
