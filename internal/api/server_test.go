package api_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"go.zerohttp.dev/zerohttp/v2/metrics"
	"go.zerohttp.dev/zerohttp/v2/trace"
	"go.zerohttp.dev/zerohttp/v2/zhtest"

	"go.zerohttp.dev/starter/internal/api"
	"go.zerohttp.dev/starter/internal/config"
	"go.zerohttp.dev/starter/internal/store"
)

func testConfig() config.Config {
	cfg := config.Default()
	cfg.Server.BindAddr = "localhost:0"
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

func TestRequestBodySizeLimitIsConfigurable(t *testing.T) {
	body := map[string]string{"name": "Cog"}

	cfg := testConfig()
	cfg.Server.MaxRequestBodyBytes = 8
	w := serve(t, newServer(t, cfg, api.Options{}), http.MethodPost, "/api/widgets", body)
	if w.Code != http.StatusBadRequest && w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status with 8-byte limit = %d, want 400 or 413", w.Code)
	}

	cfg = testConfig()
	cfg.Server.MaxRequestBodyBytes = 1024
	w = serve(t, newServer(t, cfg, api.Options{}), http.MethodPost, "/api/widgets", body)
	if w.Code != http.StatusCreated {
		t.Errorf("status with 1 KiB limit = %d, want 201", w.Code)
	}

	cfg = testConfig()
	cfg.Server.MaxRequestBodyBytes = 2 << 20
	h := newServer(t, cfg, api.Options{})
	large := `{"name":"` + strings.Repeat("a", 1<<20+1) + `"}`
	req := zhtest.NewRequest(http.MethodPost, "/api/widgets").
		WithBytes([]byte(large)).
		WithHeader("Content-Type", "application/json")
	w = zhtest.Serve(h, req.Build())
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("status with 2 MiB limit = %d, want 422 (body above 1 MiB reached validation)", w.Code)
	}
}

func TestWidgetUpdateRejectsEmptyName(t *testing.T) {
	h := newServer(t, testConfig(), api.Options{})
	created := serve(t, h, http.MethodPost, "/api/widgets", map[string]string{"name": "Cog"})
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d body = %s", created.Code, created.Body.String())
	}
	widget := struct {
		ID string `json:"id"`
	}{}
	if err := json.Unmarshal(created.Body.Bytes(), &widget); err != nil {
		t.Fatalf("decode created widget: %v", err)
	}
	rec := serve(t, h, http.MethodPatch, "/api/widgets/"+widget.ID, map[string]string{"name": ""})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("patch empty name status = %d, want 422 (body %s)", rec.Code, rec.Body.String())
	}
}

func TestPathOnlyRequestIgnoresBody(t *testing.T) {
	h := newServer(t, testConfig(), api.Options{})
	created := serve(t, h, http.MethodPost, "/api/widgets", map[string]string{"name": "Cog"})
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d body = %s", created.Code, created.Body.String())
	}
	widget := struct {
		ID string `json:"id"`
	}{}
	if err := json.Unmarshal(created.Body.Bytes(), &widget); err != nil {
		t.Fatalf("decode created widget: %v", err)
	}
	rec := serve(t, h, http.MethodDelete, "/api/widgets/"+widget.ID, map[string]string{"reason": "test"})
	if rec.Code != http.StatusNoContent {
		t.Errorf("delete with body status = %d, want 204 (body %s)", rec.Code, rec.Body.String())
	}
}

func TestNewValidatesConfig(t *testing.T) {
	cfg := testConfig()
	cfg.Server.BindAddr = "   "
	if _, err := api.New(cfg, api.Options{}); err == nil {
		t.Fatal("api.New accepted empty bind address")
	}
	cfg = testConfig()
	cfg.Server.MaxRequestBodyBytes = 0
	if _, err := api.New(cfg, api.Options{}); err == nil {
		t.Fatal("api.New accepted non-positive request body limit")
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

type requestObserver struct {
	mu           sync.Mutex
	observations []metrics.RequestObservation
}

func (o *requestObserver) ObserveRequest(_ context.Context, obs metrics.RequestObservation) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.observations = append(o.observations, obs)
}

func (o *requestObserver) snapshot() []metrics.RequestObservation {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]metrics.RequestObservation(nil), o.observations...)
}

func TestMetricsObserverFromOptions(t *testing.T) {
	rec := &requestObserver{}
	cfg := testConfig()
	h := newServer(t, cfg, api.Options{MetricsObserver: rec})

	w := serve(t, h, http.MethodGet, "/api/widgets", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}

	observations := rec.snapshot()
	if len(observations) != 1 {
		t.Fatalf("observations = %d, want 1", len(observations))
	}
	obs := observations[0]
	if obs.StatusCode != http.StatusOK {
		t.Errorf("StatusCode = %d, want 200", obs.StatusCode)
	}
	if obs.RoutePattern != "/api/widgets" {
		t.Errorf("RoutePattern = %q, want /api/widgets", obs.RoutePattern)
	}
	if obs.Request == nil || obs.Request.URL.Path != "/api/widgets" {
		t.Errorf("Request = %v, want /api/widgets", obs.Request)
	}

	// Health probes are excluded from metrics.
	_ = serve(t, h, http.MethodGet, "/livez", nil)
	if got := len(rec.snapshot()); got != 1 {
		t.Errorf("observations after health probe = %d, want 1", got)
	}

	// OpenTelemetry-only mode does not expose a Prometheus endpoint.
	if w := serve(t, h, http.MethodGet, "/metrics", nil); w.Code != http.StatusNotFound {
		t.Errorf("GET /metrics status = %d, want 404", w.Code)
	}
}

func TestPprofUsesGeneratedPassword(t *testing.T) {
	cfg := testConfig()
	cfg.Pprof.Enabled = true

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/debug/pprof/", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	w := zhtest.Serve(newServer(t, cfg, api.Options{}), req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status without credentials = %d, want 401", w.Code)
	}
}

func TestPprofUsesConfiguredCredentials(t *testing.T) {
	cfg := testConfig()
	cfg.Pprof.Enabled = true
	cfg.Pprof.Username = "pprof"
	cfg.Pprof.Password = "secret"
	h := newServer(t, cfg, api.Options{})

	unauthorized := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/debug/pprof/", nil)
	unauthorized.RemoteAddr = "127.0.0.1:1234"
	w := zhtest.Serve(h, unauthorized)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status without credentials = %d, want 401", w.Code)
	}

	authorized := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/debug/pprof/", nil)
	authorized.RemoteAddr = "127.0.0.1:1234"
	authorized.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("pprof:secret")))
	w = zhtest.Serve(h, authorized)
	if w.Code != http.StatusOK {
		t.Errorf("status with credentials = %d, want 200", w.Code)
	}
}

func TestNewRejectsIncompletePprofCredentials(t *testing.T) {
	tests := []struct {
		name     string
		username string
		password string
	}{
		{name: "username only", username: "pprof"},
		{name: "password only", password: "secret"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig()
			cfg.Pprof.Enabled = true
			cfg.Pprof.Username = tc.username
			cfg.Pprof.Password = tc.password

			if _, err := api.New(cfg, api.Options{}); err == nil {
				t.Fatal("api.New accepted incomplete pprof credentials")
			}
		})
	}
}

func TestReadinessReportsStoreFailure(t *testing.T) {
	h := newServer(t, testConfig(), api.Options{DataStore: unavailableStore{}})

	w := serve(t, h, http.MethodGet, "/readyz", nil)
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", w.Code)
	}
}

// unavailableStore fails readiness pings.
type unavailableStore struct {
	store.Store
}

func (unavailableStore) Ping(context.Context) error {
	return errors.New("store unavailable")
}
