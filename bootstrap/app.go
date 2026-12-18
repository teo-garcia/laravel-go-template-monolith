// Package bootstrap assembles the Laravel application as an API-only service.
package bootstrap

import (
	"net/url"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/database/migrations"
	"app/internal/envelope"
	"app/internal/httpmw"
	"app/internal/observability"
	"app/internal/settings"
	"app/routes"
)

// Options builds the application from validated settings.
func Options() laravel.Options {
	return With(settings.MustLoad(), observability.NewMetrics())
}

// With builds the application from explicit settings, for tests.
func With(s settings.Settings, metrics *observability.Metrics) laravel.Options {
	envelope.Version = s.Version

	return laravel.Options{
		Routes: laravel.Routes{
			API:       routes.API,
			APIPrefix: "/api/v1",
			Bare:      routes.Bare(s, metrics),
		},
		Configure: func(cfg *config.Config, _ *config.Env) {
			// Fail fast when a dependency is down instead of hanging a request.
			cfg.Database.URL = withDefaults(cfg.Database.URL, map[string]string{"connect_timeout": "3"})
			for name, connection := range cfg.Redis.Connections {
				connection.URL = withDefaults(connection.URL, map[string]string{
					"dial_timeout": "1s", "read_timeout": "1s", "write_timeout": "1s", "max_retries": "0",
				})
				cfg.Redis.Connections[name] = connection
			}
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			// API-only: no cookies, sessions, or CSRF.
			m.Web = web.Stack{}

			if len(s.CORSOrigins) == 0 {
				// Laravel's empty origin list means every origin; the template's
				// empty CORS_ORIGINS means none, so drop CORS headers entirely.
				m.Remove(middleware.HandleCORS{})
			} else {
				m.Replace(middleware.HandleCORS{AllowedOrigins: s.CORSOrigins})
			}

			if s.TrustProxyHops > 0 {
				// Keep X-Forwarded-For so httpmw.Throttle can count hops itself.
				m.Proxies = []string{"*"}
			}

			m.Global.Remove(middleware.TrustHosts{})
			m.Global.Prepend(metrics, envelope.Timing, httpmw.TrustHostsExceptProbes{})
			m.Global.Append(httpmw.SecurityHeaders)
			m.API.Append(httpmw.RateLimitReset, httpmw.Throttle{Limit: s.ThrottleLimit, Hops: s.TrustProxyHops})
		},
		Errors: web.Errors{Respond: envelope.Respond},

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
	}
}

// withDefaults adds query parameters the URL does not already set. A URL that
// does not parse, or an empty one, is returned unchanged.
func withDefaults(raw string, defaults map[string]string) string {
	u, err := url.Parse(raw)
	if raw == "" || err != nil {
		return raw
	}
	query := u.Query()
	for key, value := range defaults {
		if !query.Has(key) {
			query.Set(key, value)
		}
	}
	u.RawQuery = query.Encode()
	return u.String()
}
