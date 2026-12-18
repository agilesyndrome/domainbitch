package domain

import (
	"strings"
	"testing"
)

func TestDomainParts(t *testing.T) {
	cases := []struct {
		in                    string
		host, sld, tld, etld1 string
	}{
		{"easleyowl.ca", "easleyowl.ca", "easleyowl", "ca", "easleyowl.ca"},
		{"HTTPS://WWW.Example.co.uk/path", "www.example.co.uk", "example", "co.uk", "example.co.uk"},
		{"easleyowl.ca.", "easleyowl.ca", "easleyowl", "ca", "easleyowl.ca"},
	}
	for _, tc := range cases {
		p, err := DomainParts(tc.in)
		if err != nil {
			t.Fatalf("DomainParts(%q): %v", tc.in, err)
		}
		if p.Host != tc.host || p.SLD != tc.sld || p.TLD != tc.tld || p.ETLDPlus1 != tc.etld1 {
			t.Errorf("DomainParts(%q) = %+v, want host=%s sld=%s tld=%s etld1=%s", tc.in, p, tc.host, tc.sld, tc.tld, tc.etld1)
		}
		if p.Input != tc.in {
			t.Errorf("input must be preserved verbatim, got %q", p.Input)
		}
	}
}

func TestDomainPartsRejects(t *testing.T) {
	cases := []string{
		"",
		"not a domain",
		"1.2.3.4",
		"-leadinghyphen.com",
		"bad!.com",
		"trailing-dash-.com",
	}
	for _, in := range cases {
		if _, err := DomainParts(in); err == nil {
			t.Errorf("DomainParts(%q) should fail", in)
		}
	}
	if _, err := DomainParts("singlelabel"); err == nil {
		t.Error("bare label should fail etld+1 derivation")
	}
}

func TestDomainPartsErrorsMentionInput(t *testing.T) {
	_, err := DomainParts("bad!.com")
	if err == nil || !strings.Contains(err.Error(), "hostname") {
		t.Errorf("error should explain the hostname problem, got %v", err)
	}
}
