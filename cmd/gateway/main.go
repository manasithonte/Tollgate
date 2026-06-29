package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	"ratelimited-gateway/internal/cache"
	"ratelimited-gateway/internal/config"
	"ratelimited-gateway/internal/middleware"
	"ratelimited-gateway/internal/proxy"
	"ratelimited-gateway/internal/ratelimit"
)

func main() {
	cfg := config.Load()

	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		log.Fatalf("failed to connect to redis at %s: %v", cfg.RedisAddr, err)
	}
	log.Printf("connected to redis at %s", cfg.RedisAddr)

	tiers := map[string]ratelimit.Tier{
		"free":    {Name: "free", Capacity: cfg.FreeCapacity, RefillPerSec: cfg.FreeRefillPerSec},
		"premium": {Name: "premium", Capacity: cfg.PremiumCapacity, RefillPerSec: cfg.PremiumRefillPerSec},
	}

	var limiter ratelimit.Limiter
	switch cfg.Algorithm {
	case "fixed_window":
		limiter = ratelimit.NewFixedWindowLimiter(rdb, cfg.WindowSecs)
	default:
		limiter = ratelimit.NewTokenBucketLimiter(rdb)
	}
	log.Printf("rate limit algorithm: %s", cfg.Algorithm)

	rp, err := proxy.New(cfg.BackendURL)
	if err != nil {
		log.Fatalf("failed to create proxy: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})
	mux.Handle("/", rp)

	respCache := cache.New(rdb, time.Duration(cfg.CacheTTLSecs)*time.Second)

	handler := middleware.RateLimit(cfg, limiter, tiers, mux)
	handler = middleware.Cache(respCache, handler)
	handler = middleware.CORS(handler)

	log.Printf("gateway listening on :%s, forwarding to %s", cfg.Port, cfg.BackendURL)
	if err := http.ListenAndServe(":"+cfg.Port, handler); err != nil {
		log.Fatal(err)
	}
}
