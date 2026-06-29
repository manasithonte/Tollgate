package identity

import (
	"net"
	"net/http"
	"strings"
)

const apiKeyHeader = "X-API-Key"

type Identity struct {
	Key  string // unique redis-key-safe identifier, e.g. "apikey:abc" or "ip:1.2.3.4"
	Tier string // "free" or "premium"
}

func Extract(r *http.Request, premiumKeys map[string]bool) Identity {
	if apiKey := r.Header.Get(apiKeyHeader); apiKey != "" {
		tier := "free"
		if premiumKeys[apiKey] {
			tier = "premium"
		}
		return Identity{Key: "apikey:" + apiKey, Tier: tier}
	}
	return Identity{Key: "ip:" + clientIP(r), Tier: "free"}
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
