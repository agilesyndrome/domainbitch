package whois

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// fakeConn replays canned bytes and records what was written.
type fakeConn struct {
	resp  string
	wrote strings.Builder
	read  int
}

func (c *fakeConn) Read(b []byte) (int, error) {
	if c.read >= len(c.resp) {
		return 0, io.EOF
	}
	n := copy(b, c.resp[c.read:])
	c.read += n
	return n, nil
}

func (c *fakeConn) Write(b []byte) (int, error) { return c.wrote.Write(b) }
func (c *fakeConn) Close() error                { return nil }
func (c *fakeConn) LocalAddr() net.Addr         { return fakeAddr{} }
func (c *fakeConn) RemoteAddr() net.Addr        { return fakeAddr{} }
func (c *fakeConn) SetDeadline(time.Time) error { return nil }
func (c *fakeConn) SetReadDeadline(time.Time) error {
	return nil
}
func (c *fakeConn) SetWriteDeadline(time.Time) error { return nil }

type fakeAddr struct{}

func (fakeAddr) Network() string { return "tcp" }
func (fakeAddr) String() string  { return "fake" }

// fakeDialer serves canned responses by address.
type fakeDialer struct {
	byAddr   map[string]string
	fallback string
	calls    []string
	err      error
}

func (d *fakeDialer) DialContext(_ context.Context, _, address string) (net.Conn, error) {
	if d.err != nil {
		return nil, d.err
	}
	d.calls = append(d.calls, address)
	resp, ok := d.byAddr[address]
	if !ok {
		resp = d.fallback
	}
	return &fakeConn{resp: resp}, nil
}

func TestQuerySendsQueryAndReturnsResponse(t *testing.T) {
	d := &fakeDialer{fallback: "Domain not found."}
	resp, err := Query(context.Background(), d, "whois.cira.ca", "easleyowl.ca")
	if err != nil {
		t.Fatal(err)
	}
	if resp != "Domain not found." {
		t.Errorf("response %q", resp)
	}
	if d.calls[0] != "whois.cira.ca:43" {
		t.Errorf("default port 43 expected, dialed %v", d.calls)
	}
}

func TestQueryHonorsCustomPort(t *testing.T) {
	d := &fakeDialer{fallback: "ok"}
	if _, err := Query(context.Background(), d, "whois.example.com:1043", "x"); err != nil {
		t.Fatal(err)
	}
	if d.calls[0] != "whois.example.com:1043" {
		t.Errorf("custom port lost: %v", d.calls)
	}
}

func TestQueryDialErrorIsTyped(t *testing.T) {
	d := &fakeDialer{err: net.UnknownNetworkError("nope")}
	_, err := Query(context.Background(), d, "whois.cira.ca", "x")
	if err == nil || !strings.Contains(err.Error(), "whois: dial") {
		t.Errorf("expected typed dial error, got %v", err)
	}
}

func TestLookupFollowsReferral(t *testing.T) {
	d := &fakeDialer{byAddr: map[string]string{
		"whois.iana.org:43": "refer: whois.cira.ca\nremarks: bootstrap",
		"whois.cira.ca:43":  "Domain name: easleyowl.ca\nRegistrar: Example Registrars Inc.",
	}}
	resp, err := Lookup(context.Background(), d, "easleyowl.ca")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp, "Example Registrars Inc.") {
		t.Errorf("expected the authoritative response, got %q", resp)
	}
	if len(d.calls) != 2 || d.calls[1] != "whois.cira.ca:43" {
		t.Errorf("referral path wrong: %v", d.calls)
	}
}

func TestLookupStopsAtHopLimit(t *testing.T) {
	d := &fakeDialer{byAddr: map[string]string{
		"whois.iana.org:43": "refer: whois.b.test",
		"whois.b.test:43":   "refer: whois.c.test",
		"whois.c.test:43":   "refer: whois.d.test\nfinal: yes",
		"whois.d.test:43":   "should never be queried",
	}}
	resp, err := Lookup(context.Background(), d, "x.test")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.calls) != 3 {
		t.Errorf("hop limit exceeded: %v", d.calls)
	}
	if !strings.Contains(resp, "final: yes") {
		t.Errorf("expected the deepest response, got %q", resp)
	}
}

func TestLookupGuardsReferralLoop(t *testing.T) {
	d := &fakeDialer{fallback: "refer: whois.iana.org"}
	if _, err := Lookup(context.Background(), d, "x.test"); err != nil {
		t.Fatal(err)
	}
	if len(d.calls) != 1 {
		t.Errorf("self-referral loop not guarded: %v", d.calls)
	}
}

func TestReferralServerParses(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"ReferralServer: whois://whois.cira.ca\n", "whois.cira.ca"},
		{"refer: WHOIS.CIRA.CA\n", "WHOIS.CIRA.CA"},
		{"Whois Server: rwhois://rw.example.net:4321\n", "rw.example.net:4321"},
		{"Domain Name: X\n", ""},
		{"ReferralServer:\n", ""},
	}
	for _, tc := range cases {
		if got := ReferralServer(tc.raw); got != tc.want {
			t.Errorf("ReferralServer(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
