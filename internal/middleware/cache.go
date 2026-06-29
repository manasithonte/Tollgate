package middleware

import (
	"bytes"
	"log"
	"net/http"
	"strings"

	"ratelimited-gateway/internal/cache"
)

type bodyCapturingWriter struct {
	http.ResponseWriter
	statusCode int
	body       bytes.Buffer
}

func (w *bodyCapturingWriter) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *bodyCapturingWriter) Write(b []byte) (int, error) {
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

// Cache serves GET requests from Redis when present, bypassing both rate
// limiting and the backend entirely. On a miss, it forwards down the chain
// and caches a successful response for next time.
func Cache(c *cache.Cache, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			next.ServeHTTP(w, r)
			return
		}

		key := r.URL.RequestURI()
		if entry, hit, err := c.Get(r.Context(), key); err != nil {
			log.Printf("cache lookup error for %s: %v", key, err)
		} else if hit {
			for k, vals := range entry.Header {
				for _, v := range vals {
					w.Header().Add(k, v)
				}
			}
			w.Header().Set("X-Cache", "HIT")
			w.WriteHeader(entry.StatusCode)
			w.Write(entry.Body)
			return
		}

		rec := &bodyCapturingWriter{ResponseWriter: w, statusCode: http.StatusOK}
		rec.Header().Set("X-Cache", "MISS")
		next.ServeHTTP(rec, r)

		if rec.statusCode == http.StatusOK {
			header := rec.Header().Clone()
			header.Del("X-Cache")
			// CORS headers are reapplied fresh by the outer CORS middleware on
			// every response; storing them here would duplicate them on a hit.
			for k := range header {
				if strings.HasPrefix(k, "Access-Control-") {
					header.Del(k)
				}
			}
			entry := &cache.Entry{StatusCode: rec.statusCode, Header: header, Body: rec.body.Bytes()}
			if err := c.Set(r.Context(), key, entry); err != nil {
				log.Printf("cache write error for %s: %v", key, err)
			}
		}
	})
}
