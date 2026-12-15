package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWidgetLifecycle(t *testing.T) {
	s := NewMemory()
	ctx := context.Background()

	created, err := s.CreateWidget(ctx, "first")
	if err != nil {
		t.Fatalf("CreateWidget: %v", err)
	}
	if created.ID == "" || created.Name != "first" {
		t.Fatalf("created = %+v", created)
	}

	got, err := s.WidgetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("WidgetByID: %v", err)
	}
	if got != created {
		t.Errorf("WidgetByID = %+v, want %+v", got, created)
	}

	updated, err := s.UpdateWidget(ctx, created.ID, "second")
	if err != nil {
		t.Fatalf("UpdateWidget: %v", err)
	}
	if updated.Name != "second" || !updated.UpdatedAt.After(created.UpdatedAt) {
		t.Errorf("updated = %+v", updated)
	}

	if err := s.DeleteWidget(ctx, created.ID); err != nil {
		t.Fatalf("DeleteWidget: %v", err)
	}
	if _, err := s.WidgetByID(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("WidgetByID after delete = %v, want ErrNotFound", err)
	}
	if err := s.DeleteWidget(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteWidget missing = %v, want ErrNotFound", err)
	}
	if _, err := s.UpdateWidget(ctx, "missing", "name"); !errors.Is(err, ErrNotFound) {
		t.Errorf("UpdateWidget missing = %v, want ErrNotFound", err)
	}
}

func TestListWidgetsOrderAndLimit(t *testing.T) {
	s := NewMemory()
	ctx := context.Background()

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tick := 0
	s.now = func() time.Time {
		tick++
		return base.Add(time.Duration(tick) * time.Second)
	}

	first, _ := s.CreateWidget(ctx, "first")
	second, _ := s.CreateWidget(ctx, "second")
	third, _ := s.CreateWidget(ctx, "third")

	all, err := s.ListWidgets(ctx, 0)
	if err != nil {
		t.Fatalf("ListWidgets: %v", err)
	}
	if len(all) != 3 || all[0].ID != third.ID || all[1].ID != second.ID || all[2].ID != first.ID {
		t.Errorf("ListWidgets order = %+v, want newest first", all)
	}

	limited, err := s.ListWidgets(ctx, 2)
	if err != nil {
		t.Fatalf("ListWidgets limit: %v", err)
	}
	if len(limited) != 2 || limited[0].ID != third.ID || limited[1].ID != second.ID {
		t.Errorf("ListWidgets limit = %+v", limited)
	}
}

func TestPing(t *testing.T) {
	if err := NewMemory().Ping(context.Background()); err != nil {
		t.Errorf("Ping: %v", err)
	}
}
