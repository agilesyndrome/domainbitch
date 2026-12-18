package cloudflare

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/agilesyndrome/domainbitch/internal/testutil"
	"github.com/agilesyndrome/domainbitch/pkg/registrar"
)

type respFunc func(*http.Request) (*http.Response, error)

func (f respFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{},
	}
}

func envJSON(result string) string {
	return `{"success":true,"errors":[],"result":` + result + `}`
}

func testClient(rt http.RoundTripper) *Client {
	return &Client{
		base:    "https://cf.test/client/v4",
		token:   "test-token",
		account: "acct-1",
		rt:      rt,
		sleep:   func(time.Duration) {},
	}
}

// availableResult builds a registrable result payload for the given names.
func availableResult(names ...string) string {
	ds := make([]string, len(names))
	for i, n := range names {
		ds[i] = fmt.Sprintf(`{"name":%q,"registrable":true,"tier":"standard","pricing":{"currency":"USD","registration_cost":"9.77"}}`, n)
	}
	return `{"domains":[` + strings.Join(ds, ",") + `]}`
}

func TestAuthHeadersAndAccountPath(t *testing.T) {
	var auth, method, path string
	c := testClient(respFunc(func(r *http.Request) (*http.Response, error) {
		auth = r.Header.Get("Authorization")
		method = r.Method
		path = r.URL.Path
		return jsonResp(200, envJSON(availableResult("easleyowl.ca"))), nil
	}))
	if _, err := c.Check(context.Background(), []string{"easleyowl.ca"}); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer test-token" {
		t.Errorf("auth header %q", auth)
	}
	if method != http.MethodPost {
		t.Errorf("availability check must POST, got %q", method)
	}
	if path != "/client/v4/accounts/acct-1/registrar/domain-check" {
		t.Errorf("path %q", path)
	}
}

func TestNewFromEnvRequiresCredentials(t *testing.T) {
	t.Setenv("CLOUDFLARE_API_TOKEN", "")
	t.Setenv("CLOUDFLARE_ACCOUNT_ID", "")
	_, err := NewFromEnv()
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("want ErrNotConfigured, got %v", err)
	}
	if !strings.Contains(err.Error(), "CLOUDFLARE_API_TOKEN") || !strings.Contains(err.Error(), "CLOUDFLARE_ACCOUNT_ID") {
		t.Errorf("error must name the env vars: %v", err)
	}
}

func TestCheckMapping(t *testing.T) {
	cases := []struct {
		name string
		body string
		want registrar.Availability
	}{
		{"available", availableResult("d.test"),
			registrar.Availability{Domain: "d.test", Purchasable: true, Message: "available", Price: &registrar.Price{Amount: 9.77, Currency: "USD"}}},
		{"premium tier", `{"domains":[{"name":"d.test","registrable":true,"tier":"premium","pricing":{"currency":"EUR","registration_cost":"99.00"}}]}`,
			registrar.Availability{Domain: "d.test", Purchasable: false, Premium: true, Message: "premium registration not supported via API"}},
		{"registered", `{"domains":[{"name":"d.test","registrable":false,"reason":"domain_unavailable"}]}`,
			registrar.Availability{Domain: "d.test", Purchasable: false, Message: "domain_unavailable"}},
		{"unsupported extension", `{"domains":[{"name":"d.test","registrable":false,"reason":"extension_not_supported_via_api"}]}`,
			registrar.Availability{Domain: "d.test", Purchasable: false, Message: "extension_not_supported_via_api"}},
		{"omitted by API", `{"domains":[]}`,
			registrar.Availability{Domain: "d.test", Purchasable: false, Message: "no result from registrar"}},
	}
	for _, tc := range cases {
		c := testClient(respFunc(func(*http.Request) (*http.Response, error) {
			return jsonResp(200, envJSON(tc.body)), nil
		}))
		avs, err := c.Check(context.Background(), []string{"d.test"})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := avs[0]
		if got.Purchasable != tc.want.Purchasable || got.Premium != tc.want.Premium ||
			got.Reserved != tc.want.Reserved || got.Message != tc.want.Message {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
		if tc.want.Price == nil {
			if got.Price != nil {
				t.Errorf("%s: expected no price, got %+v", tc.name, got.Price)
			}
			continue
		}
		if got.Price == nil || got.Price.Amount != tc.want.Price.Amount || got.Price.Currency != tc.want.Price.Currency {
			t.Errorf("%s: price %+v, want %+v (currency must be verbatim)", tc.name, got.Price, tc.want.Price)
		}
	}
}

func TestCheckPreservesInputOrder(t *testing.T) {
	// API may return results in any order; output must follow input.
	c := testClient(respFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResp(200, envJSON(availableResult("b.test", "a.test"))), nil
	}))
	avs, err := c.Check(context.Background(), []string{"a.test", "b.test"})
	if err != nil {
		t.Fatal(err)
	}
	if avs[0].Domain != "a.test" || avs[1].Domain != "b.test" {
		t.Errorf("order lost: %+v", avs)
	}
}

func TestCheckAPIErrorSurfacesCode(t *testing.T) {
	c := testClient(respFunc(func(*http.Request) (*http.Response, error) {
		return jsonResp(200, `{"success":false,"errors":[{"code":10000,"message":"bad token"}]}`), nil
	}))
	_, err := c.Check(context.Background(), []string{"d.test"})
	if err == nil || !strings.Contains(err.Error(), "10000") || !strings.Contains(err.Error(), "bad token") {
		t.Errorf("cloudflare error must surface: %v", err)
	}
}

func TestRetryOn429ThenSucceeds(t *testing.T) {
	attempts := 0
	c := testClient(respFunc(func(*http.Request) (*http.Response, error) {
		attempts++
		if attempts == 1 {
			return jsonResp(429, `{}`), nil
		}
		return jsonResp(200, envJSON(availableResult("d.test"))), nil
	}))
	_, err := c.Check(context.Background(), []string{"d.test"})
	if err != nil {
		t.Fatalf("429 then 200 should succeed, got %v", err)
	}
	if attempts != 2 {
		t.Errorf("expected exactly 2 calls, got %d", attempts)
	}
}

func TestPersistent429FailsTyped(t *testing.T) {
	attempts := 0
	c := testClient(respFunc(func(*http.Request) (*http.Response, error) {
		attempts++
		return jsonResp(429, `{}`), nil
	}))
	_, err := c.Check(context.Background(), []string{"d.test"})
	if !errors.Is(err, ErrRateLimit) {
		t.Errorf("want ErrRateLimit, got %v", err)
	}
	if attempts != 3 {
		t.Errorf("retry cap is 2 (3 calls total), got %d", attempts)
	}
}

func TestAuth403FailsTypedWithoutRetry(t *testing.T) {
	attempts := 0
	c := testClient(respFunc(func(*http.Request) (*http.Response, error) {
		attempts++
		return jsonResp(403, `{"success":false,"errors":[{"code":9109,"message":"unauthorized"}]}`), nil
	}))
	_, err := c.Check(context.Background(), []string{"d.test"})
	if !errors.Is(err, ErrAuth) {
		t.Errorf("want ErrAuth, got %v", err)
	}
	if attempts != 1 {
		t.Errorf("403 must not retry, got %d calls", attempts)
	}
}

func TestErrorNeverLeaksToken(t *testing.T) {
	c := testClient(respFunc(func(*http.Request) (*http.Response, error) {
		return jsonResp(403, `{}`), nil
	}))
	_, err := c.Check(context.Background(), []string{"d.test"})
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "test-token") {
		t.Errorf("credentials leaked into error: %v", err)
	}
}

func TestPurchaseDryRunMakesNoMutatingCalls(t *testing.T) {
	c := testClient(testutil.AssertNoMutation(t, respFunc(func(*http.Request) (*http.Response, error) {
		return jsonResp(200, envJSON(availableResult("easleyowl.ca"))), nil
	})))
	res, err := c.Purchase(context.Background(), "easleyowl.ca", registrar.PurchaseOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res.DryRun || res.OrderID != "" {
		t.Errorf("dry-run result must be a plan, got %+v", res)
	}
	if res.Price == nil || res.Price.Amount != 9.77 || res.Price.Currency != "USD" {
		t.Errorf("dry-run must price verbatim: %+v", res.Price)
	}
	if !strings.Contains(res.Message, "would register") {
		t.Errorf("plan message: %q", res.Message)
	}
}

func TestPurchaseRealReturnsOrder(t *testing.T) {
	posts := 0
	c := testClient(respFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/registrar/registrations") {
			posts++
			return jsonResp(200, envJSON(`{"state":"succeeded","completed":true}`)), nil
		}
		return jsonResp(200, envJSON(availableResult("easleyowl.ca"))), nil
	}))
	res, err := c.Purchase(context.Background(), "easleyowl.ca", registrar.PurchaseOptions{DryRun: false})
	if err != nil {
		t.Fatal(err)
	}
	if posts != 1 {
		t.Errorf("real purchase should issue exactly one order POST, got %d", posts)
	}
	if res.OrderID != "succeeded" || res.DryRun {
		t.Errorf("result %+v", res)
	}
}

func TestPurchaseNonPurchasableShortCircuits(t *testing.T) {
	posts := 0
	c := testClient(respFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/registrar/registrations") {
			posts++
		}
		return jsonResp(200, envJSON(`{"domains":[{"name":"taken.test","registrable":false,"reason":"domain_unavailable"}]}`)), nil
	}))
	_, err := c.Purchase(context.Background(), "taken.test", registrar.PurchaseOptions{DryRun: false})
	if !errors.Is(err, ErrNotPurchasable) {
		t.Fatalf("want ErrNotPurchasable, got %v", err)
	}
	if posts != 0 {
		t.Errorf("no order POST may happen for a non-purchasable domain, got %d", posts)
	}
}

func TestEnvClientAdaptsRegistry(t *testing.T) {
	if (envClient{}).Name() != "cloudflare" {
		t.Error("plugin name drifted")
	}
	var _ registrar.Registrar = envClient{}
}
