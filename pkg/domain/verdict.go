package domain

import (
	"fmt"

	"github.com/agilesyndrome/domainbitch/pkg/dns"
	"github.com/agilesyndrome/domainbitch/pkg/registrar"
	"github.com/agilesyndrome/domainbitch/pkg/whois"
)

// Verdict is the registration verdict for a domain. Inconclusive data is
// always VerdictUnknown — never a guess dressed up as an answer.
type Verdict string

const (
	VerdictUnknown    Verdict = "unknown"
	VerdictAvailable  Verdict = "available"
	VerdictRegistered Verdict = "registered"
	VerdictReserved   Verdict = "reserved"
	VerdictPremium    Verdict = "premium"
)

// Infer combines DNS, whois and registrar evidence into a verdict plus the
// reasons that justify it. Registrar reserved/premium reports win outright;
// conflicting evidence is Unknown.
func Infer(d dns.Result, w whois.Signal, r *registrar.Availability) (Verdict, []string) {
	var avail, reg []string
	if d.Signal() == dns.SignalRegistered {
		reg = append(reg, "DNS records exist")
	}
	if d.Signal() == dns.SignalEmpty {
		avail = append(avail, "no DNS records (clean lookup)")
	}
	switch w {
	case whois.SignalRegistered:
		reg = append(reg, "whois record found")
	case whois.SignalAvailable:
		avail = append(avail, "whois reports domain not found")
	}
	if r != nil {
		if r.Reserved {
			return VerdictReserved, append([]string{"registrar reports domain reserved (advanced purchase only)"}, merge(avail, reg)...)
		}
		if r.Premium && r.Purchasable {
			return VerdictPremium, append([]string{fmt.Sprintf("registrar offers it as a premium domain: %s", priceString(r.Price))}, merge(avail, reg)...)
		}
		if r.Purchasable {
			avail = append(avail, fmt.Sprintf("registrar offers it for %s", priceString(r.Price)))
		} else {
			reg = append(reg, "registrar reports not purchasable: "+r.Message)
		}
	}
	switch {
	case len(avail) > 0 && len(reg) > 0:
		return VerdictUnknown, append(merge(avail, reg), "conflicting evidence — verdict unknown")
	case len(reg) > 0:
		return VerdictRegistered, reg
	case len(avail) >= 2:
		return VerdictAvailable, avail
	default:
		return VerdictUnknown, append(avail, "not enough evidence for a verdict")
	}
}

func merge(a, b []string) []string {
	out := append([]string{}, a...)
	return append(out, b...)
}

func priceString(p *registrar.Price) string {
	if p == nil {
		return "price unavailable"
	}
	return fmt.Sprintf("%.2f %s", p.Amount, p.Currency)
}
