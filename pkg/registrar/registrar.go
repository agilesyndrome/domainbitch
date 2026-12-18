// Package registrar defines the pluggable registrar interface and the
// plugin registry. Third-party registrar APIs live behind Registrar so new
// registrars are new packages, not core changes.
package registrar

import "context"

// Price is the registrar-quoted price. Currency is verbatim from the API —
// never converted or normalized.
type Price struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

// Availability answers "can I buy this here?" for one domain.
type Availability struct {
	Domain      string `json:"domain"`
	Purchasable bool   `json:"purchasable"`
	Premium     bool   `json:"premium,omitempty"`
	Reserved    bool   `json:"reserved,omitempty"`
	Price       *Price `json:"price,omitempty"`
	Message     string `json:"message,omitempty"`
}

// PurchaseOptions controls a purchase attempt.
//
// DryRun contract: with DryRun=true a registrar must make zero mutating
// calls (no POST/PUT/DELETE/PATCH) — validation and pricing reads only.
// Tests enforce this via internal/testutil.AssertNoMutation.
type PurchaseOptions struct {
	DryRun bool `json:"dryRun"`
}

// PurchaseResult reports a purchase, or the plan a dry run would execute.
type PurchaseResult struct {
	Domain    string `json:"domain"`
	Registrar string `json:"registrar"`
	DryRun    bool   `json:"dryRun"`
	OrderID   string `json:"orderID,omitempty"`
	Price     *Price `json:"price,omitempty"`
	Message   string `json:"message,omitempty"`
}

// Registrar is the plugin seam for third-party registrar APIs.
type Registrar interface {
	// Name is the plugin identifier used by --registrar.
	Name() string
	// Check reports purchasability, price, premium and reserved state for
	// each input domain, in input order.
	Check(ctx context.Context, domains []string) ([]Availability, error)
	// Purchase buys a domain; with DryRun it only validates and prices.
	// SDK callers purchase directly; CLIs must gate real runs behind a
	// confirmation prompt or --yes.
	Purchase(ctx context.Context, domain string, opts PurchaseOptions) (PurchaseResult, error)
}
