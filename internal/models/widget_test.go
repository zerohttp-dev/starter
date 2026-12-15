package models

import (
	"encoding/json"
	"testing"
	"time"

	"go.zerohttp.dev/starter/internal/store"
)

func TestWidgetFromStore(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	updated := created.Add(time.Hour)
	stored := store.Widget{
		ID:        "wgt_1",
		Name:      "Cog",
		CreatedAt: created,
		UpdatedAt: updated,
	}

	got := WidgetFromStore(stored)
	if got.ID != stored.ID || got.Name != stored.Name {
		t.Fatalf("WidgetFromStore identity = %+v, want ID %q and name %q", got, stored.ID, stored.Name)
	}
	if !got.CreatedAt.Equal(created) || !got.UpdatedAt.Equal(updated) {
		t.Fatalf("WidgetFromStore timestamps = %v/%v, want %v/%v", got.CreatedAt, got.UpdatedAt, created, updated)
	}
}

func TestWidgetResponse(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	updated := created.Add(time.Hour)
	model := Widget{
		ID:        "wgt_1",
		Name:      "Cog",
		CreatedAt: created,
		UpdatedAt: updated,
	}

	resp := model.Response()
	if resp != WidgetResponse(model) {
		t.Fatalf("Response() = %+v, want %+v", resp, WidgetResponse(model))
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}

	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	for _, key := range []string{"id", "name", "created_at", "updated_at"} {
		if _, ok := body[key]; !ok {
			t.Errorf("JSON body is missing %q: %s", key, raw)
		}
	}
	if _, ok := body["CreatedAt"]; ok {
		t.Errorf("JSON body uses Go field names: %s", raw)
	}
}
