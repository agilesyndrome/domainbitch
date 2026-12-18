package cmd

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilesyndrome/domainbitch/pkg/domain"
	"github.com/agilesyndrome/domainbitch/pkg/llm"
	"github.com/agilesyndrome/domainbitch/pkg/whois"
)

// fakeLLM is the suggester seam: fixed suggestions, no side effects.
type fakeLLM struct {
	domains []string
	got     string // system prompt received, for assertions
}

func (f *fakeLLM) Suggest(_ context.Context, system, _ string, n int) ([]string, error) {
	f.got = system
	return f.domains, nil
}
func (f *fakeLLM) Model() string { return "fake-mini" }

func withLLM(t *testing.T, domains []string) *fakeLLM {
	t.Helper()
	fake := &fakeLLM{domains: domains}
	oldLLM, oldTTY := newLLM, openTTY
	newLLM = func() (suggester, error) { return fake, nil }
	openTTY = func() (*os.File, error) { return nil, os.ErrNotExist } // non-interactive
	t.Cleanup(func() { newLLM, openTTY = oldLLM, oldTTY })
	return fake
}

// availableSeams makes every domain look free: no DNS, "no match" whois.
func availableSeams(t *testing.T) {
	t.Helper()
	withSeams(t, &mockResolver{}, &fakeDialer{resp: "No match for domain DOVAULT.CA\n"})
}

func runBrainstormCmd(t *testing.T, args ...string) string {
	t.Helper()
	buf := &bytes.Buffer{}
	c := newBrainstormCmd(&options{})
	c.SetOut(buf)
	c.SetIn(strings.NewReader("A document management system based in Canada\n"))
	c.SetArgs(args)
	if err := c.Execute(); err != nil {
		t.Fatalf("brainstorm: %v", err)
	}
	return buf.String()
}

func TestBrainstormFiltersInvalidAndDuplicates(t *testing.T) {
	withLLM(t, []string{"DocVault.ca", "not a domain!", "docvault.ca", "papertrail.io", ""})
	availableSeams(t)

	out := runBrainstormCmd(t)
	for _, want := range []string{"docvault.ca", "papertrail.io", "available"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	for _, banned := range []string{"not a domain"} {
		if strings.Contains(out, banned) {
			t.Errorf("output should not contain %q:\n%s", banned, out)
		}
	}
}

func TestBrainstormJSON(t *testing.T) {
	withLLM(t, []string{"docvault.ca"})
	availableSeams(t)

	buf := &bytes.Buffer{}
	c := newBrainstormCmd(&options{JSON: true})
	c.SetOut(buf)
	c.SetIn(strings.NewReader("idea\n"))
	c.SetArgs([]string{})
	if err := c.Execute(); err != nil {
		t.Fatalf("brainstorm: %v", err)
	}
	out := buf.String()
	for _, want := range []string{`"idea"`, `"results"`, `"docvault.ca"`, `"model": "fake-mini"`} {
		if !strings.Contains(out, want) {
			t.Errorf("JSON missing %q:\n%s", want, out)
		}
	}
}

func TestQueryCandidates(t *testing.T) {
	availableSeams(t)
	res, hidden := queryCandidates(context.Background(),
		[]string{"docvault.ca", "bad domain", "docvault.ca", "Papertrail.io"}, nil)
	if len(res) != 2 {
		t.Fatalf("queryCandidates returned %d results, want 2: %+v", len(res), res)
	}
	if hidden != 2 { // "bad domain" + the duplicate
		t.Errorf("hidden = %d, want 2", hidden)
	}
	if res[0].Domain != "docvault.ca" || res[1].Domain != "papertrail.io" {
		t.Errorf("domains = %s, %s", res[0].Domain, res[1].Domain)
	}
	for _, r := range res {
		if r.Verdict != domain.VerdictAvailable {
			t.Errorf("%s verdict = %s, want available (errors: %v)", r.Domain, r.Verdict, r.Errors)
		}
		if r.Whois.Raw != "" {
			t.Errorf("%s: raw whois leaked without --verbose", r.Domain)
		}
	}
}

func TestQueryCandidatesAllInvalid(t *testing.T) {
	availableSeams(t)
	if res, _ := queryCandidates(context.Background(), []string{"nope", "also nope"}, nil); len(res) != 0 {
		t.Errorf("queryCandidates = %v, want empty", res)
	}
}

func TestQueryCandidatesDropsRegistered(t *testing.T) {
	// "No match" whois for both; only taken.io has DNS records → unknown
	// (effectively taken) — it must be dropped, free.io kept.
	withSeams(t,
		&hostResolver{nsHost: "taken.io", ns: "ns1.taken.io"},
		&fakeDialer{resp: "No match for domain\n"})
	res, hidden := queryCandidates(context.Background(), []string{"taken.io", "free.io"}, nil)
	if len(res) != 1 || res[0].Domain != "free.io" {
		t.Fatalf("queryCandidates = %+v, want only free.io", res)
	}
	if hidden != 1 {
		t.Errorf("hidden = %d, want 1", hidden)
	}
}

// hostResolver returns an NS record only for one host; others look empty.
type hostResolver struct {
	nsHost, ns string
	mockResolver
}

func (h *hostResolver) LookupNS(_ context.Context, host string) ([]*net.NS, error) {
	if host == h.nsHost {
		return []*net.NS{{Host: h.ns}}, nil
	}
	return nil, nil
}

// The whois dialer seam must be safe to share across goroutines; exercised
// implicitly above via queryCandidates' concurrent Query calls.
var _ whois.Dialer = (*fakeDialer)(nil)

func TestShowSystemPrompt(t *testing.T) {
	buf := &bytes.Buffer{}
	c := newBrainstormCmd(&options{})
	c.SetOut(buf)
	c.SetArgs([]string{"--show-system-prompt"})
	if err := c.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got, want := strings.TrimSpace(buf.String()), llm.DefaultSystemPrompt; got != want {
		t.Errorf("--show-system-prompt = %q, want the default prompt", got)
	}
}

func TestSystemPromptFromFile(t *testing.T) {
	fake := withLLM(t, []string{"docvault.ca"})
	availableSeams(t)
	promptFile := filepath.Join(t.TempDir(), "custom-prompt.txt")
	custom := "Only suggest .io domains, maximum 7 characters."
	if err := os.WriteFile(promptFile, []byte(custom), 0o600); err != nil {
		t.Fatalf("write prompt file: %v", err)
	}

	runBrainstormCmd(t, "--system-prompt", promptFile)
	if fake.got != custom {
		t.Errorf("system prompt sent to LLM = %q, want %q", fake.got, custom)
	}
}

func TestSystemPromptMissingFile(t *testing.T) {
	c := newBrainstormCmd(&options{})
	c.SetOut(&bytes.Buffer{})
	c.SetIn(strings.NewReader("idea\n"))
	c.SetArgs([]string{"--system-prompt", "/nonexistent/prompt.txt"})
	err := c.Execute()
	if err == nil || !strings.Contains(err.Error(), "read system prompt") {
		t.Errorf("error = %v, want read system prompt failure", err)
	}
}
