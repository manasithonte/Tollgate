package ratelimit

import (
	"context"
	"math"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// tokenBucketScript runs entirely inside Redis so the read-modify-write of
// tokens/timestamp is atomic across every gateway node hitting this key
// concurrently. It uses Redis's own clock (TIME) rather than a timestamp
// passed in from the caller, since gateway nodes' clocks can drift.
const tokenBucketScript = `
local key = KEYS[1]
local capacity = tonumber(ARGV[1])
local refill_per_sec = tonumber(ARGV[2])
local ttl_secs = tonumber(ARGV[3])

local time_parts = redis.call('TIME')
local now = tonumber(time_parts[1]) + (tonumber(time_parts[2]) / 1000000)

local data = redis.call('HMGET', key, 'tokens', 'ts')
local tokens = tonumber(data[1])
local ts = tonumber(data[2])

if tokens == nil then
  tokens = capacity
  ts = now
end

local elapsed = math.max(0, now - ts)
tokens = math.min(capacity, tokens + elapsed * refill_per_sec)

local allowed = 0
if tokens >= 1 then
  tokens = tokens - 1
  allowed = 1
end

redis.call('HSET', key, 'tokens', tostring(tokens), 'ts', tostring(now))
redis.call('EXPIRE', key, ttl_secs)

return {allowed, tostring(tokens)}
`

type TokenBucketLimiter struct {
	rdb    *redis.Client
	script *redis.Script
}

func NewTokenBucketLimiter(rdb *redis.Client) *TokenBucketLimiter {
	return &TokenBucketLimiter{rdb: rdb, script: redis.NewScript(tokenBucketScript)}
}

func (l *TokenBucketLimiter) Allow(ctx context.Context, key string, tier Tier) (Result, error) {
	redisKey := "ratelimit:tb:" + tier.Name + ":" + key

	ttlSecs := int(math.Ceil(float64(tier.Capacity)/tier.RefillPerSec)) + 60

	res, err := l.script.Run(ctx, l.rdb, []string{redisKey}, tier.Capacity, tier.RefillPerSec, ttlSecs).Result()
	if err != nil {
		return Result{}, err
	}

	vals := res.([]interface{})
	allowed := vals[0].(int64) == 1
	remaining, _ := strconv.ParseFloat(vals[1].(string), 64)

	var retryAfter time.Duration
	if !allowed {
		retryAfter = time.Duration(float64(time.Second) / tier.RefillPerSec)
	}

	return Result{
		Allowed:    allowed,
		Remaining:  int(remaining),
		RetryAfter: retryAfter,
	}, nil
}
