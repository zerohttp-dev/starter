package main

import (
	"context"

	otelstack "go.zerohttp.dev/contrib/observability/otel/v2"

	"go.zerohttp.dev/starter/internal/api"
	"go.zerohttp.dev/starter/internal/config"
)

// newDependencies wires structured logging and the optional OpenTelemetry
// logs, metrics, and traces pipelines. Without APP_OTEL_ENABLED, logs still
// go to stdout as JSON with trace fields when a request has an active span,
// and no external exporters are created.
func newDependencies(ctx context.Context, cfg config.Config) (api.Options, func() error, error) {
	stack, err := otelstack.New(ctx, otelstack.Config{
		Enabled:        cfg.OTel.Enabled,
		ServiceName:    cfg.OTel.ServiceName,
		Protocol:       cfg.OTel.Protocol,
		Endpoint:       cfg.OTel.Endpoint,
		Insecure:       cfg.OTel.Insecure,
		ExportInterval: cfg.OTel.ExportInterval,
	})
	if err != nil {
		return api.Options{}, nil, err
	}

	opts := api.Options{
		Logger:          stack.Logger,
		Tracer:          stack.Tracer,
		MetricsObserver: stack.Observer,
	}
	if !cfg.OTel.Enabled {
		return opts, nil, nil
	}
	return opts, stack.Close, nil
}
