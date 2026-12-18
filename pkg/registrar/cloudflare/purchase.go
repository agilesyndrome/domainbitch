package cloudflare

import (
	"context"
	"fmt"
	"net/http"

	"github.com/agilesyndrome/domainbitch/pkg/registrar"
)

// Purchase buys a domain. With DryRun it performs the safe read path only:
// availability + pricing, then returns the plan — no cart, no order, no
// mutating call of any kind (enforced by tests via AssertNoMutation).
func (c *Client) Purchase(ctx context.Context, domain string, opts registrar.PurchaseOptions) (registrar.PurchaseResult, error) {
	res := registrar.PurchaseResult{Domain: domain, Registrar: c.Name(), DryRun: opts.DryRun}
	avs, err := c.Check(ctx, []string{domain})
	if err != nil {
		return res, err
	}
	av := avs[0]
	if !av.Purchasable {
		return res, notPurchasableErr(domain, av)
	}
	res.Price = av.Price
	if opts.DryRun {
		res.Message = fmt.Sprintf("dry run: would register %s%s", domain, priceSuffix(av.Price))
		return res, nil
	}
	var order struct {
		State     string `json:"state"`
		Completed bool   `json:"completed"`
	}
	// shortcut: express-mode registration (account default contact, default
	// years/privacy); 202 async workflows are not polled, upgrade when
	// purchasing live against a funded account.
	body := map[string]string{"domain_name": domain}
	path := fmt.Sprintf("/accounts/%s/registrar/registrations", c.account)
	if err := c.do(ctx, http.MethodPost, path, body, &order); err != nil {
		return res, err
	}
	res.OrderID = order.State
	if res.OrderID == "" {
		res.OrderID = "registered"
	}
	res.Message = fmt.Sprintf("registered %s%s", domain, priceSuffix(av.Price))
	return res, nil
}

// envClient adapts NewFromEnv into the registrar registry: credentials are
// read per call so a missing token degrades gracefully, not fatally.
type envClient struct{}

func (envClient) Name() string { return "cloudflare" }

func (envClient) Check(ctx context.Context, domains []string) ([]registrar.Availability, error) {
	c, err := NewFromEnv()
	if err != nil {
		return nil, err
	}
	return c.Check(ctx, domains)
}

func (envClient) Purchase(ctx context.Context, domain string, opts registrar.PurchaseOptions) (registrar.PurchaseResult, error) {
	c, err := NewFromEnv()
	if err != nil {
		return registrar.PurchaseResult{}, err
	}
	return c.Purchase(ctx, domain, opts)
}

func init() {
	// Fresh registry entry; a failure here is programmer error.
	_ = registrar.Register(envClient{})
}
