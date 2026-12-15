package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	zh "go.zerohttp.dev/zerohttp/v2"
	"go.zerohttp.dev/zerohttp/v2/zhtest"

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

func TestWidgetHandlerHTTPLifecycle(t *testing.T) {
	h := newWidgetTestServer(store.NewMemory())

	w := serveJSON(t, h, http.MethodPost, "/api/widgets", map[string]string{"name": "first"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", w.Code, w.Body.String())
	}

	var created models.WidgetResponse
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.ID == "" || created.Name != "first" {
		t.Fatalf("created = %+v", created)
	}

	w = serveJSON(t, h, http.MethodGet, "/api/widgets", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d", w.Code)
	}
	var list models.WidgetsListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Widgets) != 1 || list.Widgets[0].ID != created.ID {
		t.Errorf("list = %+v", list.Widgets)
	}

	w = serveJSON(t, h, http.MethodGet, "/api/widgets/"+created.ID, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("get status = %d", w.Code)
	}

	w = serveJSON(t, h, http.MethodPatch, "/api/widgets/"+created.ID, map[string]string{"name": "second"})
	if w.Code != http.StatusOK {
		t.Fatalf("update status = %d, body = %s", w.Code, w.Body.String())
	}
	var updated models.WidgetResponse
	if err := json.Unmarshal(w.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode update: %v", err)
	}
	if updated.Name != "second" {
		t.Errorf("updated name = %q", updated.Name)
	}

	w = serveJSON(t, h, http.MethodDelete, "/api/widgets/"+created.ID, nil)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d", w.Code)
	}

	w = serveJSON(t, h, http.MethodGet, "/api/widgets/"+created.ID, nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("get after delete status = %d, want 404", w.Code)
	}
}

func TestWidgetHandlerHTTPValidation(t *testing.T) {
	h := newWidgetTestServer(store.NewMemory())

	w := serveJSON(t, h, http.MethodPost, "/api/widgets", map[string]string{"name": ""})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}

	var problem struct {
		Errors []struct {
			Detail string `json:"detail"`
			Field  string `json:"field"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	for _, err := range problem.Errors {
		if err.Field == "name" && err.Detail != "" {
			return
		}
	}
	t.Errorf("errors = %+v, want name validation error", problem.Errors)
}

func TestWidgetHandlerHTTPStoreFailure(t *testing.T) {
	h := newWidgetTestServer(failingStore{err: errors.New("store unavailable")})

	w := serveJSON(t, h, http.MethodGet, "/api/widgets/missing", nil)
	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", w.Code)
	}
}

func newWidgetTestServer(s store.Store) http.Handler {
	app := zh.New()
	NewWidgetHandler(s).RegisterRoutes(app)
	return app
}

func serveJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()

	req := zhtest.NewRequest(method, path)
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		req = req.WithBytes(raw).WithHeader("Content-Type", "application/json")
	}
	return zhtest.Serve(h, req.Build())
}
