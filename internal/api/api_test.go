package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"go.zerohttp.dev/zerohttp/v2/trace"
	"go.zerohttp.dev/zerohttp/v2/zhtest"

	"go.zerohttp.dev/starter/internal/api"
	"go.zerohttp.dev/starter/internal/config"
	"go.zerohttp.dev/starter/internal/store"
)

func testConfig() config.Config {
	cfg := config.Default()
	cfg.Server.Addr = "localhost:0"
	cfg.Metrics.Enabled = false
	return cfg
}

func newServer(t *testing.T, cfg config.Config, opts api.Options) http.Handler {
	t.Helper()
	h, err := api.New(cfg, opts)
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	return h
}

func serve(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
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

func TestWidgetLifecycle(t *testing.T) {
	h := newServer(t, testConfig(), api.Options{})

	w := serve(t, h, http.MethodPost, "/api/widgets", map[string]string{"name": "first"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", w.Code, w.Body.String())
	}

	var created struct {
		Data api.Widget `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.Data.ID == "" || created.Data.Name != "first" {
		t.Fatalf("created = %+v", created.Data)
	}

	w = serve(t, h, http.MethodGet, "/api/widgets", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d", w.Code)
	}
	var list struct {
		Widgets []api.Widget `json:"widgets"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Widgets) != 1 || list.Widgets[0].ID != created.Data.ID {
		t.Errorf("list = %+v", list.Widgets)
	}

	w = serve(t, h, http.MethodGet, "/api/widgets/"+created.Data.ID, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("get status = %d", w.Code)
	}

	w = serve(t, h, http.MethodPatch, "/api/widgets/"+created.Data.ID, map[string]string{"name": "second"})
	if w.Code != http.StatusOK {
		t.Fatalf("update status = %d, body = %s", w.Code, w.Body.String())
	}
	var updated struct {
		Data api.Widget `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode update: %v", err)
	}
	if updated.Data.Name != "second" {
		t.Errorf("updated name = %q", updated.Data.Name)
	}

	w = serve(t, h, http.MethodDelete, "/api/widgets/"+created.Data.ID, nil)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d", w.Code)
	}

	w = serve(t, h, http.MethodGet, "/api/widgets/"+created.Data.ID, nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("get after delete status = %d, want 404", w.Code)
	}
}

func TestCreateValidation(t *testing.T) {
	h := newServer(t, testConfig(), api.Options{})

	w := serve(t, h, http.MethodPost, "/api/widgets", map[string]string{"name": ""})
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

func TestHealthEndpoints(t *testing.T) {
	h := newServer(t, testConfig(), api.Options{})

	for _, path := range []string{"/livez", "/readyz", "/startupz"} {
		w := serve(t, h, http.MethodGet, path, nil)
		if w.Code != http.StatusOK {
			t.Errorf("%s status = %d", path, w.Code)
		}
	}
}

func TestOpenAPIDocument(t *testing.T) {
	h := newServer(t, testConfig(), api.Options{})

	w := serve(t, h, http.MethodGet, "/api/openapi.json", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "listWidgets") || !strings.Contains(w.Body.String(), "widgets") {
		t.Errorf("OpenAPI document does not describe the widget routes: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"title":"`+config.AppName+`"`) {
		t.Errorf("OpenAPI title does not use config.AppName: %s", w.Body.String())
	}
}

func TestRequestBodySizeLimit(t *testing.T) {
	h := newServer(t, testConfig(), api.Options{})

	body := `{"name":"` + strings.Repeat("a", 1<<20) + `"}`
	req := zhtest.NewRequest(http.MethodPost, "/api/widgets").
		WithBytes([]byte(body)).
		WithHeader("Content-Type", "application/json")

	w := zhtest.Serve(h, req.Build())
	// The OpenAPI binder wraps MaxBytesError in a BindError, so zerohttp
	// reports 400 rather than 413. Either way the oversized body is rejected.
	if w.Code != http.StatusBadRequest && w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 400 or 413", w.Code)
	}
}

func TestCompressionCanBeDisabled(t *testing.T) {
	req := zhtest.NewRequest(http.MethodGet, "/api/widgets").WithHeader("Accept-Encoding", "gzip")

	w := zhtest.Serve(newServer(t, testConfig(), api.Options{}), req.Build())
	if got := w.Header().Get("Content-Encoding"); got != "gzip" {
		t.Errorf("compressed Content-Encoding = %q, want gzip", got)
	}

	cfg := testConfig()
	cfg.Server.CompressEnabled = false
	w = zhtest.Serve(newServer(t, cfg, api.Options{}), req.Build())
	if got := w.Header().Get("Content-Encoding"); got != "" {
		t.Errorf("disabled Content-Encoding = %q, want empty", got)
	}
}

// spanRecorder records the names of the spans it starts.
type spanRecorder struct {
	mu    sync.Mutex
	spans []string
}

func (r *spanRecorder) Start(ctx context.Context, name string, opts ...trace.SpanOption) (context.Context, trace.Span) {
	r.mu.Lock()
	r.spans = append(r.spans, name)
	r.mu.Unlock()
	return trace.NewNoopTracer().Start(ctx, name)
}

func (r *spanRecorder) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.spans...)
}

func TestTracingFromOptions(t *testing.T) {
	rec := &spanRecorder{}
	h := newServer(t, testConfig(), api.Options{Tracer: rec})

	w := serve(t, h, http.MethodGet, "/api/widgets", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}

	spans := rec.names()
	if len(spans) != 1 || spans[0] != "GET /api/widgets" {
		t.Errorf("spans = %v, want [GET /api/widgets]", spans)
	}
}

// failingStore fails lookups to verify store outages surface as 500s.
type failingStore struct {
	store.Store
}

func (failingStore) WidgetByID(context.Context, string) (store.Widget, error) {
	return store.Widget{}, errors.New("store unavailable")
}

func TestStoreFailureReturnsServerError(t *testing.T) {
	h := newServer(t, testConfig(), api.Options{DataStore: failingStore{}})

	w := serve(t, h, http.MethodGet, "/api/widgets/missing", nil)
	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", w.Code)
	}
}
