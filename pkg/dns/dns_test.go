package dns

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"reflect"
	"testing"
)

type mockResolver struct {
	ns    []*net.NS
	mx    []*net.MX
	ips   []net.IP
	err   error
	calls []string
}

func (m *mockResolver) LookupNS(ctx context.Context, _ string) ([]*net.NS, error) {
	m.calls = append(m.calls, "ns")
	if err := ctx.Err(); err != nil || m.err != nil {
		return nil, firstErr(ctx.Err(), m.err)
	}
	return m.ns, nil
}

func (m *mockResolver) LookupMX(ctx context.Context, _ string) ([]*net.MX, error) {
	m.calls = append(m.calls, "mx")
	if err := ctx.Err(); err != nil || m.err != nil {
		return nil, firstErr(ctx.Err(), m.err)
	}
	return m.mx, nil
}

func (m *mockResolver) LookupIPAddr(ctx context.Context, _ string) ([]net.IPAddr, error) {
	m.calls = append(m.calls, "a")
	if err := ctx.Err(); err != nil || m.err != nil {
		return nil, firstErr(ctx.Err(), m.err)
	}
	var addrs []net.IPAddr
	for _, ip := range m.ips {
		addrs = append(addrs, net.IPAddr{IP: ip})
	}
	return addrs, nil
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

func fixtureResolver() *mockResolver {
	return &mockResolver{
		ns:  []*net.NS{{Host: "ns1.example.ca"}, {Host: "ns2.example.ca"}},
		mx:  []*net.MX{{Host: "mail.example.ca", Pref: 10}},
		ips: []net.IP{net.ParseIP("203.0.113.7")},
	}
}

func TestResultJSONKeys(t *testing.T) {
	res := Result{Domain: "example.ca", NS: []NSRecord{{Host: "ns1.example.ca"}}}
	data, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"domain", "ns", "mx", "a"} {
		if _, ok := got[key]; !ok {
			t.Errorf("missing JSON key %q in %s", key, data)
		}
	}
}

func TestQueryCollectsAllRecords(t *testing.T) {
	res := Query(context.Background(), fixtureResolver(), "example.ca")
	if len(res.NS) != 2 || len(res.MX) != 1 || len(res.A) != 1 {
		t.Fatalf("unexpected record counts: %+v", res)
	}
	if res.MX[0].Priority != 10 || res.A[0].IP != "203.0.113.7" {
		t.Errorf("record mapping wrong: %+v", res)
	}
	if len(res.Errors) != 0 {
		t.Errorf("unexpected errors: %v", res.Errors)
	}
	if reflect.DeepEqual(res.NS, []NSRecord{}) {
		t.Error("NS should be a non-nil populated slice")
	}
}

func TestQueryMissingMXIsNotAnError(t *testing.T) {
	r := fixtureResolver()
	r.mx = nil
	res := Query(context.Background(), r, "example.ca")
	if len(res.MX) != 0 {
		t.Errorf("expected empty MX, got %+v", res.MX)
	}
	if len(res.Errors) != 0 {
		t.Errorf("missing MX must not be an error: %v", res.Errors)
	}
	if res.Signal() != SignalRegistered {
		t.Errorf("records still imply registered, got %s", res.Signal())
	}
}

func TestQueryFailureNamesLookupKind(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res := Query(ctx, fixtureResolver(), "example.ca")
	if len(res.Errors) == 0 {
		t.Fatal("expected errors for a cancelled context")
	}
	if want := "ns: "; len(res.Errors[0]) < 4 || res.Errors[0][:4] != want {
		t.Errorf("first error should name the failed kind, got %q", res.Errors[0])
	}
	if res.Signal() != SignalUnknown {
		t.Errorf("errors imply unknown signal, got %s", res.Signal())
	}
}

func TestQueryLookupsAreSequential(t *testing.T) {
	r := fixtureResolver()
	Query(context.Background(), r, "example.ca")
	want := []string{"ns", "mx", "a"}
	if !reflect.DeepEqual(r.calls, want) {
		t.Errorf("lookup order %v, want %v", r.calls, want)
	}
}

func TestSignal(t *testing.T) {
	cases := []struct {
		res  Result
		want Signal
	}{
		{Result{NS: []NSRecord{{Host: "x"}}}, SignalRegistered},
		{Result{MX: []MXRecord{{Host: "x"}}}, SignalRegistered},
		{Result{A: []ARecord{{IP: "203.0.113.1"}}}, SignalRegistered},
		{Result{Errors: []string{"ns: boom"}}, SignalUnknown},
		{Result{}, SignalEmpty},
	}
	for _, tc := range cases {
		if got := tc.res.Signal(); got != tc.want {
			t.Errorf("Signal(%+v) = %s, want %s", tc.res, got, tc.want)
		}
	}
}

func TestQueryWrapsInjectedError(t *testing.T) {
	r := fixtureResolver()
	r.err = errors.New("no such host")
	res := Query(context.Background(), r, "example.ca")
	if len(res.Errors) != 3 {
		t.Fatalf("expected three kind-tagged errors, got %v", res.Errors)
	}
	if res.Signal() != SignalUnknown {
		t.Errorf("failed lookups imply unknown, got %s", res.Signal())
	}
}
