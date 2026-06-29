package ratelimit

import (
	"context"
	"time"
)

// Tier describes the limits applied to a single identity.
type Tier struct {
	Name         string
	Capacity     int     // max burst size (tokens or requests per window)
	RefillPerSec float64 // tokens added per second (token bucket only)
}

// Result is the outcome of a single Allow() check.
type Result struct {
	Allowed    bool
	Remaining  int
	RetryAfter time.Duration
}

// Limiter decides whether a request from a given key, under a given tier,
// is allowed to proceed. Implementations must be safe for concurrent use
// across distributed gateway nodes sharing the same Redis backend.
type Limiter interface {
	Allow(ctx context.Context, key string, tier Tier) (Result, error)
}
