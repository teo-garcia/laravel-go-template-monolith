package models

import "time"

// Task statuses accepted by the tasks table's CHECK constraint.
const (
	StatusPending    = "PENDING"
	StatusInProgress = "IN_PROGRESS"
	StatusCompleted  = "COMPLETED"
	StatusCancelled  = "CANCELLED"
)

// Statuses lists every valid status, in display order.
var Statuses = []string{StatusPending, StatusInProgress, StatusCompleted, StatusCancelled}

// Task is a unit of work. Deletes are soft: DeletedAt is set and live queries
// filter on deleted_at IS NULL, matching the other backend templates.
type Task struct {
	ID          string     `json:"id"          db:",uuid"`
	Title       string     `json:"title"`
	Description *string    `json:"description"`
	Status      string     `json:"status"`
	Priority    int        `json:"priority"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	DeletedAt   *time.Time `json:"deletedAt,omitempty"`
}
