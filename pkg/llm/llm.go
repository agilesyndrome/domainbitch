// Package llm talks to OpenAI-compatible chat-completion endpoints to
// brainstorm domain name candidates. OpenRouter is the default provider;
// any compatible endpoint works through the generic LLM_* configuration.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Default provider settings: OpenRouter with a cheap mini model. Override
// the model with LLM_MODEL to use any other OpenRouter model.
const (
	DefaultBaseURL = "https://openrouter.ai/api/v1"
	DefaultModel   = "openai/gpt-4o-mini"
)

var (
	// ErrNotConfigured means no API key was found in the environment.
	ErrNotConfigured = errors.New("llm not configured: set OPENROUTER_API_KEY (or LLM_API_KEY + LLM_BASE_URL)")
	// ErrAuth covers 401/403 from the endpoint.
	ErrAuth = errors.New("llm authorization failed")
	// ErrRateLimit covers persistent 429s after retries.
	ErrRateLimit = errors.New("llm rate limited")
)

// Transport is the HTTP seam (injectable in tests).
var Transport http.RoundTripper = http.DefaultTransport

// Client talks to one OpenAI-compatible endpoint. It only ever suggests
// domains — it has no purchase capability by construction.
type Client struct {
	base  string
	key   string
	model string
	rt    http.RoundTripper
	sleep func(time.Duration) // retry backoff; injectable for tests
}

var backoff = func(attempt int) time.Duration {
	return time.Duration(attempt) * 500 * time.Millisecond
}

// NewFromEnv reads credentials from the environment only:
//
//	OPENROUTER_API_KEY            → OpenRouter defaults (LLM_MODEL still applies)
//	LLM_API_KEY + LLM_BASE_URL    → any OpenAI-compatible endpoint
//	LLM_MODEL                     → model override (required with LLM_BASE_URL)
func NewFromEnv() (*Client, error) {
	key, base, model := os.Getenv("LLM_API_KEY"), os.Getenv("LLM_BASE_URL"), os.Getenv("LLM_MODEL")
	if key == "" {
		key = os.Getenv("OPENROUTER_API_KEY")
		if base == "" {
			base = DefaultBaseURL
		}
		if model == "" {
			model = DefaultModel
		}
	}
	if key == "" || base == "" || model == "" {
		return nil, ErrNotConfigured
	}
	return &Client{base: strings.TrimRight(base, "/"), key: key, model: model, rt: Transport, sleep: time.Sleep}, nil
}

// Model reports the configured model (shown in CLI output).
func (c *Client) Model() string { return c.model }

// DefaultSystemPrompt is the built-in suggestion prompt: the output of
// --show-system-prompt and the base for --system-prompt overrides.
const DefaultSystemPrompt = `You brainstorm purchasable domain names. Reply with ONLY a JSON array of
lowercase domain strings (registrable names like "example.com" or "example.ca"),
no explanations, no markdown. Prefer short, brandable names.`

// Suggest asks the model for n domain-name candidates for idea, using the
// given system prompt (empty means DefaultSystemPrompt). It returns the
// model's strings verbatim — validation happens in the caller.
func (c *Client) Suggest(ctx context.Context, system, idea string, n int) ([]string, error) {
	if n < 1 {
		n = 8
	}
	if system == "" {
		system = DefaultSystemPrompt
	}
	user := fmt.Sprintf("Project idea: %s\nReturn exactly %d distinct domains.", idea, n)
	reqBody := chatRequest{
		Model: c.model,
		Messages: []message{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}
	var chat chatResponse
	if err := c.post(ctx, payload, &chat); err != nil {
		return nil, err
	}
	if len(chat.Choices) == 0 {
		return nil, fmt.Errorf("llm: empty response (model %s)", c.model)
	}
	return parseDomainArray(chat.Choices[0].Message.Content)
}

// post performs one chat-completion call with retry on 429/5xx.
func (c *Client) post(ctx context.Context, payload []byte, out *chatResponse) error {
	const attempts = 3
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			c.sleep(backoff(attempt))
		}
		done, err := c.try(ctx, payload, out)
		if done {
			return err
		}
		lastErr = err
	}
	return lastErr
}

// try returns done=true when the outcome is final (success or non-retryable).
func (c *Client) try(ctx context.Context, payload []byte, out *chatResponse) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return true, fmt.Errorf("llm: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.rt.RoundTrip(req)
	if err != nil {
		return true, fmt.Errorf("llm: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return true, fmt.Errorf("llm: read response: %w", err)
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests, resp.StatusCode >= 500:
		return false, fmt.Errorf("%w: status %d", ErrRateLimit, resp.StatusCode)
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		return true, fmt.Errorf("%w: status %d", ErrAuth, resp.StatusCode)
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return true, fmt.Errorf("llm: status %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if err := json.Unmarshal(data, out); err != nil {
		return true, fmt.Errorf("llm: decode response: %w", err)
	}
	return true, nil
}

// parseDomainArray pulls the JSON string array out of the model's reply,
// tolerating markdown fences and stray prose around it.
func parseDomainArray(content string) ([]string, error) {
	start, end := strings.Index(content, "["), strings.LastIndex(content, "]")
	if start < 0 || end < start {
		return nil, fmt.Errorf("llm: no JSON array in reply: %.120s", content)
	}
	var domains []string
	if err := json.Unmarshal([]byte(content[start:end+1]), &domains); err != nil {
		return nil, fmt.Errorf("llm: decode domains: %w", err)
	}
	return domains, nil
}

type chatRequest struct {
	Model    string    `json:"model"`
	Messages []message `json:"messages"`
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message message `json:"message"`
	} `json:"choices"`
}
