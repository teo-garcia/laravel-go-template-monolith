// Package routes registers the HTTP surface.
package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/docs"
	"app/handlers/health"
	"app/handlers/tasks"
	"app/internal/observability"
	"app/internal/settings"
)

// API registers the versioned routes under Routes.APIPrefix (/api/v1). They
// run with the API middleware stack, which rate-limits them.
func API(route *routing.Router, _ *config.Config) {
	route.Get("/tasks", tasks.List)
	route.Post("/tasks", tasks.Store)
	route.Get("/tasks/{task}", tasks.Show)
	route.Patch("/tasks/{task}", tasks.Patch)
	route.Delete("/tasks/{task}", tasks.Destroy)
}

// Bare returns the operational routes. They skip the web and API stacks, so
// health, metrics, and docs carry no rate-limit headers and no envelope.
func Bare(s settings.Settings, metrics *observability.Metrics) func(*routing.Router, *config.Config) {
	return func(route *routing.Router, _ *config.Config) {
		route.Get("/health", health.Ready)
		route.Get("/health/ready", health.Ready)
		route.Get("/health/live", health.Live)

		if s.MetricsEnabled {
			route.Handle("GET /metrics", metrics.Handler())
		}
		if s.DocsEnabled {
			route.Get("/openapi.json", docs.OpenAPI)
			route.Get("/docs", docs.Page)
		}

		route.Fallback(func(*web.Request) *web.Response {
			return web.Abort(404)
		})
	}
}
