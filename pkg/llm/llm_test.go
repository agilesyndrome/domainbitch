package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const openrouterReply = `{"choices":[{"message":{"role":"assistant","content":"[\n  \"docvault.ca\",\n  \"papertrail.io\"\n]"}}]}`

func TestSuggest(t *testing.T) {
	var gotReq *http.Request
	var gotBody []byte
	old := Transport
	Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotReq = r
		var err error
		if gotBody, err = io.ReadAll(r.Body); err != nil {
			t.Fatalf("read body: %v", err)
		}
		return jsonOK(openrouterReply), nil
	})
	t.Setenv("OPENROUTER_API_KEY", "sk-SECRET-1")
	t.Setenv("LLM_API_KEY", "")
	t.Cleanup(func() { Transport = old })

	c, err := NewFromEnv()
	if err != nil {
		t.Fatalf("NewFromEnv: %v", err)
	}
	c.sleep = func(time.Duration) {} // never sleep in tests
	domains, err := c.Suggest(context.Background(), "", "A document management system based in Canada", 8)
	if err != nil {
		t.Fatalf("Suggest: %v", err)
	}
	if want := []string{"docvault.ca", "papertrail.io"}; !equal(domains, want) {
		t.Errorf("Suggest = %v, want %v", domains, want)
	}

	if gotReq.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", gotReq.Method)
	}
	if want := "https://openrouter.ai/api/v1/chat/completions"; gotReq.URL.String() != want {
		t.Errorf("url = %s, want %s", gotReq.URL, want)
	}
	if auth := gotReq.Header.Get("Authorization"); auth != "Bearer sk-SECRET-1" {
		t.Errorf("Authorization = %q, leaks or misses key", auth)
	}
	var sent chatRequest
	if err := json.Unmarshal(gotBody, &sent); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	if sent.Model != DefaultModel {
		t.Errorf("model = %s, want %s", sent.Model, DefaultModel)
	}
	if sent.Messages[0].Content != DefaultSystemPrompt {
		t.Error("empty system prompt did not fall back to DefaultSystemPrompt")
	}
	if len(sent.Messages) != 2 || sent.Messages[1].Content == "" {
		t.Errorf("messages = %+v, want system+user with the idea", sent.Messages)
	}
}

func TestSuggestFencedReply(t *testing.T) {
	old := Transport
	Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return jsonOK("{\"choices\":[{\"message\":{\"content\":\"```json\\n[\\\"docvault.ca\\\"]\\n```\"}}]}"), nil
	})
	t.Cleanup(func() { Transport = old })
	t.Setenv("OPENROUTER_API_KEY", "")
	t.Setenv("LLM_API_KEY", "k")
	t.Setenv("LLM_BASE_URL", "http://localhost:9/v1")
	t.Setenv("LLM_MODEL", "local-mini")

	c, err := NewFromEnv()
	if err != nil {
		t.Fatalf("NewFromEnv: %v", err)
	}
	domains, err := c.Suggest(context.Background(), "", "idea", 1)
	if err != nil {
		t.Fatalf("Suggest: %v", err)
	}
	if want := []string{"docvault.ca"}; !equal(domains, want) {
		t.Errorf("Suggest = %v, want %v", domains, want)
	}
	if c.Model() != "local-mini" {
		t.Errorf("Model = %s, want local-mini", c.Model())
	}
}

func TestNewFromEnvUnconfigured(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "")
	t.Setenv("LLM_API_KEY", "")
	t.Setenv("LLM_BASE_URL", "")
	if _, err := NewFromEnv(); err == nil {
		t.Error("NewFromEnv succeeded without a key")
	}
}

func TestSuggestAuthError(t *testing.T) {
	old := Transport
	Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return jsonStatus(401, `{"error":"bad key"}`), nil
	})
	t.Cleanup(func() { Transport = old })
	t.Setenv("OPENROUTER_API_KEY", "bad")
	t.Setenv("LLM_API_KEY", "")
	c, err := NewFromEnv()
	if err != nil {
		t.Fatalf("NewFromEnv: %v", err)
	}
	if _, err := c.Suggest(context.Background(), "", "idea", 1); err == nil || !strings.Contains(err.Error(), "authorization") {
		t.Errorf("Suggest error = %v, want authorization failure", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonOK(body string) *http.Response { return jsonStatus(200, body) }
func jsonStatus(s int, b string) *http.Response {
	return &http.Response{StatusCode: s, Body: io.NopCloser(strings.NewReader(b)), Header: http.Header{}}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
