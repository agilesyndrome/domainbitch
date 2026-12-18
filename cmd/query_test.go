package cmd

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"reflect"
	"strings"
	"testing"
)

const registeredWhois = `Domain name: easleyowl.ca
Domain status: autoRenewPeriod
Name server: ns1.easleyowl.ca ns2.easleyowl.ca
Registrar: Example Registrars Inc.
Registrant Name: Easley Owl
Creation date: 2020/04/01
Registry expiry date: 2027/04/01
`

const availableWhois = `No match for "easleyowl.ca".
`

func TestQueryGoldenJSON(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "")
	t.Setenv("CLOUDFLARE_ACCOUNT_ID", "")
	withSeams(t, goldenResolver(), &fakeDialer{resp: registeredWhois})
	out, _, err := runRoot(t, "query", "easleyowl.ca", "--registrar", "cloudflare", "--json")
	if err != nil {
		t.Fatalf("query must not fail: %v", err)
	}
	var got, want map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	data, err := os.ReadFile("testdata/query_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("query JSON drifted from golden.\n got: %v\nwant: %v", got, want)
	}
}

func TestQueryVerboseIncludesRawWhois(t *testing.T) {
	withSeams(t, goldenResolver(), &fakeDialer{resp: registeredWhois})
	out, _, err := runRoot(t, "query", "easleyowl.ca", "--verbose")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Example Registrars Inc.") {
		t.Errorf("verbose output must include raw whois text, got %q", out)
	}
	out, _, err = runRoot(t, "query", "easleyowl.ca")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "Registrant Name") {
		t.Errorf("default output must not include raw whois text, got %q", out)
	}
	if !strings.Contains(out, "easleyowl.ca") {
		t.Errorf("pretty output must name the domain, got %q", out)
	}
}

func TestQueryLookupFailureIsNotFatal(t *testing.T) {
	withSeams(t, &mockResolver{err: errors.New("no such host")}, &fakeDialer{resp: ""})
	out, _, err := runRoot(t, "query", "ghost.test")
	if err != nil {
		t.Fatalf("a failed lookup is a report, not a command failure: %v", err)
	}
	if !strings.Contains(out, "no records") {
		t.Errorf("DNS section should say no records: %s", out)
	}
	out, _, err = runRoot(t, "query", "ghost.test", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got["verdict"] != "unknown" {
		t.Errorf("unresolvable domain must be unknown, got %v", got["verdict"])
	}
}

func TestQueryInvalidDomainExitsNonZero(t *testing.T) {
	withSeams(t, goldenResolver(), &fakeDialer{resp: ""})
	_, _, err := runRoot(t, "query", "bad!.com")
	if err == nil || !strings.Contains(err.Error(), "invalid domain") {
		t.Errorf("invalid input must fail loudly, got %v", err)
	}
}

func TestQueryRegistrarNoteWhenUnconfigured(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "")
	t.Setenv("CLOUDFLARE_ACCOUNT_ID", "")
	withSeams(t, &mockResolver{}, &fakeDialer{resp: availableWhois})
	out, _, err := runRoot(t, "query", "easleyowl.ca", "--registrar", "cloudflare")
	if err != nil {
		t.Fatalf("unconfigured registrar must degrade gracefully: %v", err)
	}
	if !strings.Contains(out, "not configured") {
		t.Errorf("expected a not-configured note, got %q", out)
	}
	if strings.Contains(out, "purchasable") {
		t.Errorf("must not render purchase data without config, got %q", out)
	}
}

func TestQueryResolverSeamsAreUsed(t *testing.T) {
	r := goldenResolver()
	withSeams(t, r, &fakeDialer{resp: registeredWhois})
	if _, _, err := runRoot(t, "query", "easleyowl.ca"); err != nil {
		t.Fatal(err)
	}
	want := []string{"ns", "mx", "a"}
	if !reflect.DeepEqual(r.calls, want) {
		t.Errorf("dns calls %v, want %v", r.calls, want)
	}
}

func TestQueryPurchasableRenders(t *testing.T) {
	registerFake(t)
	withSeams(t, &mockResolver{}, &fakeDialer{resp: availableWhois})
	out, _, err := runRoot(t, "query", "easleyowl.ca", "--registrar", "fake")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "purchasable") || !strings.Contains(out, "9.77 USD") {
		t.Errorf("price must render verbatim: %q", out)
	}
	if net.ParseIP("203.0.113.7") == nil {
		t.Error("fixture drift: golden IP is no longer a valid doc address")
	}
}
