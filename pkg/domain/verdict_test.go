package domain

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/agilesyndrome/domainbitch/pkg/dns"
	"github.com/agilesyndrome/domainbitch/pkg/registrar"
	"github.com/agilesyndrome/domainbitch/pkg/whois"
)

func registeredDNS() dns.Result {
	return dns.Result{NS: []dns.NSRecord{{Host: "ns1.example.ca"}}}
}

func TestInferMatrix(t *testing.T) {
	price := &registrar.Price{Amount: 9.77, Currency: "USD"}
	cases := []struct {
		name string
		d    dns.Result
		w    whois.Signal
		r    *registrar.Availability
		want Verdict
	}{
		{"records+record", registeredDNS(), whois.SignalRegistered, nil, VerdictRegistered},
		{"clean+notfound", dns.Result{}, whois.SignalAvailable, nil, VerdictAvailable},
		{"only weak available", dns.Result{}, whois.SignalUnknown, nil, VerdictUnknown},
		{"only dns registered", registeredDNS(), whois.SignalUnknown, nil, VerdictRegistered},
		{"conflict", registeredDNS(), whois.SignalAvailable, nil, VerdictUnknown},
		{"registrar reserved wins", dns.Result{}, whois.SignalAvailable,
			&registrar.Availability{Reserved: true, Purchasable: false}, VerdictReserved},
		{"registrar premium", dns.Result{}, whois.SignalAvailable,
			&registrar.Availability{Purchasable: true, Premium: true, Price: price}, VerdictPremium},
		{"registrar purchasable seals it", dns.Result{}, whois.SignalAvailable,
			&registrar.Availability{Purchasable: true, Price: price}, VerdictAvailable},
		{"registrar not purchasable + notfound", dns.Result{}, whois.SignalAvailable,
			&registrar.Availability{Purchasable: false, Message: "nope"}, VerdictUnknown},
	}
	for _, tc := range cases {
		verdict, reasons := Infer(tc.d, tc.w, tc.r)
		if verdict != tc.want {
			t.Errorf("%s: verdict = %s, want %s (reasons %v)", tc.name, verdict, tc.want, reasons)
		}
		if len(reasons) == 0 {
			t.Errorf("%s: every verdict must cite reasons", tc.name)
		}
	}
}

func TestInferConflictListsBothSides(t *testing.T) {
	_, reasons := Infer(registeredDNS(), whois.SignalAvailable, nil)
	joined := strings.Join(reasons, "\n")
	if !strings.Contains(joined, "DNS records exist") || !strings.Contains(joined, "whois reports domain not found") || !strings.Contains(joined, "conflicting") {
		t.Errorf("conflict reasons must cite both sides: %v", reasons)
	}
}

func TestInferReservedCitesRegistrar(t *testing.T) {
	_, reasons := Infer(dns.Result{}, whois.SignalUnknown, &registrar.Availability{Reserved: true})
	if !strings.Contains(reasons[0], "reserved") {
		t.Errorf("reserved reason should name reserved state: %v", reasons)
	}
}

func TestVerdictJSONContract(t *testing.T) {
	type wrap struct {
		Verdict Verdict  `json:"verdict"`
		Reasons []string `json:"reasons"`
	}
	data, err := json.Marshal(wrap{Verdict: VerdictAvailable, Reasons: []string{"x"}})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["verdict"]; !ok {
		t.Errorf("missing verdict key: %s", data)
	}
	if _, ok := got["reasons"]; !ok {
		t.Errorf("missing reasons key: %s", data)
	}
}
