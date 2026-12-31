package httpapi

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"ozon-erp/backend/pkg/apperr"
)

type rateWindow struct {
	Start time.Time
	Count int
}
type Limiter struct {
	redis   *redis.Client
	local   bool
	mu      sync.Mutex
	windows map[string]rateWindow
}

func NewLimiter(client *redis.Client, local bool) *Limiter {
	return &Limiter{redis: client, local: local, windows: map[string]rateWindow{}}
}
func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) error {
	if l.redis != nil {
		count, err := l.redis.Eval(ctx, `local n=redis.call('INCR',KEYS[1]); if n==1 then redis.call('PEXPIRE',KEYS[1],ARGV[1]) end; return n`, []string{"erp:ratelimit:" + key}, window.Milliseconds()).Int()
		if err == nil {
			if count > limit {
				return apperr.New(429, "RATE_LIMIT", "请求过于频繁，请稍后再试")
			}
			return nil
		}
		if !l.local {
			return apperr.New(503, "RATE_LIMIT_UNAVAILABLE", "限流服务暂不可用")
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	value := l.windows[key]
	if now.Sub(value.Start) >= window {
		value = rateWindow{Start: now}
	}
	value.Count++
	l.windows[key] = value
	if len(l.windows) > 10000 {
		for k, w := range l.windows {
			if now.Sub(w.Start) > 24*time.Hour {
				delete(l.windows, k)
			}
		}
	}
	if value.Count > limit {
		return apperr.New(429, "RATE_LIMIT", "请求过于频繁，请稍后再试")
	}
	return nil
}
