package cloudflare

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/agilesyndrome/domainbitch/pkg/registrar"
)

// checkResponse is the POST /registrar/domain-check result payload.
type checkResponse struct {
	Domains []domainCheck `json:"domains"`
}

// domainCheck is one domain's authoritative registry result.
type domainCheck struct {
	Name        string `json:"name"`
	Registrable bool   `json:"registrable"`
	Tier        string `json:"tier"`
	Reason      string `json:"reason"`
	Pricing     *struct {
		Currency         string `json:"currency"`
		RegistrationCost string `json:"registration_cost"`
	} `json:"pricing"`
}

// maxCheckDomains is the API's per-request cap.
const maxCheckDomains = 20

// Check reports purchasability per domain, in input order. The API may omit
// malformed names from the response; those come back as not purchasable.
func (c *Client) Check(ctx context.Context, domains []string) ([]registrar.Availability, error) {
	out := make([]registrar.Availability, 0, len(domains))
	for start := 0; start < len(domains); start += maxCheckDomains {
		end := min(start+maxCheckDomains, len(domains))
		var resp checkResponse
		path := fmt.Sprintf("/accounts/%s/registrar/domain-check", c.account)
		if err := c.do(ctx, http.MethodPost, path, map[string][]string{"domains": domains[start:end]}, &resp); err != nil {
			return nil, err
		}
		byName := make(map[string]domainCheck, len(resp.Domains))
		for _, d := range resp.Domains {
			byName[d.Name] = d
		}
		for _, name := range domains[start:end] {
			out = append(out, toAvailability(name, byName[name]))
		}
	}
	return out, nil
}

func toAvailability(domain string, r domainCheck) registrar.Availability {
	av := registrar.Availability{
		Domain:  domain,
		Premium: r.Tier == "premium" || r.Reason == "domain_premium",
		Message: r.Reason,
	}
	// Premium registration is not supported by the API, so premium is never
	// purchasable here even when the registry reports it registrable.
	av.Purchasable = r.Registrable && !av.Premium
	if r.Name == "" {
		av.Message = "no result from registrar"
	}
	if av.Purchasable && r.Pricing != nil {
		if amount, err := strconv.ParseFloat(r.Pricing.RegistrationCost, 64); err == nil && amount > 0 {
			av.Price = &registrar.Price{Amount: amount, Currency: r.Pricing.Currency}
		}
	}
	if av.Message == "" {
		av.Message = availabilityLabel(av)
	}
	return av
}

func availabilityLabel(av registrar.Availability) string {
	switch {
	case av.Premium:
		return "premium registration not supported via API"
	case av.Purchasable:
		return "available"
	default:
		return "not available for registration here"
	}
}

func priceSuffix(p *registrar.Price) string {
	if p == nil {
		return ""
	}
	return fmt.Sprintf(" at %.2f %s", p.Amount, p.Currency)
}

func notPurchasableErr(domain string, av registrar.Availability) error {
	return fmt.Errorf("%w: %s (%s)", ErrNotPurchasable, domain, av.Message)
}
