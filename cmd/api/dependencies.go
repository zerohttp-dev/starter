package main

import (
	"context"
	"errors"
	"time"

	zcotlp "go.zerohttp.dev/contrib/middleware/tracer/otel/otlp/v2"

	"go.zerohttp.dev/starter/internal/api"
	"go.zerohttp.dev/starter/internal/config"
)

// newDependencies wires the optional OpenTelemetry tracer. Without
// APP_TRACER_ENABLED it stays nil and the server runs without tracing.
func newDependencies(ctx context.Context, cfg config.Config) (api.Options, func() error, error) {
	opts := api.Options{}
	var closers []func() error

	closeAll := func() error {
		errs := make([]error, 0, len(closers))
		for _, closer := range closers {
			errs = append(errs, closer())
		}
		return errors.Join(errs...)
	}

	if cfg.Tracer.Enabled {
		tracerImpl, shutdown, err := zcotlp.NewGRPC(ctx, zcotlp.Config{
			ServiceName: cfg.Tracer.ServiceName,
			Endpoint:    cfg.Tracer.Endpoint,
			Insecure:    cfg.Tracer.Insecure,
		})
		if err != nil {
			_ = closeAll()
			return api.Options{}, nil, err
		}
		opts.Tracer = tracerImpl
		closers = append(closers, func() error {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return shutdown(shutdownCtx)
		})
	}

	if len(closers) == 0 {
		return opts, nil, nil
	}
	return opts, closeAll, nil
}
