// Package tasks serves the versioned tasks API under /api/v1/tasks.
package tasks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"mime"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/envelope"
	"app/models"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100
)

// Page is the paginated list payload inside the success envelope.
type Page struct {
	Data []models.Task `json:"data"`
	Meta PageMeta      `json:"meta"`
}

// PageMeta describes one page of results.
type PageMeta struct {
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
}

// Create is the POST body.
type Create struct {
	Title       string  `json:"title"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
	Priority    *int    `json:"priority"`
}

// Rules validates a new task.
func (f *Create) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(255), noNull),
		rule.Field(&f.Description, rule.Max(2000), noNull),
		rule.Field(&f.Status, rule.In(models.Statuses...)),
		rule.Field(&f.Priority, rule.Between(0, 10)),
	)
}

// Update is the PATCH body; fields the request leaves out keep their value.
type Update struct {
	Title       validation.Sometimes[string]  `json:"title"`
	Description validation.Sometimes[*string] `json:"description"`
	Status      validation.Sometimes[string]  `json:"status"`
	Priority    validation.Sometimes[int]     `json:"priority"`
}

// Rules validates a partial update.
func (f *Update) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(255), noNull),
		rule.Field(&f.Description, rule.Max(2000), noNull),
		rule.Field(&f.Status, rule.Required, rule.In(models.Statuses...)),
		rule.Field(&f.Priority, rule.Required, rule.Between(0, 10)),
	)
}

// noNull rejects the NUL character, which Postgres text columns cannot store.
var noNull = rule.NotRegex(`\x00`).Message("The :attribute field must not contain null characters.")

func live() *model.Builder[models.Task] {
	return model.Query[models.Task]().WhereNull("deleted_at")
}

// find loads the live task named by the route. An id that is not a UUID can
// match nothing, and Postgres rejects some of them (such as one holding a NUL
// character) with a server error, so those are 404 without a query.
func find(r *web.Request) (models.Task, error) {
	id := r.PathValue("id")
	if !uuidShape.MatchString(id) {
		return models.Task{}, &web.Error{Status: http.StatusNotFound}
	}
	return live().Find(r, id)
}

var uuidShape = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// invalid builds the 422 response for one bad input field.
func invalid(field, message string) *web.Response {
	return web.Fail(&web.InputError{Fields: validation.Errors{{Field: field, Messages: []string{message}}}})
}

// queryInt reads an optional integer query parameter within [low, high].
func queryInt(r *web.Request, name string, fallback, low, high int) (int, *web.Response) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < low || value > high {
		return 0, invalid(name, fmt.Sprintf("The %s field must be an integer between %d and %d.", name, low, high))
	}
	return value, nil
}

// List handles GET /api/v1/tasks with status, priority, and page filters.
func List(r *web.Request) *web.Response {
	page, res := queryInt(r, "page", defaultPage, 1, math.MaxInt32)
	if res != nil {
		return res
	}
	size, res := queryInt(r, "pageSize", defaultPageSize, 1, maxPageSize)
	if res != nil {
		return res
	}

	query := live()
	if status := r.URL.Query().Get("status"); status != "" {
		if !slices.Contains(models.Statuses, status) {
			return invalid("status", "The selected status is invalid.")
		}
		query = query.WhereEq("status", status)
	}
	if r.URL.Query().Get("priority") != "" {
		priority, res := queryInt(r, "priority", 0, 0, 10)
		if res != nil {
			return res
		}
		query = query.WhereEq("priority", priority)
	}

	total, err := query.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	items, err := query.OrderByDesc("created_at").Limit(size).Offset((page - 1) * size).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	if items == nil {
		items = []models.Task{}
	}

	return envelope.OK(r, http.StatusOK, Page{
		Data: items,
		Meta: PageMeta{Total: total, Page: page, PageSize: size},
	})
}

// checkBody rejects bodies the API does not accept before validation: a
// non-JSON content type (415) or a JSON body that is not an object or has fields the
// form does not declare (422). Malformed JSON and wrong types are left to Validate.
func checkBody[T any](r *web.Request) *web.Response {
	if r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	if mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mediaType != "application/json" && !strings.HasSuffix(mediaType, "+json") {
		return web.Abort(http.StatusUnsupportedMediaType)
	}
	sent, err := r.JSON[map[string]json.RawMessage]()
	if err != nil {
		// Valid JSON that is not an object (an array, a number) belongs to
		// "body"; anything else is malformed JSON, which Validate reports.
		if whole, wholeErr := r.JSON[json.RawMessage](); wholeErr == nil && !bytes.HasPrefix(bytes.TrimSpace(whole), []byte("{")) {
			return invalid("body", "The body must be a JSON object.")
		}
		return nil
	}
	known := map[string]bool{}
	for field := range reflect.TypeFor[T]().Fields() {
		known[strings.Split(field.Tag.Get("json"), ",")[0]] = true
	}
	for _, field := range slices.Sorted(maps.Keys(sent)) {
		if !known[field] {
			return invalid(field, fmt.Sprintf("The %s field is not allowed.", field))
		}
	}
	return nil
}

// Show handles GET /api/v1/tasks/{id}.
func Show(r *web.Request) *web.Response {
	task, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	return envelope.OK(r, http.StatusOK, task)
}

// Store handles POST /api/v1/tasks.
func Store(r *web.Request) *web.Response {
	if res := checkBody[Create](r); res != nil {
		return res
	}
	form, err := r.Validate[Create]()
	if err != nil {
		return web.Fail(err)
	}

	task := models.Task{Title: form.Title, Description: form.Description, Status: models.StatusPending}
	if form.Status != nil {
		task.Status = *form.Status
	}
	if form.Priority != nil {
		task.Priority = *form.Priority
	}
	if err := model.Create(r, &task); err != nil {
		return web.Fail(err)
	}
	return envelope.OK(r, http.StatusCreated, task)
}

// Patch handles PATCH /api/v1/tasks/{id}.
func Patch(r *web.Request) *web.Response {
	task, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if res := checkBody[Update](r); res != nil {
		return res
	}
	form, err := r.Validate[Update]()
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &task, db.Values{
		"title":       form.Title,
		"description": form.Description,
		"status":      form.Status,
		"priority":    form.Priority,
	}); err != nil {
		return web.Fail(err)
	}
	return envelope.OK(r, http.StatusOK, task)
}

// Destroy handles DELETE /api/v1/tasks/{id} as a soft delete.
func Destroy(r *web.Request) *web.Response {
	task, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &task, db.Values{"deleted_at": time.Now().UTC()}); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
