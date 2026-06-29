package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port           string
	BackendURL     string
	RedisAddr      string
	Algorithm      string // "token_bucket" or "fixed_window"
	WindowSecs     int    // window length for fixed_window algorithm
	PremiumAPIKeys map[string]bool
	CacheTTLSecs   int

	FreeCapacity        int
	FreeRefillPerSec    float64
	PremiumCapacity     int
	PremiumRefillPerSec float64
}

func Load() Config {
	premiumKeys := map[string]bool{}
	for _, k := range strings.Split(os.Getenv("PREMIUM_API_KEYS"), ",") {
		k = strings.TrimSpace(k)
		if k != "" {
			premiumKeys[k] = true
		}
	}

	return Config{
		Port:           envStr("PORT", "8080"),
		BackendURL:     envStr("BACKEND_URL", "http://localhost:9000"),
		RedisAddr:      envStr("REDIS_ADDR", "localhost:6379"),
		Algorithm:      envStr("RATE_LIMIT_ALGORITHM", "token_bucket"),
		WindowSecs:     envInt("RATE_LIMIT_WINDOW_SECONDS", 60),
		PremiumAPIKeys: premiumKeys,
		CacheTTLSecs:   envInt("CACHE_TTL_SECONDS", 30),

		FreeCapacity:        envInt("FREE_TIER_CAPACITY", 5),
		FreeRefillPerSec:    envFloat("FREE_TIER_REFILL_PER_SEC", 1.0/6.0), // ~10/min
		PremiumCapacity:     envInt("PREMIUM_TIER_CAPACITY", 50),
		PremiumRefillPerSec: envFloat("PREMIUM_TIER_REFILL_PER_SEC", 5.0), // ~300/min
	}
}

func envStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envFloat(key string, def float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}
