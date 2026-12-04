// Package bootstrap assembles the Laravel application as an API-only service.
package bootstrap

import (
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

			m.Global.Remove(middleware.TrustHosts{})
			m.Global.Prepend(metrics, envelope.Timing, httpmw.TrustHostsExceptProbes{})
			m.Global.Append(httpmw.SecurityHeaders)
			m.API.Append(httpmw.RateLimitReset, middleware.ThrottlePerMinute(s.ThrottleLimit))
		},
		Errors: web.Errors{Respond: envelope.Respond},

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
	}
}
