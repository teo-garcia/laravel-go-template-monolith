// Package httpmw holds the template's middleware on top of Laravel's own.
package httpmw

import (
	"strconv"
	"strings"
	"time"

	"go.laravel.com/middleware"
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

// RateLimitReset completes Laravel's Throttle headers. Laravel sets
// X-RateLimit-Limit and X-RateLimit-Remaining on every response but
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
