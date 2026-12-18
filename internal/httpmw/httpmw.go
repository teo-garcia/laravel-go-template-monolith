// Package httpmw holds the template's middleware on top of Laravel's own.
package httpmw

import (
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/web"
)

// TrustHostsExceptProbes applies Laravel's TrustHosts to every route except
// the health probes. Load balancers and orchestrators probe containers by IP,
// which TrustHosts rejects with 400 outside local and testing; the probes
// build no URLs from the Host header, so skipping the check there is safe.
type TrustHostsExceptProbes struct{ middleware.TrustHosts }

// Handle skips the host check for /health and its sub-paths.
func (m TrustHostsExceptProbes) Handle(r *web.Request, next web.Next) *web.Response {
	if r.URL.Path == "/health" || strings.HasPrefix(r.URL.Path, "/health/") {
		return next(r)
	}
	return m.TrustHosts.Handle(r, next)
}

// ClientAddress returns the address the rate limit counts a request under.
// With zero hops it is the socket peer and X-Forwarded-For is ignored. With
// N hops it is the Nth entry from the right of X-Forwarded-For, which is the
// entry the outermost trusted proxy appended; entries further left come from
// the client and are never believed. It falls back to the peer when the
// header has fewer entries or the entry is not an IP address.
func ClientAddress(remoteAddr string, forwardedFor []string, hops int) string {
	peer := remoteAddr
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		peer = host
	}
	if hops < 1 {
		return peer
	}

	var chain []string
	for _, value := range forwardedFor {
		for entry := range strings.SplitSeq(value, ",") {
			chain = append(chain, strings.TrimSpace(entry))
		}
	}
	if hops > len(chain) {
		return peer
	}
	address, err := netip.ParseAddr(chain[len(chain)-hops])
	if err != nil {
		return peer
	}
	return address.Unmap().String()
}

// throttleWindow is the fixed window the rate limit counts over.
const throttleWindow = time.Minute

// Throttle limits API requests per client address, as ClientAddress resolves
// it, to Limit per minute. Each request counts in a fixed one-minute window
// held in the cache, so the budget is exact and shared across instances. It
// sets X-RateLimit-Limit and X-RateLimit-Remaining; a refused request gets
// Laravel's 429 with Retry-After. When the cache store fails (for example
// Redis is down) it logs a warning and lets the request through instead of
// failing the API.
type Throttle struct {
	Limit int
	Hops  int
}

// Handle counts the request against its client address.
func (t Throttle) Handle(r *web.Request, next web.Next) *web.Response {
	now := time.Now()
	window := now.Truncate(throttleWindow)
	address := ClientAddress(r.RemoteAddr, r.Header.Values("X-Forwarded-For"), t.Hops)
	key := "throttle:" + address + ":" + strconv.FormatInt(window.Unix(), 10)

	count, err := cache.IncrementOrAdd(r, key, 1, 2*throttleWindow)
	if err != nil {
		slog.WarnContext(r, "rate limiting unavailable; allowing request", "error", err)
		return next(r)
	}
	if count > int64(t.Limit) {
		return web.Fail(&rate.TooManyAttemptsError{Limit: t.Limit, RetryAfter: window.Add(throttleWindow).Sub(now)})
	}

	res := next(r)
	res.Header.Set("X-RateLimit-Limit", strconv.Itoa(t.Limit))
	res.Header.Set("X-RateLimit-Remaining", strconv.FormatInt(int64(t.Limit)-count, 10))
	return res
}

// RateLimitReset completes the rate-limit headers. Laravel sets
// X-RateLimit-Reset only on 429, where it is the Unix time the next attempt is
// allowed. On an allowed request the next attempt is allowed immediately, so
// the same meaning gives the current Unix time. It must run outside Throttle.
var RateLimitReset = web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res.Header.Get("X-RateLimit-Limit") != "" && res.Header.Get("X-RateLimit-Reset") == "" {
		res.Header.Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Unix(), 10))
	}
	return res
})

// SecurityHeaders adds the headers Laravel's SecurityHeaders leaves out.
// Laravel already sets X-Frame-Options and X-Content-Type-Options. HSTS stays
// deployment-owned because TLS terminates at the edge.
var SecurityHeaders = web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	set := func(key, value string) {
		if res.Header.Get(key) == "" {
			res.Header.Set(key, value)
		}
	}
	set("Referrer-Policy", "no-referrer")
	set("Cross-Origin-Opener-Policy", "same-origin")
	set("Cross-Origin-Resource-Policy", "same-origin")
	set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if r.URL.Path != "/docs" {
		set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	}
	return res
})
