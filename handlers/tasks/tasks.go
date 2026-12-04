// Package tasks serves the versioned tasks API under /api/v1/tasks.
package tasks

import (
	"net/http"
	"strconv"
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
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.Description, rule.Max(2000)),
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
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.Description, rule.Max(2000)),
		rule.Field(&f.Status, rule.Required, rule.In(models.Statuses...)),
		rule.Field(&f.Priority, rule.Required, rule.Between(0, 10)),
	)
}

func live() *model.Builder[models.Task] {
	return model.Query[models.Task]().WhereNull("deleted_at")
}

func queryInt(r *web.Request, name string, fallback int) int {
	value, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || value < 1 {
		return fallback
	}
	return value
}

// List handles GET /api/v1/tasks with status, priority, and page filters.
func List(r *web.Request) *web.Response {
	page := queryInt(r, "page", defaultPage)
	size := min(queryInt(r, "pageSize", defaultPageSize), maxPageSize)

	query := live()
	if status := r.URL.Query().Get("status"); status != "" {
		query = query.WhereEq("status", status)
	}
	if raw := r.URL.Query().Get("priority"); raw != "" {
		priority, err := strconv.Atoi(raw)
		if err != nil {
			return web.Fail(&web.InputError{Fields: validation.Errors{
				{Field: "priority", Messages: []string{"The priority field must be an integer."}},
			}})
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

// Show handles GET /api/v1/tasks/{task}.
func Show(r *web.Request) *web.Response {
	task, err := live().Find(r, r.PathValue("task"))
	if err != nil {
		return web.Fail(err)
	}
	return envelope.OK(r, http.StatusOK, task)
}

// Store handles POST /api/v1/tasks.
func Store(r *web.Request) *web.Response {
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

// Patch handles PATCH /api/v1/tasks/{task}.
func Patch(r *web.Request) *web.Response {
	task, err := live().Find(r, r.PathValue("task"))
	if err != nil {
		return web.Fail(err)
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

// Destroy handles DELETE /api/v1/tasks/{task} as a soft delete.
func Destroy(r *web.Request) *web.Response {
	task, err := live().Find(r, r.PathValue("task"))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &task, db.Values{"deleted_at": time.Now().UTC()}); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
