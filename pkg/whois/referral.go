package whois

import (
	"context"
	"strings"
)

// Lookup resolves a domain via IANA bootstrap, following up to maxReferrals
// authoritative-server referrals and returning the deepest raw response.
func Lookup(ctx context.Context, d Dialer, domain string) (string, error) {
	resp, err := Query(ctx, d, ianaServer, domain)
	if err != nil {
		return "", err
	}
	seen := map[string]bool{ianaServer: true}
	for hop := 0; hop < maxReferrals; hop++ {
		ref := ReferralServer(resp)
		if ref == "" || seen[ref] {
			break
		}
		seen[ref] = true
		next, err := Query(ctx, d, ref, domain)
		if err != nil || strings.TrimSpace(next) == "" {
			break // keep the last usable response
		}
		resp = next
	}
	return resp, nil
}

// referralKeys are the response labels registries use to hand us onward.
var referralKeys = []string{"referralserver", "refer", "whois server"}

// ReferralServer extracts the next whois server from a raw response, if any.
func ReferralServer(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = normalizeKey(key)
		for _, want := range referralKeys {
			if key != want {
				continue
			}
			val = stripScheme(strings.TrimSpace(val))
			if val != "" {
				return val
			}
		}
	}
	return ""
}
