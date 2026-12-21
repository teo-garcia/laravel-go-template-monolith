// Package envelope renders the portfolio's JSON success and error envelopes.
// Success responses are built explicitly by handlers; every error response,
// including Laravel's own 404s, 422s, and 429s, is rewritten by Respond.
package envelope

import (
	"context"
	"errors"
	"net/http"
	"time"

	"go.laravel.com/web"
)

type startKey struct{}

// Version is the application version reported in success envelopes.
var Version = "1.0.0"

// Success is the body of every successful API response.
type Success struct {
	Success    bool        `json:"success"`
	StatusCode int         `json:"statusCode"`
	Timestamp  string      `json:"timestamp"`
	Path       string      `json:"path"`
	Method     string      `json:"method"`
	Data       any         `json:"data"`
	Meta       SuccessMeta `json:"meta"`
}

// SuccessMeta carries request metadata for successful responses.
type SuccessMeta struct {
	RequestID string `json:"requestId,omitempty"`
	Version   string `json:"version"`
	Duration  int64  `json:"duration"`
}

// Failure is the body of every error response.
type Failure struct {
	Success    bool                `json:"success"`
	StatusCode int                 `json:"statusCode"`
	Timestamp  string              `json:"timestamp"`
	Path       string              `json:"path"`
	Method     string              `json:"method"`
	Message    string              `json:"message"`
	Error      string              `json:"error"`
	Errors     map[string][]string `json:"errors,omitempty"`
	Meta       FailureMeta         `json:"meta"`
}

// FailureMeta carries request metadata for error responses.
type FailureMeta struct {
	RequestID string `json:"requestId,omitempty"`
}

// Timing records when the request started so envelopes can report duration.
var Timing = web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
	r.Request = r.Request.WithContext(context.WithValue(r.Context(), startKey{}, time.Now()))
	return next(r)
})

func elapsed(r *web.Request) time.Duration {
	if start, ok := r.Context().Value(startKey{}).(time.Time); ok {
		return time.Since(start)
	}
	return 0
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// OK wraps data in a success envelope with the given status.
func OK(r *web.Request, status int, data any) *web.Response {
	return web.JSON(Success{
		Success:    true,
		StatusCode: status,
		Timestamp:  now(),
		Path:       r.URL.Path,
		Method:     r.Method,
		Data:       data,
		Meta: SuccessMeta{
			RequestID: web.RequestID(r),
			Version:   Version,
			Duration:  elapsed(r).Milliseconds(),
		},
	}).WithStatus(status)
}

var names = map[int]string{
	http.StatusBadRequest:            "BadRequestError",
	http.StatusUnauthorized:          "UnauthorizedError",
	http.StatusForbidden:             "ForbiddenError",
	http.StatusNotFound:              "NotFoundError",
	http.StatusMethodNotAllowed:      "MethodNotAllowedError",
	http.StatusConflict:              "ConflictError",
	http.StatusRequestEntityTooLarge: "PayloadTooLargeError",
	http.StatusUnsupportedMediaType:  "UnsupportedMediaTypeError",
	http.StatusUnprocessableEntity:   "ValidationError",
	http.StatusTooManyRequests:       "RateLimitError",
	http.StatusServiceUnavailable:    "ServiceUnavailableError",
	http.StatusGatewayTimeout:        "TimeoutError",
}

// Respond rewrites any error response into the failure envelope, keeping
// headers such as Retry-After and X-RateLimit-* that the original carried.
func Respond(r *web.Request, res *web.Response, err error) *web.Response {
	status := http.StatusInternalServerError
	if res != nil && res.Status >= 400 {
		status = res.Status
	} else if err != nil {
		status = web.StatusOf(err)
	}

	name, ok := names[status]
	if !ok {
		name = "InternalServerError"
	}
	message := http.StatusText(status)
	var fields map[string][]string
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		message = "Validation failed"
		fields = make(map[string][]string, len(invalid.Fields))
		for _, field := range invalid.Fields {
			if len(field.Messages) > 0 {
				fields[field.Field] = append(fields[field.Field], field.Messages...)
			}
		}
	}

	out := web.JSON(Failure{
		Success:    false,
		StatusCode: status,
		Timestamp:  now(),
		Path:       r.URL.Path,
		Method:     r.Method,
		Message:    message,
		Error:      name,
		Errors:     fields,
		Meta:       FailureMeta{RequestID: web.RequestID(r)},
	}).WithStatus(status)

	if res != nil {
		for key, values := range res.Header {
			if key == "Content-Type" || key == "Content-Length" {
				continue
			}
			for _, value := range values {
				out = out.WithHeader(key, value)
			}
		}
	}
	return out
}
