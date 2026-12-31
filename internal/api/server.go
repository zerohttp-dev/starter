package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	zh "go.zerohttp.dev/zerohttp/v2"
	"go.zerohttp.dev/zerohttp/v2/healthcheck"
	"go.zerohttp.dev/zerohttp/v2/metrics"
	"go.zerohttp.dev/zerohttp/v2/middleware/compress"
	"go.zerohttp.dev/zerohttp/v2/middleware/tracer"
	"go.zerohttp.dev/zerohttp/v2/openapi"
	"go.zerohttp.dev/zerohttp/v2/pprof"
	"go.zerohttp.dev/zerohttp/v2/trace"

	"go.zerohttp.dev/starter/internal/api/handlers"
	"go.zerohttp.dev/starter/internal/config"
	"go.zerohttp.dev/starter/internal/store"
)

// Options supplies optional dependencies. Nil fields select in-process
// implementations, which is what tests and single-instance deployments use.
type Options struct {
	// DataStore persists widgets. Nil uses an in-memory store.
	DataStore store.Store

	// Logger is the structured application logger. Nil uses zerohttp's default.
	Logger *slog.Logger

	// Tracer enables OpenTelemetry tracing when non-nil.
	Tracer trace.Tracer

	// MetricsObserver enables OpenTelemetry HTTP metrics when non-nil.
	MetricsObserver metrics.RequestObserver
}

// New builds the application server. It returns an error if the OpenAPI
// document cannot be collected from the registered routes.
func New(cfg config.Config, opts Options) (*zh.Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("api: invalid config: %w", err)
	}
	if cfg.Pprof.Enabled && (cfg.Pprof.Username == "") != (cfg.Pprof.Password == "") {
		return nil, errors.New("api: pprof username and password must be set together")
	}

	// Metrics are observer-only: no Prometheus registry or /metrics server is
	// created, and the middleware is active only when an OTel observer is set.
	metricsCfg := metrics.Config{
		Enabled:       new(opts.MetricsObserver != nil),
		Observer:      opts.MetricsObserver,
		ExcludedPaths: []string{"/livez", "/readyz", "/startupz"},
	}

	appCfg := zh.Config{
		HTTP:    zh.HTTPConfig{Addr: strings.TrimSpace(cfg.Server.BindAddr)},
		Metrics: metricsCfg,
	}
	// Request body limits run through zerohttp's built-in middleware. Adding a
	// second requestbodysize middleware with app.Use would sit inside the
	// built-in 1 MiB limiter and silently cap larger configured limits.
	appCfg.RequestBodySize.MaxBytes = cfg.Server.MaxRequestBodyBytes
	if opts.Logger != nil {
		appCfg.Logger = opts.Logger
	}
	if opts.Tracer != nil {
		appCfg.Tracer = tracer.Config{TracerField: opts.Tracer}
	}

	app := zh.New(appCfg)

	if cfg.Server.CompressEnabled {
		app.Use(compress.New())
	}

	data := opts.DataStore
	if data == nil {
		data = store.NewMemory()
	}
	h := handlers.NewWidgetHandler(data)
	h.RegisterRoutes(app)

	// Kubernetes-style probes. Readiness pings the data store so a rolling
	// deploy does not route traffic to an instance that cannot serve it.
	healthcheck.New(app, healthcheck.Config{
		ReadinessHandler: func(w http.ResponseWriter, r *http.Request) error {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()

			if err := data.Ping(ctx); err != nil {
				return zh.NewProblemDetail(http.StatusServiceUnavailable, "Data store unavailable.")
			}
			return zh.Render.Text(w, http.StatusOK, "ok")
		},
	})

	// Optional runtime profiling. pprof's basic auth is on by default. The
	// auto-generated password is never logged; set pprof.username and
	// pprof.password to choose your own credentials.
	if cfg.Pprof.Enabled {
		pprofCfg := pprof.Config{}
		if cfg.Pprof.Username != "" || cfg.Pprof.Password != "" {
			pprofCfg.Auth = &pprof.AuthConfig{
				Username: cfg.Pprof.Username,
				Password: cfg.Pprof.Password,
			}
		}
		pp := pprof.New(app, pprofCfg)
		switch {
		case pp.Auth == nil:
			app.Logger().Info("pprof enabled without authentication")
		case cfg.Pprof.Password == "":
			app.Logger().Info("pprof enabled with an auto-generated password that is not logged; set pprof.username and pprof.password to use it",
				"username", pp.Auth.Username)
		default:
			app.Logger().Info("pprof enabled", "username", pp.Auth.Username)
		}
	}

	_, err := openapi.Collect(app, openapi.Config{
		Info: openapi.Info{
			Title:       config.AppName,
			Description: "A minimal zerohttp API starter.",
			Version:     "1.0.0",
		},
		Tags: []openapi.Tag{
			{
				Name:        "widgets",
				Description: "Demo CRUD endpoints. Replace this domain with your own.",
			},
		},
		ServeDocument: true,
	})
	if err != nil {
		return nil, fmt.Errorf("collect openapi: %w", err)
	}
	return app, nil
}
