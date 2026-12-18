package whois

import (
	"strings"
)

// Signal states what the whois record implies about availability.
type Signal string

const (
	SignalUnknown    Signal = "unknown"
	SignalAvailable  Signal = "available"
	SignalRegistered Signal = "registered"
)

// notFoundMarkers are conservative phrases registries use for free domains.
var notFoundMarkers = []string{
	"no match",
	"not found",
	"no entries found",
	"no data found",
	"nothing found",
	"status: free",
	"domain available",
}

// AvailabilitySignal classifies raw whois text. A parsed record wins over a
// not-found phrase; anything ambiguous is Unknown — never a guess.
func AvailabilitySignal(raw string) Signal {
	if strings.TrimSpace(raw) == "" {
		return SignalUnknown
	}
	parsed := Parse(raw)
	if parsed.Registrar != "" || parsed.Created != "" || len(parsed.NameServers) > 0 {
		return SignalRegistered
	}
	low := strings.ToLower(raw)
	for _, m := range notFoundMarkers {
		if strings.Contains(low, m) {
			return SignalAvailable
		}
	}
	return SignalUnknown
}
