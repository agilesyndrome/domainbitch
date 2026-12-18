package cmd

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agilesyndrome/domainbitch/internal/testutil"
	"github.com/agilesyndrome/domainbitch/pkg/dns"
	"github.com/agilesyndrome/domainbitch/pkg/registrar"
	"github.com/agilesyndrome/domainbitch/pkg/registrar/cloudflare"
	"github.com/agilesyndrome/domainbitch/pkg/whois"
)

// ---- DNS seam ----

type mockResolver struct {
	mu    sync.Mutex
	ns    []*net.NS
	mx    []*net.MX
	ips   []net.IP
	err   error
	calls []string
}

func (m *mockResolver) LookupNS(_ context.Context, _ string) ([]*net.NS, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, "ns")
	if m.err != nil {
		return nil, m.err
	}
	return m.ns, nil
}

func (m *mockResolver) LookupMX(_ context.Context, _ string) ([]*net.MX, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, "mx")
	if m.err != nil {
		return nil, m.err
	}
	return m.mx, nil
}

func (m *mockResolver) LookupIPAddr(_ context.Context, _ string) ([]net.IPAddr, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, "a")
	if m.err != nil {
		return nil, m.err
	}
	var addrs []net.IPAddr
	for _, ip := range m.ips {
		addrs = append(addrs, net.IPAddr{IP: ip})
	}
	return addrs, nil
}

func goldenResolver() *mockResolver {
	return &mockResolver{
		ns:  []*net.NS{{Host: "ns1.easleyowl.ca"}, {Host: "ns2.easleyowl.ca"}},
		mx:  []*net.MX{{Host: "mail.easleyowl.ca", Pref: 10}},
		ips: []net.IP{net.ParseIP("203.0.113.7")},
	}
}

// ---- whois seam ----

type fakeConn struct{ resp string }

func (c *fakeConn) Read(b []byte) (int, error) {
	if c.resp == "" {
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

type fakeDialer struct{ resp string }

func (d *fakeDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	return &fakeConn{resp: d.resp}, nil
}

// ---- registrar seam ----

type fakeRegistrar struct {
	mu    sync.Mutex
	calls []registrar.PurchaseOptions
}

func (f *fakeRegistrar) Name() string { return "fake" }

func (f *fakeRegistrar) Check(_ context.Context, domains []string) ([]registrar.Availability, error) {
	return []registrar.Availability{{
		Domain:      domains[0],
		Purchasable: true,
		Price:       &registrar.Price{Amount: 9.77, Currency: "USD"},
		Message:     "available",
	}}, nil
}

func (f *fakeRegistrar) Purchase(_ context.Context, domain string, opts registrar.PurchaseOptions) (registrar.PurchaseResult, error) {
	f.mu.Lock()
	f.calls = append(f.calls, opts)
	f.mu.Unlock()
	res := registrar.PurchaseResult{
		Domain:    domain,
		Registrar: f.Name(),
		DryRun:    opts.DryRun,
		Price:     &registrar.Price{Amount: 9.77, Currency: "USD"},
	}
	if opts.DryRun {
		res.Message = fmt.Sprintf("dry run: would register %s at 9.77 USD", domain)
		return res, nil
	}
	res.OrderID = "ORD-1"
	res.Message = "registered " + domain
	return res, nil
}

var (
	fakeOnce sync.Once
	fakeReg  *fakeRegistrar
)

// registerFake installs the fake registrar once per test binary and resets
// its call log per test.
func registerFake(t *testing.T) *fakeRegistrar {
	t.Helper()
	fakeOnce.Do(func() {
		fakeReg = &fakeRegistrar{}
		if err := registrar.Register(fakeReg); err != nil {
			t.Fatalf("register fake: %v", err)
		}
	})
	fakeReg.mu.Lock()
	fakeReg.calls = nil
	fakeReg.mu.Unlock()
	return fakeReg
}

// ---- HTTP seam (Cloudflare) ----

type respFunc func(*http.Request) (*http.Response, error)

func (f respFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{},
	}
}

const cfAvailable = `{"success":true,"errors":[],"result":{"domains":[{"name":"easleyowl.ca","registrable":true,"tier":"standard","pricing":{"currency":"USD","registration_cost":"9.77"}}]}}`

// installCloudflare sets the env credentials and a canned transport for the
// cloudflare plugin, restoring the original transport after the test.
func installCloudflare(t *testing.T, rt http.RoundTripper) {
	t.Helper()
	t.Setenv("CLOUDFLARE_API_TOKEN", "tok-SECRET-abc123")
	t.Setenv("CLOUDFLARE_ACCOUNT_ID", "acct-1")
	old := cloudflare.Transport
	cloudflare.Transport = rt
	t.Cleanup(func() { cloudflare.Transport = old })
}

// noMutationCloudflare installs a transport that fails the test on any
// non-GET — the dry-run safety harness.
func noMutationCloudflare(t *testing.T) {
	t.Helper()
	installCloudflare(t, testutil.AssertNoMutation(t, respFunc(func(*http.Request) (*http.Response, error) {
		return jsonResp(200, cfAvailable), nil
	})))
}

// ---- command seams ----

func withSeams(t *testing.T, r dns.Resolver, d whois.Dialer) {
	t.Helper()
	oldR, oldD := newDNSResolver, newWhoisDialer
	newDNSResolver = func() dns.Resolver { return r }
	newWhoisDialer = func() whois.Dialer { return d }
	t.Cleanup(func() { newDNSResolver, newWhoisDialer = oldR, oldD })
}
