// Package observability adds the Prometheus metrics Laravel does not ship.
package observability

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.laravel.com/web"
)

// Metrics holds the shared HTTP request metrics, named and labeled like every
// other backend so one dashboard model covers the portfolio.
type Metrics struct {
	registry *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

// NewMetrics registers the HTTP metrics plus Go runtime and process collectors.
func NewMetrics() *Metrics {
	m := &Metrics{
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total HTTP requests by method, route pattern, and status.",
		}, []string{"method", "route", "status"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration by method, route pattern, and status.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "route", "status"}),
	}
	m.registry.MustRegister(
		m.requests,
		m.duration,
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return m
}

// Handler serves the registry in the Prometheus text format.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// Route returns the bounded route label: the registered pattern, or
// "unmatched" so arbitrary paths never create new series.
func Route(r *web.Request) string {
	if uri := r.Route().URI; uri != "" && !strings.Contains(uri, "{fallback...}") {
		return uri
	}
	return "unmatched"
}

// Handle records every request after the rest of the pipeline has run.
func (m *Metrics) Handle(r *web.Request, next web.Next) *web.Response {
	start := time.Now()
	res := next(r)
	labels := prometheus.Labels{
		"method": r.Method,
		"route":  Route(r),
		"status": strconv.Itoa(res.Status),
	}
	m.requests.With(labels).Inc()
	m.duration.With(labels).Observe(time.Since(start).Seconds())
	return res
}
