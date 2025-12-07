// Package auth provides token-based authentication and per-token rate limiting.
package auth

import (
	"context"
	"strings"
	"sync"

	"golang.org/x/time/rate"
)

type tokenContextKey struct{}

type Manager struct {
	tokens      map[string]struct{}
	limiters    map[string]*rate.Limiter
	mu          sync.Mutex
	ratePerSec  float64
	burstSize   int
}

func NewManager(tokens []string, ratePerSec float64, burstSize int) *Manager {
	if len(tokens) == 0 {
		return nil
	}

	tokenSet := make(map[string]struct{}, len(tokens))
	for _, t := range tokens {
		t = strings.TrimSpace(t)
		if t != "" {
			tokenSet[t] = struct{}{}
		}
	}

	if len(tokenSet) == 0 {
		return nil
	}

	return &Manager{
		tokens:     tokenSet,
		limiters:   make(map[string]*rate.Limiter),
		ratePerSec: ratePerSec,
		burstSize:  burstSize,
	}
}

func (m *Manager) ValidateToken(token string) bool {
	_, ok := m.tokens[token]
	return ok
}

func (m *Manager) Allow(token string) bool {
	m.mu.Lock()
	limiter, ok := m.limiters[token]
	if !ok {
		limiter = rate.NewLimiter(rate.Limit(m.ratePerSec), m.burstSize)
		m.limiters[token] = limiter
	}
	m.mu.Unlock()

	return limiter.Allow()
}

func WithToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, tokenContextKey{}, token)
}

func TokenFromContext(ctx context.Context) (string, bool) {
	token, ok := ctx.Value(tokenContextKey{}).(string)
	return token, ok
}
