package registrar

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/agilesyndrome/domainbitch/internal/testutil"
)

type fakeRegistrar struct{ name string }

func (f *fakeRegistrar) Name() string { return f.name }
func (f *fakeRegistrar) Check(_ context.Context, domains []string) ([]Availability, error) {
	return []Availability{{Domain: domains[0], Purchasable: true}}, nil
}
func (f *fakeRegistrar) Purchase(_ context.Context, _ string, _ PurchaseOptions) (PurchaseResult, error) {
	return PurchaseResult{Domain: "d", Registrar: f.name}, nil
}

// Compile-time: the interface must be satisfiable from outside the package.
var _ Registrar = (*fakeRegistrar)(nil)

func TestRegistryRoundTrip(t *testing.T) {
	fake := &fakeRegistrar{name: "t-roundtrip"}
	if err := Register(fake); err != nil {
		t.Fatal(err)
	}
	got, err := Get("t-roundtrip")
	if err != nil || got != Registrar(fake) {
		t.Errorf("Get = %v, %v", got, err)
	}
}

func TestRegistryDuplicateRejected(t *testing.T) {
	if err := Register(&fakeRegistrar{name: "t-dup"}); err != nil {
		t.Fatal(err)
	}
	if err := Register(&fakeRegistrar{name: "t-dup"}); err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Errorf("duplicate must be rejected, got %v", err)
	}
}

func TestRegistryUnknownListsAvailable(t *testing.T) {
	_, err := Get("t-missing")
	if err == nil || !strings.Contains(err.Error(), "registered:") {
		t.Errorf("unknown lookup must list registrars, got %v", err)
	}
}

func TestDryRunContractIsDocumented(t *testing.T) {
	data, err := os.ReadFile("registrar.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "// DryRun contract:") {
		t.Error("the Registrar interface must carry the DryRun contract comment")
	}
}

func TestAssertNoMutationPassesGET(t *testing.T) {
	var underlying []string
	rt := testutil.AssertNoMutation(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		underlying = append(underlying, r.Method)
		return nil, errors.New("stop here")
	}))
	_, _ = rt.RoundTrip(newReq(t, http.MethodGet))
	if len(underlying) != 1 || underlying[0] != http.MethodGet {
		t.Errorf("GET must pass through, got %v", underlying)
	}
}

func TestMutationGuardRecordsPOST(t *testing.T) {
	g := &testutil.MutationGuard{}
	rt := g.Wrap(roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, nil }))
	_, _ = rt.RoundTrip(newReq(t, http.MethodGet))
	_, _ = rt.RoundTrip(newReq(t, http.MethodPost))
	_, _ = rt.RoundTrip(newReq(t, http.MethodDelete))
	if len(g.Violations) != 2 {
		t.Errorf("POST and DELETE must be recorded as violations: %v", g.Violations)
	}
	if !strings.HasPrefix(g.Violations[0], "POST") {
		t.Errorf("violation should name the method: %v", g.Violations)
	}
}

func newReq(t *testing.T, method string) *http.Request {
	t.Helper()
	r, err := http.NewRequest(method, "https://api.test/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
