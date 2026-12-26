package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	logspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	metricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	tracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	"go.zerohttp.dev/zerohttp/v2/zhtest"
	"google.golang.org/grpc"

	"go.zerohttp.dev/starter/internal/api"
	"go.zerohttp.dev/starter/internal/config"
)

func testConfig() config.Config {
	cfg := config.Default()
	cfg.Server.BindAddr = "localhost:0"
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

func TestNewDependencies_OTelDisabled(t *testing.T) {
	opts, closeDeps, err := newDependencies(context.Background(), testConfig())
	if err != nil {
		t.Fatalf("newDependencies: %v", err)
	}
	if closeDeps != nil {
		t.Fatal("expected nil closer")
	}
	if opts.Logger == nil {
		t.Fatal("expected JSON logger")
	}
	if opts.Tracer != nil {
		t.Fatal("expected nil tracer")
	}
	if opts.MetricsObserver != nil {
		t.Fatal("expected nil metrics observer")
	}
}

func TestNewDependencies_OTelConfigError(t *testing.T) {
	cfg := testConfig()
	cfg.OTel.Enabled = true
	cfg.OTel.ServiceName = ""

	_, closeDeps, err := newDependencies(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected configuration error")
	}
	if closeDeps != nil {
		t.Fatal("expected nil closer")
	}
}

func TestNewDependencies_OTelUnsupportedProtocol(t *testing.T) {
	cfg := testConfig()
	cfg.OTel.Enabled = true
	cfg.OTel.Protocol = "udp"

	_, closeDeps, err := newDependencies(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected unsupported protocol error")
	}
	if closeDeps != nil {
		t.Fatal("expected nil closer")
	}
}

func TestNewDependencies_OTelHTTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	cfg := testConfig()
	cfg.OTel.Enabled = true
	cfg.OTel.Protocol = "http"
	cfg.OTel.Endpoint = strings.TrimPrefix(server.URL, "http://")
	cfg.OTel.ExportInterval = 100 * time.Millisecond
	cfg.OTel.Insecure = true

	opts, closeDeps, err := newDependencies(context.Background(), cfg)
	if err != nil {
		t.Fatalf("newDependencies: %v", err)
	}
	if opts.Tracer == nil || opts.MetricsObserver == nil {
		t.Fatal("expected tracer and metrics observer")
	}
	if closeDeps == nil {
		t.Fatal("expected closer")
	}
	if err := closeDeps(); err != nil {
		t.Fatalf("close dependencies: %v", err)
	}
}

type otlpCollector struct {
	mu      sync.Mutex
	metrics []*metricspb.ExportMetricsServiceRequest
	logs    []*logspb.ExportLogsServiceRequest
	traces  []*tracepb.ExportTraceServiceRequest
}

type otlpMetricsServer struct {
	metricspb.UnimplementedMetricsServiceServer
	collector *otlpCollector
}

func (s *otlpMetricsServer) Export(_ context.Context, req *metricspb.ExportMetricsServiceRequest) (*metricspb.ExportMetricsServiceResponse, error) {
	s.collector.mu.Lock()
	s.collector.metrics = append(s.collector.metrics, req)
	s.collector.mu.Unlock()
	return &metricspb.ExportMetricsServiceResponse{}, nil
}

type otlpLogsServer struct {
	logspb.UnimplementedLogsServiceServer
	collector *otlpCollector
}

func (s *otlpLogsServer) Export(_ context.Context, req *logspb.ExportLogsServiceRequest) (*logspb.ExportLogsServiceResponse, error) {
	s.collector.mu.Lock()
	s.collector.logs = append(s.collector.logs, req)
	s.collector.mu.Unlock()
	return &logspb.ExportLogsServiceResponse{}, nil
}

type otlpTracesServer struct {
	tracepb.UnimplementedTraceServiceServer
	collector *otlpCollector
}

func (s *otlpTracesServer) Export(_ context.Context, req *tracepb.ExportTraceServiceRequest) (*tracepb.ExportTraceServiceResponse, error) {
	s.collector.mu.Lock()
	s.collector.traces = append(s.collector.traces, req)
	s.collector.mu.Unlock()
	return &tracepb.ExportTraceServiceResponse{}, nil
}

func startOTLPCollector(t *testing.T) (string, *otlpCollector) {
	t.Helper()
	var lc net.ListenConfig
	lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	collector := &otlpCollector{}
	srv := grpc.NewServer()
	metricspb.RegisterMetricsServiceServer(srv, &otlpMetricsServer{collector: collector})
	logspb.RegisterLogsServiceServer(srv, &otlpLogsServer{collector: collector})
	tracepb.RegisterTraceServiceServer(srv, &otlpTracesServer{collector: collector})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		_ = lis.Close()
	})
	return lis.Addr().String(), collector
}

func TestNewDependencies_OTelEnabled(t *testing.T) {
	endpoint, _ := startOTLPCollector(t)
	cfg := testConfig()
	cfg.OTel.Enabled = true
	cfg.OTel.Endpoint = endpoint
	cfg.OTel.Insecure = true

	opts, closeDeps, err := newDependencies(context.Background(), cfg)
	if err != nil {
		t.Fatalf("newDependencies: %v", err)
	}
	if opts.Logger == nil {
		t.Fatal("expected logger")
	}
	if opts.Tracer == nil {
		t.Fatal("expected tracer")
	}
	if opts.MetricsObserver == nil {
		t.Fatal("expected metrics observer")
	}
	if closeDeps == nil {
		t.Fatal("expected closer")
	}
	if err := closeDeps(); err != nil {
		t.Fatalf("close dependencies: %v", err)
	}
}

func TestObservabilityPipeline(t *testing.T) {
	endpoint, collector := startOTLPCollector(t)
	cfg := testConfig()
	cfg.OTel.Enabled = true
	cfg.OTel.Endpoint = endpoint
	cfg.OTel.Insecure = true

	opts, closeDeps, err := newDependencies(context.Background(), cfg)
	if err != nil {
		t.Fatalf("newDependencies: %v", err)
	}
	app, err := api.New(cfg, opts)
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}

	w := zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/api/widgets").Build())
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if closeDeps == nil {
		t.Fatal("expected closer")
	}
	if err := closeDeps(); err != nil {
		t.Fatalf("close dependencies: %v", err)
	}

	collector.mu.Lock()
	defer collector.mu.Unlock()

	instanceIDs := make(map[string]bool)
	spanTraceIDs := make(map[string]bool)
	for _, req := range collector.traces {
		for _, rs := range req.ResourceSpans {
			instanceIDs[instanceIDFrom(rs.Resource.GetAttributes())] = true
			for _, ss := range rs.ScopeSpans {
				for _, span := range ss.Spans {
					spanTraceIDs[string(span.TraceId)] = true
				}
			}
		}
	}
	if len(spanTraceIDs) == 0 {
		t.Fatal("expected exported trace")
	}

	metricNames := make(map[string]bool)
	for _, req := range collector.metrics {
		for _, rm := range req.ResourceMetrics {
			instanceIDs[instanceIDFrom(rm.Resource.GetAttributes())] = true
			for _, sm := range rm.ScopeMetrics {
				for _, m := range sm.Metrics {
					metricNames[m.Name] = true
				}
			}
		}
	}
	if !metricNames["http.server.request.duration"] {
		t.Fatalf("exported metrics = %v, want http.server.request.duration", metricNames)
	}

	correlatedLog := false
	for _, req := range collector.logs {
		for _, rl := range req.ResourceLogs {
			instanceIDs[instanceIDFrom(rl.Resource.GetAttributes())] = true
			for _, sl := range rl.ScopeLogs {
				for _, record := range sl.LogRecords {
					if spanTraceIDs[string(record.TraceId)] {
						correlatedLog = true
					}
				}
			}
		}
	}
	if !correlatedLog {
		t.Fatal("expected exported log record correlated with exported trace")
	}

	if len(instanceIDs) != 1 || instanceIDs[""] {
		t.Fatalf("exported service.instance.id values = %v, want one non-empty value", instanceIDs)
	}
}

func instanceIDFrom(attrs []*commonpb.KeyValue) string {
	for _, attr := range attrs {
		if attr.Key == "service.instance.id" {
			return attr.Value.GetStringValue()
		}
	}
	return ""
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
	cfg.OTel.Enabled = true
	cfg.OTel.ServiceName = ""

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
	app := newFakeServer(wantErr, nil)

	err := serve(context.Background(), app, time.Second)

	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}

func TestServe_ShutdownOnContextCancel(t *testing.T) {
	app := newFakeServer(nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, app, time.Second)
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
}

func isolateRunConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	oldArgs := os.Args
	t.Cleanup(func() { os.Args = oldArgs })
	os.Args = []string{config.AppName}

	prefix := strings.ToUpper(config.AppName) + "_"
	for _, key := range []string{
		"CONFIG", "SERVER_BIND_ADDR", "SERVER_COMPRESS_ENABLED", "SERVER_MAX_REQUEST_BODY_BYTES", "SERVER_SHUTDOWN_TIMEOUT",
		"OTEL_ENABLED", "OTEL_SERVICE_NAME", "OTEL_PROTOCOL", "OTEL_ENDPOINT",
		"OTEL_EXPORT_INTERVAL", "OTEL_INSECURE", "PPROF_ENABLED",
	} {
		t.Setenv(prefix+key, "")
	}
	t.Setenv(prefix+"SERVER_BIND_ADDR", "localhost:0")
}

func TestRunServesUntilCanceled(t *testing.T) {
	isolateRunConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := run(ctx); err != nil {
		t.Fatalf("run: %v", err)
	}
}

func TestServe_ShutdownError(t *testing.T) {
	wantErr := errors.New("shutdown failed")
	app := newFakeServer(nil, wantErr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- serve(ctx, app, time.Second) }()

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
