// Package settings reads the template's own environment variables. Laravel
// validates its own settings; these are checked at startup by Load, which
// fails the boot with every problem at once instead of falling back silently.
package settings

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Settings are the portfolio-contract knobs that Laravel itself does not own.
type Settings struct {
	// Version is reported in health payloads and success envelopes.
	Version string
	// ThrottleLimit is the API request budget per client per minute.
	ThrottleLimit int
	// MetricsEnabled exposes /metrics.
	MetricsEnabled bool
	// DocsEnabled exposes /docs and /openapi.json.
	DocsEnabled bool
	// TrustProxyHops is how many reverse proxies sit in front of the app. Zero
	// keys the rate limit on the socket peer and ignores X-Forwarded-For.
	TrustProxyHops int
	// CORSOrigins lists allowed browser origins for the API; empty denies all.
	CORSOrigins []string
}

// Load reads settings through lookup (os.LookupEnv in production).
func Load(lookup func(string) (string, bool)) (Settings, error) {
	var problems []error

	get := func(name, fallback string) string {
		if value, ok := lookup(name); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
		return fallback
	}
	boolean := func(name string, fallback bool) bool {
		raw := get(name, strconv.FormatBool(fallback))
		value, err := strconv.ParseBool(raw)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s must be true or false, got %q", name, raw))
		}
		return value
	}

	s := Settings{
		Version:        get("APP_VERSION", "1.0.0"),
		MetricsEnabled: boolean("METRICS_ENABLED", true),
		DocsEnabled:    boolean("DOCS_ENABLED", true),
	}

	rawLimit := get("THROTTLE_LIMIT", "100")
	limit, err := strconv.Atoi(rawLimit)
	if err != nil || limit < 1 {
		problems = append(problems, fmt.Errorf("THROTTLE_LIMIT must be a positive integer, got %q", rawLimit))
	}
	s.ThrottleLimit = limit

	rawHops := get("TRUST_PROXY_HOPS", "0")
	hops, err := strconv.Atoi(rawHops)
	if err != nil || hops < 0 {
		problems = append(problems, fmt.Errorf("TRUST_PROXY_HOPS must be a non-negative integer, got %q", rawHops))
	}
	s.TrustProxyHops = hops

	for _, origin := range strings.Split(get("CORS_ORIGINS", ""), ",") {
		origin = strings.TrimSpace(origin)
		if origin == "" {
			continue
		}
		parsed, err := url.Parse(origin)
		if origin != "*" && (err != nil || parsed.Scheme == "" || parsed.Host == "") {
			problems = append(problems, fmt.Errorf("CORS_ORIGINS entry %q must be an origin such as https://example.com", origin))
			continue
		}
		s.CORSOrigins = append(s.CORSOrigins, origin)
	}

	return s, errors.Join(problems...)
}

// MustLoad loads settings from the process environment or panics with every
// invalid value, so a misconfigured deployment never starts.
func MustLoad() Settings {
	s, err := Load(os.LookupEnv)
	if err != nil {
		panic(fmt.Errorf("invalid environment: %w", err))
	}
	return s
}
