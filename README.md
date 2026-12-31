# zerohttp-starter

[![CI](https://github.com/zerohttp-dev/starter/actions/workflows/test.yaml/badge.svg)](https://github.com/zerohttp-dev/starter/actions/workflows/test.yaml)
[![Coverage Status](https://coveralls.io/repos/github/zerohttp-dev/starter/badge.svg?branch=master)](https://coveralls.io/github/zerohttp-dev/starter?branch=master)

A minimal, production-shaped REST API starter built with [zerohttp](https://github.com/zerohttp-dev/zerohttp).

Use it as a template: keep the wiring, replace the widget domain with yours.

## Features

- Typed handlers with request validation and RFC 9457 Problem Details
- OpenAPI 3.1 document generated from the handlers at `/api/openapi.json`
- Configuration from a TOML file, environment variables, and flags, with sensible defaults
- Structured JSON logs with `trace_id` and `span_id` correlation
- Optional OpenTelemetry logs, metrics, and traces over OTLP/gRPC
- HTTP RED metrics from standard OpenTelemetry semantic conventions, plus body sizes and active requests
- Kubernetes-style `/livez`, `/readyz`, and `/startupz` probes
- Optional `/debug/pprof` with basic auth credentials from configuration; generated passwords are not logged
- Compression on by default; disable it when a proxy already compresses
- Request bodies capped at 1 MiB by default; configurable via `server.max_request_body_bytes`
- Graceful shutdown on SIGINT and SIGTERM
- Race-tested, linted, and formatted in CI
- Distroless Docker image and a Grafana LGTM compose stack with a RED metrics dashboard, traces, and logs

## Requirements

- Go 1.27+

## Quick start

```shell
go run ./cmd/api
```

```shell
curl -s -X POST localhost:8080/api/widgets \
  -H 'Content-Type: application/json' -d '{"name":"hello"}'
curl -s localhost:8080/api/widgets
```

With the compose stack (app and Grafana LGTM):

```shell
docker compose up --build
```

Open http://localhost:3000 to view the provisioned RED metrics dashboard and
explore logs and traces. The stack requires no login and links logs and metrics
back to traces by `trace_id`. A named volume persists telemetry under `/data`;
this stack is intended for local development and demos.

## Configuration

Configuration is layered, in increasing priority: a TOML file, environment
variables, then command-line flags. See `config.example.toml` for the file
format. Environment variables use the `APP_` prefix, with dots replaced by
underscores: `server.bind_addr` reads `APP_SERVER_BIND_ADDR`.

Loading is provided by
[`go.zerohttp.dev/config/v2`](https://github.com/zerohttp-dev/config).
The struct in `internal/config/config.go` drives the flags and defaults, so a
new tagged field adds a setting without separate registration.

The config file is selected by `--config`, then `APP_CONFIG`, then a
`config.toml` searched in `.`, `/etc/app/`, and
`$HOME/.config/app`. Without any of those, defaults apply.

```shell
go run ./cmd/api --config config.example.toml
APP_SERVER_BIND_ADDR=127.0.0.1:8080 go run ./cmd/api --otel-enabled=true --otel-insecure=true
```

| Variable / flag | Default | Description |
| --- | --- | --- |
| `APP_SERVER_BIND_ADDR` / `--bind-addr` | `:8080` | HTTP listen address |
| `APP_SERVER_COMPRESS_ENABLED` / `--compress-enabled` | `true` | Compress responses |
| `APP_SERVER_MAX_REQUEST_BODY_BYTES` / `--max-request-body-bytes` | `1048576` | Maximum request body size in bytes |
| `APP_OTEL_ENABLED` / `--otel-enabled` | `false` | Enable OpenTelemetry logs, metrics, and traces |
| `APP_OTEL_SERVICE_NAME` / `--otel-service-name` | `app` | OpenTelemetry service name |
| `APP_OTEL_PROTOCOL` / `--otel-protocol` | `grpc` | OTLP transport (`grpc` or `http`) |
| `APP_OTEL_ENDPOINT` / `--otel-endpoint` | `localhost:4317` | OTLP collector address |
| `APP_OTEL_EXPORT_INTERVAL` / `--otel-export-interval` | `5s` | Batch export interval |
| `APP_OTEL_INSECURE` / `--otel-insecure` | `false` | Disable TLS for the collector |
| `APP_PPROF_ENABLED` / `--pprof-enabled` | `false` | Expose `/debug/pprof` |
| `APP_PPROF_USERNAME` / `--pprof-username` | none | pprof basic auth username |
| `APP_PPROF_PASSWORD` | none | pprof basic auth password; generated passwords are not logged |

Flags accept both `--flag value` and `--flag=value` forms; booleans are
enabled with `--flag` and disabled with `--flag=false`. The pprof password is
a secret and is accepted only from the config file or `APP_PPROF_PASSWORD`,
never as a command-line flag.

When pprof is enabled, basic auth is on by default. If `pprof.username` and
`pprof.password` are unset, a random password is generated but never logged,
so set both values (or `APP_PPROF_USERNAME` and `APP_PPROF_PASSWORD`) to
access the endpoints. Keep the pprof routes on a trusted network in
production.

## Endpoints

| Method | Path | Description |
| --- | --- | --- |
| GET | `/api/widgets` | List widgets (`?limit=1..100`) |
| POST | `/api/widgets` | Create a widget |
| GET | `/api/widgets/{id}` | Get a widget |
| PATCH | `/api/widgets/{id}` | Rename a widget |
| DELETE | `/api/widgets/{id}` | Delete a widget |
| GET | `/api/openapi.json` | OpenAPI 3.1 document |
| GET | `/livez`, `/readyz`, `/startupz` | Health probes |

## Observability

Logs are always written to stdout as JSON, with `trace_id` and `span_id` added
when a request has an active span. When `otel.enabled` is true, the starter
also exports:

- logs over OTLP/gRPC or OTLP/HTTP
- standard OpenTelemetry HTTP server metrics over OTLP/gRPC or OTLP/HTTP,
  including request duration, request and response body sizes, and active
  requests
- traces over OTLP/gRPC or OTLP/HTTP

Logs, metrics, and traces share the configured export interval. When
`otel.protocol` is `http`, use collector port `4318` instead of the gRPC
default `4317`.

The starter does not expose a Prometheus `/metrics` endpoint. `compose.yaml`
sends all three signals to Grafana LGTM, which includes an OpenTelemetry
Collector, Prometheus, Tempo, Loki, and Grafana. The compose stack mounts a
custom dashboard provisioning file so only the bundled classic RED metrics
dashboard is loaded, hiding the image's JVM and native histogram dashboards.
It shows request rate, error rate, latency, and exemplar trace links.

The app adds `service.instance.id` (its hostname) to the OpenTelemetry
resource so Prometheus populates the `instance` label the dashboard filters
on.

## Project layout

```text
cmd/api/              # main and dependency wiring
internal/api/          # server setup and route wiring
internal/api/handlers/  # widget handler and route registration
internal/models/       # internal widget model, DTOs, and conversions
internal/config/       # TOML/env/flag configuration
internal/store/        # data store interface and in-memory implementation
grafana/provisioning/  # Grafana dashboard provisioning for compose
```

The in-memory store is for the demo and tests. Implement `store.Store` with
your database and pass it through `api.Options.DataStore`.

## Using this starter

1. Change `config.AppName` in `internal/config/config.go` to rename the app
   across environment variables, config paths, OpenTelemetry service names,
   and the OpenAPI title. Then rename the module in `go.mod` and update the
   internal imports.
2. Replace the widget model in `internal/models`, the handler in
   `internal/api/handlers`, and the store with your domain.
3. Update the OpenAPI tag in `internal/api/server.go`; the title follows
   `config.AppName`. Set `APP_OTEL_SERVICE_NAME` or `otel.service_name` if
   the service needs a different OpenTelemetry service name.
4. Update this README.

## Development

```shell
make test     # race tests
make lint     # golangci-lint
make fmt      # gofumpt + goimports
make audit    # govulncheck
make run      # run the API
```

## CI

| Workflow | Description |
| --- | --- |
| `lint` | golangci-lint and `go fix -diff` |
| `test` | Tests on Linux and macOS, plus a Docker smoke test |
| `pre-commit` | Runs all pre-commit hooks |
| `codeql` | Static security analysis |

## License

MIT License - see [LICENSE](LICENSE) for details.
