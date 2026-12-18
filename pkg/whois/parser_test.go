package whois

import (
	"os"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestParseGtldFixture(t *testing.T) {
	res := Parse(fixture(t, "gtld.txt"))
	if res.Registrar != "Example Registrar, LLC" {
		t.Errorf("registrar %q", res.Registrar)
	}
	if res.Created != "2020-01-01T04:00:00Z" || res.Expires != "2027-01-01T04:00:00Z" || res.Updated != "2024-08-01T04:00:00Z" {
		t.Errorf("dates wrong: %+v", res)
	}
	if len(res.Statuses) != 2 || res.Statuses[0] != "clientTransferProhibited https://icann.org/epp#clientTransferProhibited" {
		t.Errorf("statuses %v", res.Statuses)
	}
	if len(res.NameServers) != 2 || res.NameServers[0] != "NS1.EXAMPLE.COM" {
		t.Errorf("name servers %v", res.NameServers)
	}
	if _, ok := res.Attributes["dnssec"]; !ok {
		t.Errorf("unknown keys must land in attributes: %v", res.Attributes)
	}
	if res.ReferralServer != "" {
		t.Errorf("registrar WHOIS Server must not become our referral: %q", res.ReferralServer)
	}
}

func TestParseCaFixture(t *testing.T) {
	res := Parse(fixture(t, "ca.txt"))
	if res.Registrar != "Example Registrars Inc." {
		t.Errorf("registrar %q", res.Registrar)
	}
	if res.Created != "2020/04/01" || res.Expires != "2027/04/01" {
		t.Errorf("dates wrong: %+v", res)
	}
	if want := []string{"ns1.easleyowl.ca", "ns2.easleyowl.ca"}; len(res.NameServers) != 2 || res.NameServers[0] != want[0] || res.NameServers[1] != want[1] {
		t.Errorf("space-separated name server line must split: %v", res.NameServers)
	}
	if res.Statuses[0] != "autoRenewPeriod" {
		t.Errorf("statuses %v", res.Statuses)
	}
}

func TestParseNotFoundFixture(t *testing.T) {
	res := Parse(fixture(t, "notfound.txt"))
	if res.Registrar != "" || res.Created != "" || len(res.NameServers) != 0 {
		t.Errorf("not-found text parsed as a record: %+v", res)
	}
}

func TestParseEmptyResponse(t *testing.T) {
	res := Parse("")
	if res.Registrar != "" || len(res.Statuses) != 0 || len(res.NameServers) != 0 || res.Attributes == nil {
		t.Errorf("empty response must parse to a zero record: %+v", res)
	}
}

func TestParseUnknownKeysToAttributes(t *testing.T) {
	res := Parse("Foo   Bar: baz\nQuux: 1\n")
	if res.Attributes["foo bar"] != "baz" || res.Attributes["quux"] != "1" {
		t.Errorf("attributes %v", res.Attributes)
	}
}
