package middleware

import (
	"fmt"
	"log"
	"net/http"

	"ratelimited-gateway/internal/config"
	"ratelimited-gateway/internal/identity"
	"ratelimited-gateway/internal/ratelimit"
)

func RateLimit(cfg config.Config, limiter ratelimit.Limiter, tiers map[string]ratelimit.Tier, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := identity.Extract(r, cfg.PremiumAPIKeys)
		tier := tiers[id.Tier]

		result, err := limiter.Allow(r.Context(), id.Key, tier)
		if err != nil {
			log.Printf("rate limiter error for %s: %v", id.Key, err)
			next.ServeHTTP(w, r) // fail open: don't take backend down because Redis hiccuped
			return
		}

		w.Header().Set("X-RateLimit-Tier", tier.Name)
		w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%d", result.Remaining))

		if !result.Allowed {
			w.Header().Set("Retry-After", fmt.Sprintf("%.0f", result.RetryAfter.Seconds()))
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte("429 Too Many Requests\n"))
			return
		}

		next.ServeHTTP(w, r)
	})
}
