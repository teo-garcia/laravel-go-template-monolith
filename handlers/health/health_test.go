package health

import (
	"context"
	"errors"
	"testing"
)

func probe(err error) Probe { return func(context.Context) error { return err } }

func TestEvaluate(t *testing.T) {
	down := errors.New("down")
	cases := []struct {
		name            string
		database, redis error
		want            string
	}{
		{"all up", nil, nil, "ok"},
		{"redis down degrades", nil, down, "degraded"},
		{"database down degrades", down, nil, "degraded"},
		{"both down is down", down, down, "down"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := Evaluate(t.Context(), map[string]Probe{
				"database": probe(tc.database),
				"redis":    probe(tc.redis),
			})
			if report.Status != tc.want {
				t.Fatalf("status = %s, want %s (checks %v)", report.Status, tc.want, report.Checks)
			}
		})
	}
}

func TestProbeTimesOut(t *testing.T) {
	report := Evaluate(t.Context(), map[string]Probe{
		"database": func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() },
	})
	if report.Checks["database"] != "down" {
		t.Fatalf("hung probe reported %v", report.Checks)
	}
}
