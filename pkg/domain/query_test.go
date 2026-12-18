package domain

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/agilesyndrome/domainbitch/pkg/registrar"
)

type mockResolver struct {
	ns []*net.NS
}

func (m *mockResolver) LookupNS(context.Context, string) ([]*net.NS, error) {
	if m.ns == nil {
		return nil, nil
	}
	return m.ns, nil
}

func (m *mockResolver) LookupMX(context.Context, string) ([]*net.MX, error) { return nil, nil }
func (m *mockResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return nil, nil
}

type fakeConn struct{ resp string }

func (c *fakeConn) Read(b []byte) (int, error) {
	if len(c.resp) == 0 {
		return 0, io.EOF
	}
	n := copy(b, c.resp)
	c.resp = ""
	return n, nil
}
func (c *fakeConn) Write(b []byte) (int, error)      { return len(b), nil }
func (c *fakeConn) Close() error                     { return nil }
func (c *fakeConn) LocalAddr() net.Addr              { return nil }
func (c *fakeConn) RemoteAddr() net.Addr             { return nil }
func (c *fakeConn) SetDeadline(time.Time) error      { return nil }
func (c *fakeConn) SetReadDeadline(time.Time) error  { return nil }
func (c *fakeConn) SetWriteDeadline(time.Time) error { return nil }

type fakeDialer struct {
	resp   string
	dialed int
	err    error
}

func (d *fakeDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	d.dialed++
	if d.err != nil {
		return nil, d.err
	}
	return &fakeConn{resp: d.resp}, nil
}

type fakeRegistrar struct {
	availability registrar.Availability
}

func (f *fakeRegistrar) Name() string { return "fake" }
func (f *fakeRegistrar) Check(_ context.Context, domains []string) ([]registrar.Availability, error) {
	av := f.availability
	av.Domain = domains[0]
	return []registrar.Availability{av}, nil
}
func (f *fakeRegistrar) Purchase(context.Context, string, registrar.PurchaseOptions) (registrar.PurchaseResult, error) {
	return registrar.PurchaseResult{}, nil
}

const gtldFixture = `Domain Name: EXAMPLE.COM
Registrar: Example Registrar, LLC
Creation Date: 2020-01-01T04:00:00Z
Name Server: NS1.EXAMPLE.COM
`

func TestQueryAggregate(t *testing.T) {
	res := Query(context.Background(),
		&mockResolver{ns: []*net.NS{{Host: "ns1.example.ca"}}},
		&fakeDialer{resp: gtldFixture},
		&fakeRegistrar{availability: registrar.Availability{Reserved: true}},
		"easleyowl.ca", false)

	if res.Parts.Host != "easleyowl.ca" || res.Parts.TLD != "ca" {
		t.Errorf("parts wrong: %+v", res.Parts)
	}
	if len(res.DNS.NS) != 1 {
		t.Errorf("dns not populated: %+v", res.DNS)
	}
	if res.Whois.Registrar != "Example Registrar, LLC" {
		t.Errorf("whois not parsed: %+v", res.Whois)
	}
	if res.Registrar != "" || res.Purchasability != nil || res.Verdict != VerdictRegistered {
		t.Errorf("registered evidence must skip the registrar check, got %s %+v", res.Verdict, res.Purchasability)
	}
	if res.RegistrarNote == "" || !strings.Contains(res.RegistrarNote, "skipped") {
		t.Errorf("skip must be explained in the note, got %q", res.RegistrarNote)
	}
	if res.Whois.Raw != "" {
		t.Error("raw whois must only be included in verbose mode")
	}
}

func TestQueryRegistrarRunsWhenDomainLooksAvailable(t *testing.T) {
	res := Query(context.Background(),
		&mockResolver{},
		&fakeDialer{resp: "No match for \"easleyowl.ca\"."},
		&fakeRegistrar{availability: registrar.Availability{Reserved: true}},
		"easleyowl.ca", false)

	if res.Purchasability == nil || !res.Purchasability.Reserved {
		t.Errorf("registrar must run for available-looking domains: %+v", res.Purchasability)
	}
	if res.Verdict != VerdictReserved {
		t.Errorf("reserved report must win, got %s (%v)", res.Verdict, res.Reasons)
	}
}

func TestQueryVerboseKeepsRaw(t *testing.T) {
	res := Query(context.Background(), &mockResolver{}, &fakeDialer{resp: gtldFixture}, nil, "easleyowl.ca", true)
	if !strings.Contains(res.Whois.Raw, "Example Registrar, LLC") {
		t.Errorf("verbose must keep raw whois: %q", res.Whois.Raw)
	}
}

func TestQueryWhoisErrorDegrades(t *testing.T) {
	res := Query(context.Background(),
		&mockResolver{ns: []*net.NS{{Host: "ns1.example.ca"}}},
		&fakeDialer{err: net.UnknownNetworkError("refused")},
		nil, "easleyowl.ca", false)
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0], "whois: dial") {
		t.Errorf("whois error must be retained: %v", res.Errors)
	}
	if res.Verdict != VerdictRegistered {
		t.Errorf("dns evidence alone still gives registered, got %s", res.Verdict)
	}
}

func TestQueryNoRegistrarNote(t *testing.T) {
	res := Query(context.Background(), &mockResolver{}, &fakeDialer{}, nil, "easleyowl.ca", false)
	if res.RegistrarNote == "" || strings.Contains(res.RegistrarNote, "failed") {
		t.Errorf("expected graceful note, got %q", res.RegistrarNote)
	}
	if res.Purchasability != nil || res.Registrar != "" {
		t.Errorf("no registrar should mean no purchase data: %s %+v", res.Registrar, res.Purchasability)
	}
}

func TestQueryInvalidInput(t *testing.T) {
	res := Query(context.Background(), &mockResolver{}, &fakeDialer{}, nil, "bad!.com", false)
	if res.Verdict != VerdictUnknown || len(res.Errors) == 0 {
		t.Errorf("invalid input must degrade loudly: %+v", res)
	}
	if res.Parts.Host != "" {
		t.Errorf("no lookups should run for invalid input: %+v", res.Parts)
	}
}
