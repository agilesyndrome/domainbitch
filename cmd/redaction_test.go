package cmd

import (
	"net/http"
	"strings"
	"testing"
)

// TestTokenNeverLeaksIntoOutput is the E10S2 redaction regression: with the
// real token in the env, no command output or error may contain it.
func TestTokenNeverLeaksIntoOutput(t *testing.T) {
	const token = "tok-SECRET-abc123"
	t.Setenv("CLOUDFLARE_API_TOKEN", token)
	t.Setenv("CLOUDFLARE_ACCOUNT_ID", "acct-1")
	installCloudflare(t, respFunc(func(*http.Request) (*http.Response, error) {
		return jsonResp(403, `{"success":false,"errors":[{"code":9109,"message":"unauthorized"}]}`), nil
	}))
	withSeams(t, &mockResolver{}, &fakeDialer{resp: availableWhois})

	out, errOut, err := runRoot(t, "query", "easleyowl.ca", "--verbose", "--registrar", "cloudflare")
	if err != nil {
		t.Fatalf("query degrades on registrar failure: %v", err)
	}
	if !strings.Contains(out+errOut, "authorization failed") {
		t.Errorf("expected a typed auth error in the note, got %q %q", out, errOut)
	}
	if strings.Contains(out+errOut, token) {
		t.Errorf("token leaked into query output")
	}

	out, errOut, err = runRoot(t, "purchase", "easleyowl.ca", "--registrar", "cloudflare", "--dry-run", "--json")
	if err == nil {
		t.Fatal("purchase without API access must fail")
	}
	if strings.Contains(out+errOut+err.Error(), token) {
		t.Errorf("token leaked into purchase failure output")
	}
	if !strings.Contains(err.Error(), "authorization failed") {
		t.Errorf("failure must be typed, got %v", err)
	}
}
