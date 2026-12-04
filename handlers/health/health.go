// Package health serves /health, /health/ready, and /health/live. These are
// bare routes: no API middleware, so no rate-limit headers and no envelope.
package health

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/redis"
	"go.laravel.com/web"

	"app/internal/envelope"
)

const probeTimeout = 2 * time.Second

// Report is the readiness payload shared by every backend template.
type Report struct {
	Status    string            `json:"status"`
	Timestamp string            `json:"timestamp"`
	Version   string            `json:"version"`
	Checks    map[string]string `json:"checks,omitempty"`
}

// Probe reports whether one dependency answers within probeTimeout.
type Probe func(ctx context.Context) error

// Probes are the readiness dependencies; tests replace them.
var Probes = map[string]Probe{
	"database": func(ctx context.Context) error {
		return db.From(ctx).Pool().PingContext(ctx)
	},
	"redis": func(ctx context.Context) (err error) {
		// redis.From panics when no default connection is configured.
		defer func() {
			if recovered := recover(); recovered != nil {
				err = fmt.Errorf("redis unavailable: %v", recovered)
			}
		}()
		return redis.From(ctx).Ping(ctx).Err()
	},
}

// Evaluate runs every probe. The database is required (down without it);
// Redis only degrades the service.
func Evaluate(ctx context.Context, probes map[string]Probe) Report {
	report := Report{
		Status:    "ok",
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Version:   envelope.Version,
		Checks:    map[string]string{},
	}
	for name, probe := range probes {
		probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
		err := probe(probeCtx)
		cancel()
		if err == nil {
			report.Checks[name] = "up"
			continue
		}
		report.Checks[name] = "down"
		if name == "database" {
			report.Status = "down"
		} else if report.Status == "ok" {
			report.Status = "degraded"
		}
	}
	return report
}

// Ready serves /health and /health/ready: 200 when ok, otherwise 503.
func Ready(r *web.Request) *web.Response {
	report := Evaluate(r, Probes)
	status := http.StatusOK
	if report.Status != "ok" {
		status = http.StatusServiceUnavailable
	}
	return web.JSON(report).WithStatus(status)
}

// Live serves /health/live without touching dependencies.
func Live(*web.Request) *web.Response {
	return web.JSON(Report{
		Status:    "ok",
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Version:   envelope.Version,
	})
}
