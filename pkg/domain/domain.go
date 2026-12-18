// Package domain breaks domains into public-suffix-aware parts and infers
// registration verdicts from DNS, whois and registrar evidence.
package domain

import (
	"fmt"
	"net"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Parts is a domain split by the public suffix list.
type Parts struct {
	Input     string `json:"input"`
	Host      string `json:"host"`
	SLD       string `json:"sld"`
	TLD       string `json:"tld"`
	ETLDPlus1 string `json:"etldPlus1"`
}

// DomainParts normalizes input (scheme, path, case, trailing dot), validates
// it as a hostname, and splits it with the public suffix list.
func DomainParts(input string) (Parts, error) {
	host := normalizeHost(input)
	if host == "" {
		return Parts{}, fmt.Errorf("not a valid hostname")
	}
	if net.ParseIP(host) != nil {
		return Parts{}, fmt.Errorf("IP addresses are not domains: %s", host)
	}
	// PublicSuffix returns (suffix, icann); ETLDPlusOne below does the real
	// validation, so the icann flag is not needed here.
	suffix, _ := publicsuffix.PublicSuffix(host)
	etld1, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return Parts{}, fmt.Errorf("etld+1: %w", err)
	}
	return Parts{
		Input:     input,
		Host:      host,
		SLD:       strings.TrimSuffix(etld1, "."+suffix),
		TLD:       suffix,
		ETLDPlus1: etld1,
	}, nil
}

// normalizeHost returns a clean lowercase hostname or "" when the input
// cannot be one (empty label, bad rune, bare IP handled by caller).
func normalizeHost(input string) string {
	host := strings.ToLower(strings.TrimSpace(input))
	for _, p := range []string{"https://", "http://"} {
		host = strings.TrimPrefix(host, p)
	}
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	host = strings.TrimSuffix(host, ".")
	for _, label := range strings.Split(host, ".") {
		if label == "" || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return ""
		}
		for _, r := range label {
			if !isLabelRune(r) {
				return ""
			}
		}
	}
	return host
}

func isLabelRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
		return true
	default:
		return false
	}
}
