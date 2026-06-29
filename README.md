# TollGate

A distributed rate-limiting reverse proxy in Go, backed by Redis.

## Use case

Sits in front of a backend API to enforce per-client quotas (free vs.
premium tiers) and cache repeat GETs, without baking that logic into the
backend itself. Because all counters and cached responses live in Redis
rather than in-process, any number of gateway replicas behind a load
balancer enforce one shared limit per client — not one limit per node —
which is the part that matters once you're running more than one instance
for availability or throughput. The token-bucket refill-consume-write cycle
runs atomically inside Redis (via Lua) on Redis's own clock, so concurrent
requests across nodes and node-to-node clock drift can't cause a client to
slip through with more than its allotted quota.

## Architecture

```
client -> nginx (LB, :8080) -> gateway1/2/3 (:8080 each) -> backend (:9000)
                                       |
                                       v
                                     Redis (shared state)
```

Each gateway node is identical and stateless — all rate-limit counters and
cached responses live in Redis, so any number of gateway replicas behind a
load balancer enforce one shared limit per identity, not one limit per node.

Request flow inside a gateway, outermost first:

1. **Cache** (`internal/middleware/cache.go`) — GET requests are looked up
   in Redis by path+query. A hit returns immediately, skipping both rate
   limiting and the backend. A miss falls through and caches the response
   on the way back out (if it was a 200).
2. **Rate limit** (`internal/middleware/ratelimit.go`) — resolves the
   caller's identity (`internal/identity`) and tier, then asks the
   configured `ratelimit.Limiter` if this request is allowed. Denied
   requests get `429` with a `Retry-After` header.
3. **Reverse proxy** (`internal/proxy`) — forwards anything that survives
   the above to the backend via `httputil.ReverseProxy`.

## Identity & tiers

- If the `X-API-Key` header is present, the key is the identity, and its
  tier is `premium` if it's in `PREMIUM_API_KEYS`, else `free`.
- Otherwise the client IP (`X-Forwarded-For` or `RemoteAddr`) is the
  identity, always `free` tier.

## Rate limiting algorithms

Selectable via `RATE_LIMIT_ALGORITHM`:

- **`token_bucket`** (default) — `internal/ratelimit/tokenbucket.go`. A Lua
  script run atomically in Redis does the read-refill-consume-write of a
  per-identity bucket in one round trip, using Redis's own clock (`TIME`)
  rather than the caller's, so gateway nodes with clock drift can't disagree
  about how many tokens have refilled. This is the "smooths out bursts"
  algorithm from the spec — a plain `INCR`+`EXPIRE` counter can't refill
  gradually, so it can't implement a real token bucket; the bucket's
  state has to move as one atomic unit.
- **`fixed_window`** — `internal/ratelimit/fixedwindow.go`. The literal
  `INCR` + `EXPIRE` counter-per-window approach from the spec: simpler, but
  allows up to 2x the limit in bursts that straddle a window boundary.

Tune via env vars (defaults are fast for local testing, not the 100/day
vs 10,000/day numbers from the spec — set `*_REFILL_PER_SEC` accordingly
for production-realistic daily quotas):

| Var | Default | Meaning |
|---|---|---|
| `FREE_TIER_CAPACITY` | 5 | burst size, free tier |
| `FREE_TIER_REFILL_PER_SEC` | 0.166 (~10/min) | refill rate, free tier |
| `PREMIUM_TIER_CAPACITY` | 50 | burst size, premium tier |
| `PREMIUM_TIER_REFILL_PER_SEC` | 5 (~300/min) | refill rate, premium tier |
| `RATE_LIMIT_WINDOW_SECONDS` | 60 | window length, `fixed_window` only |
| `PREMIUM_API_KEYS` | (none) | comma-separated keys treated as premium |

## Running locally (no Docker)

```sh
redis-server &                                    # needs a local redis
PORT=9000 go run ./cmd/backend &
BACKEND_URL=http://localhost:9000 PORT=8080 go run ./cmd/gateway
```

```sh
curl http://localhost:8080/anything                # 200, proxied
curl -H "X-API-Key: demo-premium-key" http://localhost:8080/x  # premium tier
```

## Running distributed (Docker Compose)

```sh
docker compose up --build -d
```

This starts Redis, the dummy backend, three gateway replicas
(`gateway1`/`gateway2`/`gateway3`), and nginx load-balancing across them on
`localhost:8080`. `nginx.conf` logs which upstream served each request
(`docker compose logs nginx`) so you can see requests round-robin across
nodes while still sharing one Redis-backed rate limit and cache.

Proving the limit is actually shared (not per-node) — fire more requests
than the free-tier capacity at *unique* paths (so caching doesn't short
circuit it) and watch them get denied as a single pool regardless of which
node handles each one:

```sh
docker compose exec redis redis-cli flushall
for i in $(seq 1 15); do
  curl -s -o /dev/null -w "%{http_code}\n" "http://localhost:8080/test-$i"
done
```

With the default compose config (`FREE_TIER_CAPACITY=10`), expect exactly
10 `200`s then `429`s, no matter how nginx distributes them.

Tear down with `docker compose down`.

## Browser test dashboard

`web/index.html` is a static, no-build-step page for poking at the gateway
from a browser instead of curl. It needs its own origin (not `file://`)
since the gateway responds with CORS headers tied to an HTTP origin:

```sh
cd web && python3 -m http.server 5500
```

Open `http://localhost:5500`, point "Gateway URL" at wherever the gateway
is running (`http://localhost:8080` for both the standalone and Compose
setups), and:

- **Send 1 request** / **Fire burst of 20** — each hits a unique path
  (toggle off to reuse one path) and logs status, tier, remaining tokens,
  and cache status. Past the free-tier capacity you'll see `429`s with
  `retry_after`.
- **Send same path twice** — first is `cache=MISS`, second is `cache=HIT`,
  proving the response came from Redis, not the backend.
- Set the **API Key** field to a value in `PREMIUM_API_KEYS` to see the
  premium tier's higher capacity instead.

The gateway's CORS middleware (`internal/middleware/cors.go`) allows any
origin and exposes the `X-RateLimit-*`/`X-Cache`/`Retry-After` headers so
the page's JS can read them.
