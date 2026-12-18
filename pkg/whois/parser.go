package whois

import (
	"strings"
)

// Result is the parsed whois record; unrecognized keys land in Attributes.
type Result struct {
	Registrar      string            `json:"registrar,omitempty"`
	Created        string            `json:"created,omitempty"`
	Updated        string            `json:"updated,omitempty"`
	Expires        string            `json:"expires,omitempty"`
	Statuses       []string          `json:"statuses,omitempty"`
	NameServers    []string          `json:"nameServers,omitempty"`
	ReferralServer string            `json:"referralServer,omitempty"`
	Attributes     map[string]string `json:"attributes,omitempty"`
	Raw            string            `json:"raw,omitempty"`
}

// canonical maps the whois label zoo onto Result fields.
var canonical = map[string]string{
	"registrar":            "registrar",
	"sponsoring registrar": "registrar",
	"registrar name":       "registrar",
	"creation date":        "created",
	"created":              "created",
	"created on":           "created",
	"registered on":        "created",
	"domain create date":   "created",
	"registration date":    "created",
	"updated date":         "updated",
	"last updated":         "updated",
	"changed":              "updated",
	"expiry date":          "expires",
	"registry expiry date": "expires",
	"expiration date":      "expires",
	"expires on":           "expires",
	"expires":              "expires",
	"domain status":        "status",
	"status":               "status",
	"name server":          "nameserver",
	"name servers":         "nameserver",
	"nameserver":           "nameserver",
	"nameservers":          "nameserver",
	"nserver":              "nameserver",
	"referralserver":       "referral",
	"refer":                "referral",
	"whois server":         "referral",
}

// Parse turns raw whois text into a Result, tolerating per-registry mess:
// casing, whitespace and repeated lines. The first value of a singleton
// field wins; list fields accumulate.
func Parse(raw string) Result {
	res := Result{
		Raw:         raw,
		Statuses:    []string{},
		NameServers: []string{},
		Attributes:  map[string]string{},
	}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.ContainsAny(line[:1], "%>#") {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		kind, known := canonical[normalizeKey(key)]
		val = strings.TrimSpace(val)
		if !known || val == "" {
			if val != "" {
				res.Attributes[normalizeKey(key)] = val
			}
			continue
		}
		switch kind {
		case "registrar":
			res.Registrar = first(res.Registrar, val)
		case "created":
			res.Created = first(res.Created, val)
		case "updated":
			res.Updated = first(res.Updated, val)
		case "expires":
			res.Expires = first(res.Expires, val)
		case "status":
			res.Statuses = append(res.Statuses, val)
		case "nameserver":
			res.NameServers = append(res.NameServers, splitList(val)...)
		case "referral":
			res.ReferralServer = stripScheme(val)
		}
	}
	return res
}

func first(cur, val string) string {
	if cur == "" {
		return val
	}
	return cur
}

// splitList splits "a b,c" style registry list lines.
func splitList(val string) []string {
	var out []string
	for _, item := range strings.FieldsFunc(val, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' }) {
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

func normalizeKey(key string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(key))), " ")
}

func stripScheme(val string) string {
	val = strings.TrimPrefix(val, "whois://")
	return strings.TrimPrefix(val, "rwhois://")
}
