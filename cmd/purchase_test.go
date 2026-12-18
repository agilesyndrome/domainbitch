package cmd

import (
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestPurchasePromptDeclineAborts(t *testing.T) {
	fake := registerFake(t)
	out, _, err := runRootIn(t, "n\n", "purchase", "easleyowl.ca", "--registrar", "fake")
	if err != nil {
		t.Fatalf("declining must exit 0: %v", err)
	}
	if !strings.Contains(out, "aborted — nothing was purchased") {
		t.Errorf("expected abort message, got %q", out)
	}
	if len(fake.calls) != 1 || !fake.calls[0].DryRun {
		t.Errorf("only the safe dry-run call may happen: %+v", fake.calls)
	}
}

func TestPurchasePromptAcceptPurchases(t *testing.T) {
	fake := registerFake(t)
	out, _, err := runRootIn(t, "y\n", "purchase", "easleyowl.ca", "--registrar", "fake")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "ORD-1") {
		t.Errorf("expected order id in output, got %q", out)
	}
	if len(fake.calls) != 2 || !fake.calls[0].DryRun || fake.calls[1].DryRun {
		t.Errorf("call sequence must be dry-run then real: %+v", fake.calls)
	}
}

func TestPurchaseYesSkipsPrompt(t *testing.T) {
	fake := registerFake(t)
	out, _, err := runRootIn(t, "", "purchase", "easleyowl.ca", "--registrar", "fake", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "[y/N]") {
		t.Errorf("--yes must not prompt: %q", out)
	}
	if len(fake.calls) != 2 {
		t.Errorf("expected dry-run + real purchase, got %+v", fake.calls)
	}
}

func TestPurchaseDryRunNeverTouchesPurchase(t *testing.T) {
	fake := registerFake(t)
	out, _, err := runRootIn(t, "", "purchase", "easleyowl.ca", "--registrar", "fake", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "[y/N]") {
		t.Errorf("--dry-run must not prompt: %q", out)
	}
	if !strings.Contains(out, "DRY RUN — no purchase was made") {
		t.Errorf("dry-run must say so explicitly: %q", out)
	}
	if len(fake.calls) != 1 || !fake.calls[0].DryRun {
		t.Errorf("dry-run must issue exactly one dry call: %+v", fake.calls)
	}
}

func TestPurchaseDryRunJSONGolden(t *testing.T) {
	registerFake(t)
	out, _, err := runRootIn(t, "", "purchase", "easleyowl.ca", "--registrar", "fake", "--dry-run", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got, want map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	data, err := os.ReadFile("testdata/purchase_dryrun_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dry-run JSON drifted.\n got: %v\nwant: %v", got, want)
	}
}

func TestPurchaseUnconfiguredRegistrarExplainsEnv(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "")
	t.Setenv("CLOUDFLARE_ACCOUNT_ID", "")
	_, errOut, err := runRoot(t, "purchase", "easleyowl.ca", "--registrar", "cloudflare")
	if err == nil {
		t.Fatal("purchasing without credentials must fail")
	}
	joined := err.Error() + errOut
	if !strings.Contains(joined, "CLOUDFLARE_API_TOKEN") {
		t.Errorf("error must name the missing env var, got %q", joined)
	}
}

func TestPurchaseAmbiguousRegistrarNeedsFlag(t *testing.T) {
	registerFake(t)
	_, _, err := runRoot(t, "purchase", "easleyowl.ca")
	if err == nil || !strings.Contains(err.Error(), "--registrar") {
		t.Errorf("with multiple registrars --registrar is required, got %v", err)
	}
}

// TestPurchaseDryRunSafetyIsEnforced is the E7S4 regression: the real
// command, end to end, against a transport that fails the test on any
// mutating call.
func TestPurchaseDryRunSafetyIsEnforced(t *testing.T) {
	noMutationCloudflare(t)
	out, _, err := runRootIn(t, "", "purchase", "easleyowl.ca", "--registrar", "cloudflare", "--dry-run", "--json")
	if err != nil {
		t.Fatalf("dry-run must pass the mutation guard: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got["dryRun"] != true || got["registrar"] != "cloudflare" {
		t.Errorf("dry-run contract broken: %v", got)
	}
	if _, has := got["orderID"]; has {
		t.Errorf("a dry run must never carry an order id: %v", got)
	}
}

// TestPurchaseRealOrderCompletes proves the real path works through the CLI
// (the mutation guard is intentionally NOT used here).
func TestPurchaseRealOrderCompletes(t *testing.T) {
	var posts int
	installCloudflare(t, respFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/registrar/registrations") {
			posts++
			return jsonResp(200, `{"success":true,"errors":[],"result":{"state":"succeeded","completed":true}}`), nil
		}
		return jsonResp(200, cfAvailable), nil
	}))
	out, _, err := runRootIn(t, "", "purchase", "easleyowl.ca", "--registrar", "cloudflare", "--yes", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got["orderID"] != "succeeded" || got["dryRun"] != false {
		t.Errorf("real purchase result wrong: %v", got)
	}
	if posts != 1 {
		t.Errorf("exactly one order POST expected, got %d", posts)
	}
}
