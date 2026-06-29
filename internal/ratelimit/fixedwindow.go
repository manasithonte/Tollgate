package ratelimit

import (
	"context"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// FixedWindowLimiter implements the classic counter-per-window approach:
// INCR a per-window key, set its TTL to the window length on first hit.
// Simpler than token bucket, but allows up to 2x burst at window edges.
type FixedWindowLimiter struct {
	rdb        *redis.Client
	windowSecs int
}

func NewFixedWindowLimiter(rdb *redis.Client, windowSecs int) *FixedWindowLimiter {
	return &FixedWindowLimiter{rdb: rdb, windowSecs: windowSecs}
}

func (l *FixedWindowLimiter) Allow(ctx context.Context, key string, tier Tier) (Result, error) {
	window := time.Now().Unix() / int64(l.windowSecs)
	redisKey := "ratelimit:fw:" + tier.Name + ":" + key + ":" + strconv.FormatInt(window, 10)

	count, err := l.rdb.Incr(ctx, redisKey).Result()
	if err != nil {
		return Result{}, err
	}
	if count == 1 {
		l.rdb.Expire(ctx, redisKey, time.Duration(l.windowSecs)*time.Second)
	}

	limit := int64(tier.Capacity)
	if count > limit {
		ttl, _ := l.rdb.TTL(ctx, redisKey).Result()
		return Result{Allowed: false, Remaining: 0, RetryAfter: ttl}, nil
	}

	return Result{Allowed: true, Remaining: int(limit - count)}, nil
}
