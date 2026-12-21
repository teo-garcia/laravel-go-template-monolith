// Package tests checks the public HTTP contract in-process, without Postgres
// or Redis. Database-backed behavior is covered by the shared backend
// conformance suite in CI.
package tests

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/bootstrap"
	"app/handlers/docs"
	"app/internal/observability"
	"app/internal/settings"
)

const requestID = "00000000-0000-4000-8000-000000000001"

func client(t *testing.T, s settings.Settings) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, bootstrap.With(s, observability.NewMetrics()), laraveltest.Env(map[string]string{
		"APP_ENV":           "testing",
		"CACHE_STORE":       "memory",
		"OTEL_SDK_DISABLED": "true",
	}))
}

func defaults(t *testing.T) settings.Settings {
	t.Helper()
	s, err := settings.Load(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func decode(t *testing.T, body string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("body is not JSON: %v\n%s", err, body)
	}
	return out
}

func TestLivenessHasNoDependencyChecksOrRateLimit(t *testing.T) {
	res := client(t, defaults(t)).GetJSON("/health/live").AssertStatus(http.StatusOK)
	res.AssertHeaderMissing("X-RateLimit-Limit")
	body := decode(t, res.Body)
	if body["status"] != "ok" || body["checks"] != nil {
		t.Fatalf("liveness = %v", body)
	}
}

func TestUnknownRouteUsesErrorEnvelope(t *testing.T) {
	res := client(t, defaults(t)).WithHeader("X-Request-Id", requestID).
		GetJSON("/__missing__").AssertStatus(http.StatusNotFound)
	body := decode(t, res.Body)
	if body["success"] != false || body["error"] != "NotFoundError" || body["path"] != "/__missing__" {
		t.Fatalf("envelope = %v", body)
	}
	if meta, _ := body["meta"].(map[string]any); meta["requestId"] != requestID {
		t.Fatalf("request id not echoed: %v", body["meta"])
	}
}

func TestValidationFailsBeforeTouchingTheDatabase(t *testing.T) {
	res := client(t, defaults(t)).PostJSON("/api/v1/tasks", map[string]any{"priority": 11}).
		AssertStatus(http.StatusUnprocessableEntity)
	res.AssertHeaderPresent("X-RateLimit-Reset")
	body := decode(t, res.Body)
	fields, _ := body["errors"].(map[string]any)
	if body["error"] != "ValidationError" || fields["title"] == nil || fields["priority"] == nil {
		t.Fatalf("validation envelope = %v", body)
	}
}

func TestRateLimitReturnsEnvelopeWithRetryAfter(t *testing.T) {
	s := defaults(t)
	s.ThrottleLimit = 1
	c := client(t, s)
	c.PostJSON("/api/v1/tasks", map[string]any{}).AssertStatus(http.StatusUnprocessableEntity)
	res := c.PostJSON("/api/v1/tasks", map[string]any{}).AssertStatus(http.StatusTooManyRequests)
	res.AssertHeaderPresent("Retry-After")
	if body := decode(t, res.Body); body["error"] != "RateLimitError" {
		t.Fatalf("429 envelope = %v", body)
	}
}

func TestOperationalRoutesFollowSettings(t *testing.T) {
	on := client(t, defaults(t))
	on.Get("/metrics").AssertStatus(http.StatusOK).AssertSee("http_requests_total")
	on.Get("/docs").AssertStatus(http.StatusOK).AssertSee("openapi.json")
	on.GetJSON("/openapi.json").AssertStatus(http.StatusOK)

	s := defaults(t)
	s.MetricsEnabled, s.DocsEnabled = false, false
	off := client(t, s)
	off.Get("/metrics").AssertStatus(http.StatusNotFound)
	off.Get("/docs").AssertStatus(http.StatusNotFound)
}

func TestCORSIsClosedUnlessOriginsAreConfigured(t *testing.T) {
	const origin = "https://app.example.com"
	closed := client(t, defaults(t)).WithHeader("Origin", origin).GetJSON("/api/v1/tasks/x")
	closed.AssertHeaderMissing("Access-Control-Allow-Origin")

	s := defaults(t)
	s.CORSOrigins = []string{origin}
	open := client(t, s).WithHeader("Origin", origin).GetJSON("/api/v1/tasks/x")
	open.AssertHeader("Access-Control-Allow-Origin", origin)
}

func TestOpenAPIDocumentsEveryTaskRouteWithEnvelopes(t *testing.T) {
	var doc struct {
		OpenAPI string                               `json:"openapi"`
		Paths   map[string]map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(docs.Document, &doc); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"/api/v1/tasks":      {"get", "post"},
		"/api/v1/tasks/{id}": {"get", "patch", "delete"},
	}
	for path, methods := range want {
		for _, method := range methods {
			if doc.Paths[path][method] == nil {
				t.Errorf("%s %s is not documented", method, path)
			}
		}
	}
	raw, _ := json.Marshal(doc.Paths["/api/v1/tasks"]["get"]["responses"])
	if !json.Valid(raw) || !strings.Contains(string(raw), "SuccessEnvelope") {
		t.Error("GET /api/v1/tasks must document the success envelope")
	}
}

func TestProductionTrustsProbesByIPButNotTheAPI(t *testing.T) {
	c := laraveltest.New(t, bootstrap.With(defaults(t), observability.NewMetrics()), laraveltest.Env(map[string]string{
		"APP_ENV":           "production",
		"APP_URL":           "https://api.example.com",
		"APP_KEY":           "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"CACHE_STORE":       "memory",
		"OTEL_SDK_DISABLED": "true",
	}))
	c.WithHeader("Host", "10.0.0.5:8000").GetJSON("/health/live").AssertStatus(http.StatusOK)
	res := c.WithHeader("Host", "attacker.example").GetJSON("/api/v1/tasks/x").AssertStatus(http.StatusBadRequest)
	if body := decode(t, res.Body); body["error"] != "BadRequestError" {
		t.Fatalf("untrusted host envelope = %v", body)
	}
}

func TestInvalidTaskBodiesAreRejectedBeforeTheDatabase(t *testing.T) {
	c := client(t, defaults(t))
	cases := []struct {
		name   string
		body   any
		status int
		field  string
	}{
		{"unknown field", map[string]any{"title": "a", "unexpected": true}, http.StatusUnprocessableEntity, "unexpected"},
		{"null character", map[string]any{"title": "a\u0000b"}, http.StatusUnprocessableEntity, "title"},
		{"null character in description", map[string]any{"title": "a", "description": "a\u0000b"}, http.StatusUnprocessableEntity, "description"},
		{"wrong type", map[string]any{"title": 123}, http.StatusUnprocessableEntity, "title"},
		{"array instead of object", []any{1}, http.StatusUnprocessableEntity, "body"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := c.PostJSON("/api/v1/tasks", tc.body).AssertStatus(tc.status)
			fields, _ := decode(t, res.Body)["errors"].(map[string]any)
			messages, _ := fields[tc.field].([]any)
			if len(messages) == 0 {
				t.Fatalf("errors = %v, want a message list under %s", fields, tc.field)
			}
		})
	}
}

func TestMalformedAndUnsupportedBodies(t *testing.T) {
	c := client(t, defaults(t))
	res := c.PostBody("/api/v1/tasks", "application/json", []byte(`{"title":`)).
		AssertStatus(http.StatusBadRequest)
	if body := decode(t, res.Body); body["error"] != "BadRequestError" {
		t.Fatalf("malformed JSON envelope = %v", body)
	}
	res = c.PostBody("/api/v1/tasks", "text/plain", []byte("title=a")).
		AssertStatus(http.StatusUnsupportedMediaType)
	if body := decode(t, res.Body); body["error"] != "UnsupportedMediaTypeError" {
		t.Fatalf("content type envelope = %v", body)
	}
}

func TestInvalidListQueriesAreValidationErrors(t *testing.T) {
	c := client(t, defaults(t))
	for _, query := range []string{"page=0", "page=abc", "pageSize=0", "pageSize=101", "status=nope", "priority=11"} {
		res := c.GetJSON("/api/v1/tasks?" + query).AssertStatus(http.StatusUnprocessableEntity)
		if body := decode(t, res.Body); body["error"] != "ValidationError" {
			t.Errorf("%s envelope = %v", query, body)
		}
	}
}

func TestMalformedTaskIDsAreNotFound(t *testing.T) {
	c := client(t, defaults(t))
	for _, id := range []string{"not-an-id", "a%00b", "00000000-0000-4000-8000-00000000000%00"} {
		c.GetJSON("/api/v1/tasks/" + id).AssertStatus(http.StatusNotFound)
		c.DeleteJSON("/api/v1/tasks/" + id).AssertStatus(http.StatusNotFound)
	}
}

func TestUnmatchedRoutesShareOneMetricLabel(t *testing.T) {
	c := client(t, defaults(t))
	c.Get("/__scan__/one").AssertStatus(http.StatusNotFound)
	c.Get("/__scan__/two").AssertStatus(http.StatusNotFound)
	res := c.Get("/metrics").AssertStatus(http.StatusOK)
	res.AssertSee(`route="unmatched",status="404"`)
	if strings.Contains(res.Body, "__scan__") {
		t.Fatal("raw paths became metric labels")
	}
}

func TestRateLimitFollowsTheClientBehindTrustedProxies(t *testing.T) {
	s := defaults(t)
	s.ThrottleLimit = 1
	s.TrustProxyHops = 1
	c := client(t, s)
	get := func(forwarded string) *webtest.Response {
		return c.WithHeader("X-Forwarded-For", forwarded).GetJSON("/api/v1/tasks/x")
	}
	get("198.51.100.1").AssertStatus(http.StatusNotFound)
	get("198.51.100.1").AssertStatus(http.StatusTooManyRequests).AssertHeaderPresent("Retry-After")
	get("203.0.113.5").AssertStatus(http.StatusNotFound)
	// A forged left-hand entry must not reset a client's limit.
	get("192.0.2.9, 198.51.100.1").AssertStatus(http.StatusTooManyRequests)
}

func TestRateLimitIgnoresForwardedForWithoutTrustedProxies(t *testing.T) {
	s := defaults(t)
	s.ThrottleLimit = 1
	c := client(t, s)
	c.WithHeader("X-Forwarded-For", "198.51.100.1").GetJSON("/api/v1/tasks/x").AssertStatus(http.StatusNotFound)
	c.WithHeader("X-Forwarded-For", "203.0.113.5").GetJSON("/api/v1/tasks/x").AssertStatus(http.StatusTooManyRequests)
}

func TestTitleOverLimitIsRejected(t *testing.T) {
	c := client(t, defaults(t))
	c.PostJSON("/api/v1/tasks", map[string]any{"title": strings.Repeat("x", 256)}).AssertStatus(http.StatusUnprocessableEntity)
}

func TestOpenAPIDescribesTheClientContract(t *testing.T) {
	var doc struct {
		Paths      map[string]any `json:"paths"`
		Components struct {
			Schemas map[string]struct {
				Required   []string                  `json:"required"`
				Properties map[string]map[string]any `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(docs.Document, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Paths["/api/v1/tasks/{id}"] == nil {
		t.Error("the task path must be /api/v1/tasks/{id}")
	}
	task := doc.Components.Schemas["Task"]
	if len(task.Properties) != 7 || len(task.Required) != 7 {
		t.Errorf("Task has %d properties and %d required; want 7 and 7", len(task.Properties), len(task.Required))
	}
	errs, _ := doc.Components.Schemas["ErrorEnvelope"].Properties["errors"]["additionalProperties"].(map[string]any)
	if errs["type"] != "array" {
		t.Errorf("errors must map each field to an array of messages, got %v", errs)
	}
}
