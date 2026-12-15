package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	zh "go.zerohttp.dev/zerohttp/v2"

	"go.zerohttp.dev/starter/internal/models"
	"go.zerohttp.dev/starter/internal/store"
)

func TestWidgetHandlerCRUD(t *testing.T) {
	h := NewWidgetHandler(store.NewMemory())
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/widgets", nil)
	w := httptest.NewRecorder()

	created, err := h.Create(w, r, &models.WidgetCreateRequest{Name: "Cog"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID == "" || created.Name != "Cog" {
		t.Fatalf("Create = %+v, want a Cog with an ID", created)
	}

	got, err := h.Get(w, r, &models.WidgetPathRequest{ID: created.ID})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if *got != *created {
		t.Fatalf("Get = %+v, want %+v", got, created)
	}

	if _, err := h.Create(w, r, &models.WidgetCreateRequest{Name: "Sprocket"}); err != nil {
		t.Fatalf("Create second widget: %v", err)
	}

	all, err := h.List(w, r, &models.WidgetsListRequest{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(all.Widgets) != 2 {
		t.Fatalf("List returned %d widgets, want 2", len(all.Widgets))
	}

	one := 1
	limited, err := h.List(w, r, &models.WidgetsListRequest{Limit: &one})
	if err != nil {
		t.Fatalf("List with limit: %v", err)
	}
	if len(limited.Widgets) != 1 {
		t.Fatalf("List with limit returned %d widgets, want 1", len(limited.Widgets))
	}

	name := "Sprocket"
	updated, err := h.Update(w, r, &models.WidgetUpdateRequest{ID: created.ID, Name: &name})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Name != name {
		t.Fatalf("Update name = %q, want %q", updated.Name, name)
	}

	if _, err := h.Delete(w, r, &models.WidgetPathRequest{ID: created.ID}); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := h.Get(w, r, &models.WidgetPathRequest{ID: created.ID}); err == nil {
		t.Fatal("Get after Delete succeeded, want not found")
	}
}

func TestWidgetHandlerErrors(t *testing.T) {
	h := NewWidgetHandler(store.NewMemory())
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/widgets", nil)
	w := httptest.NewRecorder()

	t.Run("update without a name", func(t *testing.T) {
		_, err := h.Update(w, r, &models.WidgetUpdateRequest{ID: "missing"})
		assertProblem(t, err, http.StatusBadRequest)
	})

	t.Run("get missing widget", func(t *testing.T) {
		_, err := h.Get(w, r, &models.WidgetPathRequest{ID: "missing"})
		assertProblem(t, err, http.StatusNotFound)
	})

	t.Run("update missing widget", func(t *testing.T) {
		name := "Cog"
		_, err := h.Update(w, r, &models.WidgetUpdateRequest{ID: "missing", Name: &name})
		assertProblem(t, err, http.StatusNotFound)
	})

	t.Run("delete missing widget", func(t *testing.T) {
		_, err := h.Delete(w, r, &models.WidgetPathRequest{ID: "missing"})
		assertProblem(t, err, http.StatusNotFound)
	})
}

func TestWidgetHandlerStoreFailure(t *testing.T) {
	boom := errors.New("store unavailable")
	calls := []struct {
		name string
		call func(*WidgetHandler, http.ResponseWriter, *http.Request) error
	}{
		{
			name: "list",
			call: func(h *WidgetHandler, w http.ResponseWriter, r *http.Request) error {
				_, err := h.List(w, r, &models.WidgetsListRequest{})
				return err
			},
		},
		{
			name: "create",
			call: func(h *WidgetHandler, w http.ResponseWriter, r *http.Request) error {
				_, err := h.Create(w, r, &models.WidgetCreateRequest{Name: "Cog"})
				return err
			},
		},
		{
			name: "get",
			call: func(h *WidgetHandler, w http.ResponseWriter, r *http.Request) error {
				_, err := h.Get(w, r, &models.WidgetPathRequest{ID: "wgt_1"})
				return err
			},
		},
		{
			name: "update",
			call: func(h *WidgetHandler, w http.ResponseWriter, r *http.Request) error {
				name := "Cog"
				_, err := h.Update(w, r, &models.WidgetUpdateRequest{ID: "wgt_1", Name: &name})
				return err
			},
		},
		{
			name: "delete",
			call: func(h *WidgetHandler, w http.ResponseWriter, r *http.Request) error {
				_, err := h.Delete(w, r, &models.WidgetPathRequest{ID: "wgt_1"})
				return err
			},
		},
	}

	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			h := NewWidgetHandler(failingStore{err: boom})
			err := tc.call(h, httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/widgets", nil))
			if !errors.Is(err, boom) {
				t.Fatalf("error = %v, want %v", err, boom)
			}
		})
	}
}

func TestWidgetHandlerRegisterRoutes(t *testing.T) {
	app := zh.New()
	NewWidgetHandler(store.NewMemory()).RegisterRoutes(app)

	for _, route := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/widgets"},
		{http.MethodPost, "/api/widgets"},
		{http.MethodGet, "/api/widgets/{id}"},
		{http.MethodPatch, "/api/widgets/{id}"},
		{http.MethodDelete, "/api/widgets/{id}"},
	} {
		if _, ok := app.RouteHandler(route.method, route.path); !ok {
			t.Errorf("%s %s is not registered", route.method, route.path)
		}
	}
}

func assertProblem(t *testing.T, err error, status int) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want a %d problem detail", status)
	}
	pd := (*zh.ProblemDetail)(nil)
	if !errors.As(err, &pd) {
		t.Fatalf("error = %T, want *ProblemDetail", err)
	}
	if pd.Status != status {
		t.Fatalf("problem status = %d, want %d", pd.Status, status)
	}
}

// failingStore implements store.Store and returns err from every operation.
type failingStore struct {
	store.Store
	err error
}

func (s failingStore) ListWidgets(context.Context, int) ([]store.Widget, error) {
	return nil, s.err
}

func (s failingStore) CreateWidget(context.Context, string) (store.Widget, error) {
	return store.Widget{}, s.err
}

func (s failingStore) WidgetByID(context.Context, string) (store.Widget, error) {
	return store.Widget{}, s.err
}

func (s failingStore) UpdateWidget(context.Context, string, string) (store.Widget, error) {
	return store.Widget{}, s.err
}

func (s failingStore) DeleteWidget(context.Context, string) error {
	return s.err
}
