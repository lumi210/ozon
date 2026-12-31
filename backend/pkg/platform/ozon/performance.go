package ozon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type AccessToken struct {
	Value   string
	Expires time.Time
}
type Performance struct {
	BaseURL string
	HTTP    *http.Client
	mu      sync.Mutex
	tokens  map[string]AccessToken
}

func NewPerformance(base string) *Performance {
	return &Performance{BaseURL: strings.TrimRight(base, "/"), HTTP: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, tokens: map[string]AccessToken{}}
}
func (p *Performance) token(ctx context.Context, id, secret string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if token := p.tokens[id]; token.Value != "" && token.Expires.After(time.Now().Add(time.Minute)) {
		return token.Value, nil
	}
	body, _ := json.Marshal(map[string]string{"client_id": id, "client_secret": secret, "grant_type": "client_credentials"})
	req, err := http.NewRequestWithContext(ctx, "POST", p.BaseURL+"/api/client/token", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := p.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("Performance token service unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return "", &Error{Status: response.StatusCode, Message: "广告凭证无效或认证服务异常"}
	}
	var token struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&token); err != nil || token.AccessToken == "" {
		return "", fmt.Errorf("invalid Performance token response")
	}
	if token.ExpiresIn < 1 {
		token.ExpiresIn = 1800
	}
	p.tokens[id] = AccessToken{Value: token.AccessToken, Expires: time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)}
	return token.AccessToken, nil
}
func (p *Performance) Call(ctx context.Context, id, secret, method, path string, payload, result any) error {
	if !strings.HasPrefix(path, "/api/client/") || strings.Contains(path, "://") {
		return fmt.Errorf("invalid Performance endpoint")
	}
	for attempt := 0; attempt < 2; attempt++ {
		token, err := p.token(ctx, id, secret)
		if err != nil {
			return err
		}
		var body []byte
		if payload != nil {
			body, err = json.Marshal(payload)
			if err != nil {
				return err
			}
		}
		req, err := http.NewRequestWithContext(ctx, method, p.BaseURL+path, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		response, err := p.HTTP.Do(req)
		if err != nil {
			return fmt.Errorf("Performance request failed")
		}
		data, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
		response.Body.Close()
		if err != nil {
			return err
		}
		if response.StatusCode == 401 && attempt == 0 {
			p.mu.Lock()
			delete(p.tokens, id)
			p.mu.Unlock()
			continue
		}
		if response.StatusCode/100 != 2 {
			return &Error{Status: response.StatusCode, Message: "广告平台请求失败，请检查参数和店铺授权"}
		}
		if result == nil || len(data) == 0 {
			return nil
		}
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		return decoder.Decode(result)
	}
	return fmt.Errorf("Performance authorization failed")
}
