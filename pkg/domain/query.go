package domain

import (
	"context"

	"github.com/agilesyndrome/domainbitch/pkg/dns"
	"github.com/agilesyndrome/domainbitch/pkg/registrar"
	"github.com/agilesyndrome/domainbitch/pkg/whois"
)

// QueryResult is the full SDK research answer for one domain — and the JSON
// contract of `domainbitch query`.
type QueryResult struct {
	Domain         string                  `json:"domain"`
	Parts          Parts                   `json:"parts"`
	DNS            dns.Result              `json:"dns"`
	Whois          whois.Result            `json:"whois"`
	Verdict        Verdict                 `json:"verdict"`
	Reasons        []string                `json:"reasons"`
	Registrar      string                  `json:"registrar,omitempty"`
	Purchasability *registrar.Availability `json:"purchasability,omitempty"`
	RegistrarNote  string                  `json:"registrarNote,omitempty"`
	Errors         []string                `json:"errors,omitempty"`
}

// Query researches a domain via DNS, whois and, when reg is non-nil, a
// registrar Check. Partial failures degrade to VerdictUnknown and are
// retained in Errors; they never abort the whole report.
func Query(ctx context.Context, r dns.Resolver, d whois.Dialer, reg registrar.Registrar, input string, verbose bool) QueryResult {
	res := QueryResult{Domain: input, Reasons: []string{}, Errors: []string{}}
	parts, err := DomainParts(input)
	if err != nil {
		res.Errors = append(res.Errors, err.Error())
		res.Verdict = VerdictUnknown
		return res
	}
	res.Parts = parts
	res.DNS = dns.Query(ctx, r, parts.Host)

	raw, err := whois.Lookup(ctx, d, parts.Host)
	if err != nil {
		res.Errors = append(res.Errors, err.Error())
	}
	parsed := whois.Parse(raw)
	if !verbose {
		parsed.Raw = "" // raw text is a --verbose concern only
	}
	res.Whois = parsed

	var avail *registrar.Availability
	if reg == nil {
		res.RegistrarNote = "no registrar in use — purchase checks unavailable"
	} else if res.DNS.Signal() == dns.SignalRegistered || whois.AvailabilitySignal(raw) == whois.SignalRegistered {
		// shortcut: registrar checks cost real API quota and a registered domain can't be bought, upgrade when transfer eligibility of registered domains matters.
		res.RegistrarNote = "domain already registered — registrar check skipped"
	} else {
		res.Registrar = reg.Name()
		list, err := reg.Check(ctx, []string{parts.Host})
		if err != nil {
			res.RegistrarNote = "registrar check failed: " + err.Error()
			res.Errors = append(res.Errors, err.Error())
		} else if len(list) > 0 {
			avail = &list[0]
			res.Purchasability = avail
		}
	}
	res.Verdict, res.Reasons = Infer(res.DNS, whois.AvailabilitySignal(raw), avail)
	return res
}
