// Package testutil holds shared unit-test helpers. Test-only by convention:
// production code must never import it.
package testutil

import (
	"net/http"
	"strings"
	"testing"
)

// AssertNoMutation wraps rt and fails t if any mutating HTTP method passes
// through. Every purchase-path dry-run test must route its transport
// through this helper — that is how the dry-run contract is proven, not
// trusted.
func AssertNoMutation(t testing.TB, rt http.RoundTripper) http.RoundTripper {
	g := &MutationGuard{TB: t}
	return g.Wrap(rt)
}

// MutationGuard records mutating requests; use it directly when you need to
// inspect violations instead of failing a test immediately.
type MutationGuard struct {
	TB         testing.TB
	Violations []string
}

// Wrap returns an rt that records and reports any mutating method.
func (g *MutationGuard) Wrap(rt http.RoundTripper) http.RoundTripper {
	return guardRT{g: g, rt: rt}
}

type guardRT struct {
	g  *MutationGuard
	rt http.RoundTripper
}

func (a guardRT) RoundTrip(req *http.Request) (*http.Response, error) {
	switch req.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
	case http.MethodPost:
		// POST /registrar/domain-check is a read-only availability check per
		// the Cloudflare API; every other POST mutates.
		if !strings.HasSuffix(req.URL.Path, "/registrar/domain-check") {
			g := a.g
			g.Violations = append(g.Violations, req.Method+" "+req.URL.String())
			if g.TB != nil {
				g.TB.Errorf("dry-run contract violated: mutating request %s %s", req.Method, req.URL)
			}
		}
	default:
		g := a.g
		g.Violations = append(g.Violations, req.Method+" "+req.URL.String())
		if g.TB != nil {
			g.TB.Errorf("dry-run contract violated: mutating request %s %s", req.Method, req.URL)
		}
	}
	return a.rt.RoundTrip(req)
}
