// Package migrations lists the schema migrations. They run only through the
// explicit `migrate` command (a deploy step), never on application startup.
package migrations

import (
	"context"

	"go.laravel.com/db"
)

// All is the ordered migration list Laravel records in its migrations table.
var All = []db.Migration{
	{Name: "2026_12_04_000001_create_tasks_table", Run: createTasksTable},
	{Name: "2026_12_18_000001_widen_task_title", Run: widenTaskTitle},
}

// widenTaskTitle lets titles run to 255 characters, as in the other templates.
func widenTaskTitle(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE tasks ALTER COLUMN title TYPE VARCHAR(255)`)
	return err
}

// createTasksTable mirrors the tasks schema shared by every backend template
// (Prisma, Alembic, Flyway, golang-migrate) so the public contract matches.
func createTasksTable(ctx context.Context) error {
	_, err := db.Exec(ctx, `
CREATE TABLE IF NOT EXISTS tasks (
    id          VARCHAR(64) PRIMARY KEY,
    title       VARCHAR(200) NOT NULL,
    description TEXT,
    status      VARCHAR(20) NOT NULL DEFAULT 'PENDING'
                CHECK (status IN ('PENDING', 'IN_PROGRESS', 'COMPLETED', 'CANCELLED')),
    priority    INT NOT NULL DEFAULT 0 CHECK (priority >= 0 AND priority <= 10),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks (status);
CREATE INDEX IF NOT EXISTS idx_tasks_priority ON tasks (priority);
CREATE INDEX IF NOT EXISTS idx_tasks_live ON tasks (deleted_at) WHERE deleted_at IS NULL;
`)
	return err
}
