// Package cloudflare is the Cloudflare Registrar plugin.
package cloudflare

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

// Transport is the HTTP seam (injectable in tests).
var Transport http.RoundTripper = http.DefaultTransport

var (
	// ErrNotConfigured means the env credentials are missing entirely.
	ErrNotConfigured = errors.New("cloudflare registrar not configured")
	// ErrAuth covers 401/403 from the API.
	ErrAuth = errors.New("cloudflare authorization failed")
	// ErrRateLimit covers persistent 429s after retries.
	ErrRateLimit = errors.New("cloudflare rate limited")
	// ErrNotPurchasable means the domain cannot be bought here.
	ErrNotPurchasable = errors.New("cloudflare: domain not purchasable")
)

const defaultBase = "https://api.cloudflare.com/client/v4"

// Client talks to the Cloudflare Registrar API with credentials from the
// environment only.
type Client struct {
	base    string
	token   string
	account string
	rt      http.RoundTripper
	sleep   func(time.Duration) // retry backoff; injectable for tests
}

// NewFromEnv reads CLOUDFLARE_API_TOKEN and CLOUDFLARE_ACCOUNT_ID.
func NewFromEnv() (*Client, error) {
	token := os.Getenv("CLOUDFLARE_API_TOKEN")
	account := os.Getenv("CLOUDFLARE_ACCOUNT_ID")
	if token == "" || account == "" {
		return nil, fmt.Errorf("%w: set CLOUDFLARE_API_TOKEN and CLOUDFLARE_ACCOUNT_ID", ErrNotConfigured)
	}
	return &Client{base: defaultBase, token: token, account: account, rt: Transport, sleep: time.Sleep}, nil
}

// Name implements registrar.Registrar.
func (c *Client) Name() string { return "cloudflare" }

// envelope is the standard Cloudflare API response wrapper.
type envelope struct {
	Success bool            `json:"success"`
	Errors  []apiError      `json:"errors"`
	Result  json.RawMessage `json:"result"`
}

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// do performs one API call with retry on 429/5xx (2 retries max). Errors
// carry the status and Cloudflare's own message, never request headers.
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	const attempts = 3
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			c.sleep(backoff(attempt))
		}
		done, err := c.try(ctx, method, path, payload, out)
		if done {
			return err
		}
		lastErr = err
	}
	return lastErr
}

// try returns done=true when the outcome is final (success or non-retryable).
func (c *Client) try(ctx context.Context, method, path string, payload []byte, out any) (bool, error) {
	var rdr io.Reader
	if payload != nil {
		rdr = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rdr)
	if err != nil {
		return true, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.rt.RoundTrip(req)
	if err != nil {
		return true, fmt.Errorf("cloudflare: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return true, fmt.Errorf("cloudflare: read response: %w", err)
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests, resp.StatusCode >= 500:
		return false, fmt.Errorf("%w: status %d", ErrRateLimit, resp.StatusCode)
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		return true, fmt.Errorf("%w: status %d: %s", ErrAuth, resp.StatusCode, cfMessage(data))
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return true, fmt.Errorf("cloudflare: status %d: %s", resp.StatusCode, cfMessage(data))
	}
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return true, fmt.Errorf("cloudflare: decode response: %w", err)
	}
	if !env.Success {
		return true, fmt.Errorf("cloudflare: API error: %s", cfMessage(data))
	}
	if out != nil && len(env.Result) > 0 {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return true, fmt.Errorf("cloudflare: decode result: %w", err)
		}
	}
	return true, nil
}

func backoff(attempt int) time.Duration {
	return time.Duration(attempt) * 500 * time.Millisecond
}

// cfMessage extracts Cloudflare's error list into a short user-safe string.
func cfMessage(data []byte) string {
	var env envelope
	_ = json.Unmarshal(data, &env)
	if len(env.Errors) == 0 {
		return "no error detail"
	}
	msg := ""
	for _, e := range env.Errors {
		msg += fmt.Sprintf("[code %d] %s ", e.Code, e.Message)
	}
	return strings.TrimSpace(msg)
}
