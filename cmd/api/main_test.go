package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.zerohttp.dev/zerohttp/v2/zhtest"

	"go.zerohttp.dev/starter/internal/config"
)

func testConfig() config.Config {
	cfg := config.Default()
	cfg.Server.Addr = "localhost:0"
	cfg.Metrics.Enabled = false
	return cfg
}

type fakeServer struct {
	startErr    error
	shutdownErr error
	started     chan struct{}
	release     chan struct{}
	shutdowns   chan struct{}
	once        sync.Once
}

func newFakeServer(startErr, shutdownErr error) *fakeServer {
	return &fakeServer{
		startErr:    startErr,
		shutdownErr: shutdownErr,
		started:     make(chan struct{}),
		release:     make(chan struct{}),
		shutdowns:   make(chan struct{}),
	}
}

func (f *fakeServer) Start(context.Context) error {
	close(f.started)
	if f.startErr != nil {
		return f.startErr
	}
	<-f.release
	return nil
}

func (f *fakeServer) Shutdown(context.Context) error {
	f.once.Do(func() {
		close(f.shutdowns)
		close(f.release)
	})
	return f.shutdownErr
}

func TestNewDependencies_TracerDisabled(t *testing.T) {
	opts, closeDeps, err := newDependencies(context.Background(), testConfig())
	if err != nil {
		t.Fatalf("newDependencies: %v", err)
	}
	if closeDeps != nil {
		t.Fatal("expected nil closer")
	}
	if opts.Tracer != nil {
		t.Fatal("expected nil tracer")
	}
}

func TestNewDependencies_TracerConfigError(t *testing.T) {
	cfg := testConfig()
	cfg.Tracer.Enabled = true
	cfg.Tracer.ServiceName = ""

	_, closeDeps, err := newDependencies(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected configuration error")
	}
	if closeDeps != nil {
		t.Fatal("expected nil closer")
	}
}

func TestNewDependencies_TracerEnabled(t *testing.T) {
	cfg := testConfig()
	cfg.Tracer.Enabled = true
	cfg.Tracer.Endpoint = "127.0.0.1:1"

	opts, closeDeps, err := newDependencies(context.Background(), cfg)
	if err != nil {
		t.Fatalf("newDependencies: %v", err)
	}
	if opts.Tracer == nil {
		t.Fatal("expected tracer")
	}
	if closeDeps == nil {
		t.Fatal("expected closer")
	}
	if err := closeDeps(); err != nil {
		t.Fatalf("close dependencies: %v", err)
	}
}

func TestNewApp_DefaultConfig(t *testing.T) {
	app, closeDeps, err := newApp(context.Background(), testConfig())
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}
	if app == nil {
		t.Fatal("expected server")
	}
	if closeDeps != nil {
		t.Fatal("expected nil closer")
	}

	w := zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/livez").Build())
	zhtest.AssertWith(t, w).
		IsSuccess().
		BodyContains("ok")

	w = zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/readyz").Build())
	zhtest.AssertWith(t, w).
		IsSuccess().
		BodyContains("ok")

	w = zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/startupz").Build())
	zhtest.AssertWith(t, w).
		IsSuccess().
		BodyContains("ok")

	w = zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/api/widgets").Build())
	zhtest.AssertWith(t, w).
		IsSuccess().
		JSONPathExists("widgets")

	w = zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/api/openapi.json").Build())
	zhtest.AssertWith(t, w).
		IsSuccess().
		JSONPathExists("openapi")

	w = zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/missing").Build())
	zhtest.AssertWith(t, w).Status(http.StatusNotFound)

	w = zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/api/widgets").
		WithHeader("Accept-Encoding", "gzip").
		Build())
	zhtest.AssertEqual(t, "gzip", w.Header().Get("Content-Encoding"))
}

func TestNewApp_PprofEnabled(t *testing.T) {
	cfg := testConfig()
	cfg.Pprof.Enabled = true
	cfg.Pprof.Username = "admin"
	cfg.Pprof.Password = "secret"

	app, closeDeps, err := newApp(context.Background(), cfg)
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}
	if closeDeps != nil {
		t.Fatal("expected nil closer")
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/debug/pprof/", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	w := zhtest.Serve(app, req)
	zhtest.AssertWith(t, w).Status(http.StatusUnauthorized)

	req = httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/debug/pprof/", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.SetBasicAuth("admin", "secret")
	w = zhtest.Serve(app, req)
	zhtest.AssertWith(t, w).IsSuccess()
}

func TestNewApp_DependencyError(t *testing.T) {
	cfg := testConfig()
	cfg.Tracer.Enabled = true
	cfg.Tracer.ServiceName = ""

	_, closeDeps, err := newApp(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "dependencies:") {
		t.Fatalf("error %q does not name the dependency stage", err)
	}
	if closeDeps != nil {
		t.Fatal("expected nil closer")
	}
}

func TestServe_StartError(t *testing.T) {
	wantErr := errors.New("listen failed")
	closeErr := errors.New("close failed")
	app := newFakeServer(wantErr, nil)

	err := serve(context.Background(), app, func() error { return closeErr }, time.Second)

	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
	if !errors.Is(err, closeErr) {
		t.Fatalf("expected %v, got %v", closeErr, err)
	}
}

func TestServe_StartErrorWithoutCloser(t *testing.T) {
	wantErr := errors.New("listen failed")
	err := serve(context.Background(), newFakeServer(wantErr, nil), nil, time.Second)
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}

func TestServe_ShutdownOnContextCancel(t *testing.T) {
	app := newFakeServer(nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	closeCalls := 0
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, app, func() error {
			closeCalls++
			return nil
		}, time.Second)
	}()

	<-app.started
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("serve did not return after cancellation")
	}

	select {
	case <-app.shutdowns:
	default:
		t.Fatal("server was not shut down")
	}
	if closeCalls != 1 {
		t.Fatalf("closeDeps calls = %d, want 1", closeCalls)
	}
}

func TestServe_ShutdownError(t *testing.T) {
	wantErr := errors.New("shutdown failed")
	app := newFakeServer(nil, wantErr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- serve(ctx, app, nil, time.Second) }()

	<-app.started
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, wantErr) {
			t.Fatalf("expected %v, got %v", wantErr, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("serve did not return after cancellation")
	}
}
