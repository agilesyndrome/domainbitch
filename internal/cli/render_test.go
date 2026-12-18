package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/agilesyndrome/domainbitch/pkg/dns"
	"github.com/agilesyndrome/domainbitch/pkg/domain"
	"github.com/agilesyndrome/domainbitch/pkg/registrar"
	"github.com/agilesyndrome/domainbitch/pkg/whois"
)

func sampleQuery() domain.QueryResult {
	return domain.QueryResult{
		Domain: "example.test",
		Parts: domain.Parts{
			Input: "example.test", Host: "example.test",
			SLD: "example", TLD: "test", ETLDPlus1: "example.test",
		},
		DNS: dns.Result{
			Domain: "example.test",
			NS:     []dns.NSRecord{{Host: "ns1.example.test"}},
			MX:     []dns.MXRecord{},
			A:      []dns.ARecord{},
		},
		Whois: whois.Result{
			Registrar:   "Example Registrar, LLC",
			Created:     "2020-01-01",
			Expires:     "2027-01-01",
			Statuses:    []string{"ok"},
			NameServers: []string{"ns1.example.test"},
		},
		Verdict: domain.VerdictRegistered,
		Reasons: []string{"DNS records exist", "whois record found"},
	}
}

func TestPrettyOutputHasNoANSIWhenNotTTY(t *testing.T) {
	var buf bytes.Buffer
	if err := Render(&buf, sampleQuery(), Options{}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.ContainsRune(out, '\x1b') {
		t.Errorf("ANSI codes leaked into non-TTY output: %q", out)
	}
	if !strings.Contains(out, "example.test") {
		t.Errorf("pretty output must name the domain: %q", out)
	}
	if !strings.Contains(out, "registered") {
		t.Errorf("pretty output must show the verdict: %q", out)
	}
}

func TestRenderDoesNotMutateInput(t *testing.T) {
	in := sampleQuery()
	want := sampleQuery()
	var buf bytes.Buffer
	if err := Render(&buf, in, Options{Verbose: true}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, want) {
		t.Error("render must not mutate its input")
	}
}

func TestJSONGolden(t *testing.T) {
	var buf bytes.Buffer
	if err := Render(&buf, sampleQuery(), Options{JSON: true}); err != nil {
		t.Fatal(err)
	}
	var got, want map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/query_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("JSON contract drifted.\n got: %v\nwant: %v", got, want)
	}
}

func TestPurchaseDryRunBanner(t *testing.T) {
	var buf bytes.Buffer
	res := registrar.PurchaseResult{
		Domain: "d.test", Registrar: "fake", DryRun: true,
		Price: &registrar.Price{Amount: 9.77, Currency: "USD"},
	}
	if err := Render(&buf, res, Options{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "DRY RUN — no purchase was made") {
		t.Errorf("dry-run banner missing: %q", buf.String())
	}
}

func TestPurchaseSuccessRender(t *testing.T) {
	var buf bytes.Buffer
	res := registrar.PurchaseResult{Domain: "d.test", Registrar: "fake", OrderID: "ORD-7"}
	if err := Render(&buf, res, Options{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "ORD-7") {
		t.Errorf("order id must render: %q", buf.String())
	}
}

func TestUnknownTypeFallsBackToJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := Render(&buf, map[string]int{"a": 1}, Options{}); err != nil {
		t.Fatal(err)
	}
	var got map[string]int
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Errorf("fallback must be valid JSON: %v", err)
	}
}
