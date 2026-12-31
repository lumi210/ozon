package ozon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type Credentials struct{ ClientID, APIKey string }
type Error struct {
	Status     int
	Message    string
	RetryAfter time.Duration
}

func (e *Error) Error() string { return fmt.Sprintf("Ozon %d: %s", e.Status, e.Message) }
func Retryable(err error) bool {
	var e *Error
	return errors.As(err, &e) && (e.Status == 429 || e.Status >= 500)
}

type Client struct {
	BaseURL  string
	HTTP     *http.Client
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
}

func New(base string) *Client {
	return &Client{BaseURL: strings.TrimRight(base, "/"), HTTP: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{MaxIdleConns: 100, MaxIdleConnsPerHost: 50, IdleConnTimeout: 90 * time.Second}}, limiters: map[string]*rate.Limiter{}}
}
func (c *Client) limiter(id string) *rate.Limiter {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.limiters[id]
	if l == nil {
		l = rate.NewLimiter(6, 1)
		c.limiters[id] = l
	}
	return l
}

// Call retries reads and 429 responses. Non-idempotent writes are never blindly
// retried after transport/server failures: a caller must reconcile first.
func (c *Client) Call(ctx context.Context, cred Credentials, path string, payload any, result any) error {
	data, err := c.Raw(ctx, cred, path, payload)
	if err != nil {
		return err
	}
	if result == nil {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(result); err != nil {
		return fmt.Errorf("invalid Ozon JSON response: %w", err)
	}
	return nil
}
func (c *Client) Raw(ctx context.Context, cred Credentials, path string, payload any) ([]byte, error) {
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "://") {
		return nil, fmt.Errorf("invalid platform path")
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	safe := strings.Contains(path, "/list") || strings.Contains(path, "/info") || strings.HasSuffix(path, "/get") || path == "/v1/seller/info" || path == "/v1/actions"
	for attempt := 0; attempt < 4; attempt++ {
		if err := c.limiter(cred.ClientID).Wait(ctx); err != nil {
			return nil, err
		}
		method := "POST"
		if path == "/v1/actions" {
			method = "GET"
			encoded = nil
		}
		req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bytes.NewReader(encoded))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Client-Id", cred.ClientID)
		req.Header.Set("Api-Key", cred.APIKey)
		response, err := c.HTTP.Do(req)
		if err != nil {
			if !safe || attempt == 3 {
				return nil, fmt.Errorf("Ozon request failed: %w", err)
			}
			if err := pause(ctx, time.Duration(200*(1<<attempt))*time.Millisecond); err != nil {
				return nil, err
			}
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 16<<20))
		response.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if response.StatusCode/100 == 2 {
			return body, nil
		}
		var failure struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &failure)
		if failure.Message == "" {
			failure.Message = http.StatusText(response.StatusCode)
		}
		if cred.APIKey != "" {
			failure.Message = strings.ReplaceAll(failure.Message, cred.APIKey, "[redacted]")
		}
		delay := time.Duration(200*(1<<attempt)+rand.IntN(100)) * time.Millisecond
		if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 {
			delay = time.Duration(seconds) * time.Second
			if delay > time.Minute {
				delay = time.Minute
			}
		}
		platformErr := &Error{Status: response.StatusCode, Message: failure.Message, RetryAfter: delay}
		if attempt == 3 || !(response.StatusCode == 429 || (safe && response.StatusCode >= 500)) {
			return nil, platformErr
		}
		if err := pause(ctx, delay); err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("Ozon retries exhausted")
}
func pause(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type SellerInfo struct {
	Name     string `json:"name"`
	Currency string `json:"currency"`
	Company  struct {
		Name string `json:"name"`
	} `json:"company"`
}

func (c *Client) SellerInfo(ctx context.Context, cred Credentials) (SellerInfo, error) {
	var result struct {
		Result SellerInfo `json:"result"`
		SellerInfo
	}
	err := c.Call(ctx, cred, "/v1/seller/info", map[string]any{}, &result)
	if result.Result.Name != "" {
		return result.Result, err
	}
	return result.SellerInfo, err
}
