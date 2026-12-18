package models

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestTaskTimestampsAreUTC(t *testing.T) {
	zone := time.FixedZone("EST", -5*3600)
	at := time.Date(2026, 12, 18, 12, 0, 0, 0, zone)
	raw, err := json.Marshal(Task{CreatedAt: at, UpdatedAt: at})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"createdAt":"2026-12-18T17:00:00Z"`) || !strings.Contains(string(raw), `"updatedAt":"2026-12-18T17:00:00Z"`) {
		t.Fatalf("task JSON = %s", raw)
	}
}
