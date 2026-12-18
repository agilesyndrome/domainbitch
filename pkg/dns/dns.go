// Package dns looks up NS, MX and A records for a domain over an
// injectable resolver seam so tests never touch the network.
package dns

import (
	"context"
	"fmt"
	"net"
	"time"
)

// Resolver is the DNS seam; *net.Resolver satisfies it directly.
type Resolver interface {
	LookupNS(ctx context.Context, name string) ([]*net.NS, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// NSRecord is one nameserver entry.
type NSRecord struct {
	Host string `json:"host"`
}

// MXRecord is one mail exchanger entry.
type MXRecord struct {
	Host     string `json:"host"`
	Priority uint16 `json:"priority"`
}

// ARecord is one address entry.
type ARecord struct {
	IP string `json:"ip"`
}

// Result is the JSON contract for DNS data of one domain.
type Result struct {
	Domain string     `json:"domain"`
	NS     []NSRecord `json:"ns"`
	MX     []MXRecord `json:"mx"`
	A      []ARecord  `json:"a"`
	Errors []string   `json:"errors,omitempty"`
}

// Signal summarizes what DNS implies about registration; internal only.
type Signal string

const (
	SignalRegistered Signal = "registered"
	SignalEmpty      Signal = "clean-empty"
	SignalUnknown    Signal = "unknown"
)

// Signal classifies the result: any record implies registered, a clean
// sweep with zero records implies (weakly) available, errors imply nothing.
func (r Result) Signal() Signal {
	if len(r.NS)+len(r.MX)+len(r.A) > 0 {
		return SignalRegistered
	}
	if len(r.Errors) > 0 {
		return SignalUnknown
	}
	return SignalEmpty
}

const lookupTimeout = 5 * time.Second

// Query runs the NS, MX and A lookups sequentially against r. Partial
// failures are tolerated: a failed lookup lands in Errors, never aborts.
func Query(ctx context.Context, r Resolver, domain string) Result {
	res := Result{Domain: domain, NS: []NSRecord{}, MX: []MXRecord{}, A: []ARecord{}}
	run := func(kind string, fn func(c context.Context) error) {
		c, cancel := context.WithTimeout(ctx, lookupTimeout)
		defer cancel()
		if err := fn(c); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", kind, err))
		}
	}
	run("ns", func(c context.Context) error {
		recs, err := r.LookupNS(c, domain)
		for _, n := range recs {
			res.NS = append(res.NS, NSRecord{Host: n.Host})
		}
		return err
	})
	run("mx", func(c context.Context) error {
		recs, err := r.LookupMX(c, domain)
		for _, m := range recs {
			res.MX = append(res.MX, MXRecord{Host: m.Host, Priority: m.Pref})
		}
		return err
	})
	run("a", func(c context.Context) error {
		addrs, err := r.LookupIPAddr(c, domain)
		for _, addr := range addrs {
			res.A = append(res.A, ARecord{IP: addr.IP.String()})
		}
		return err
	})
	return res
}
