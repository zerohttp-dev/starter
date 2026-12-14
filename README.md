# zerohttp-starter

[![CI](https://github.com/zerohttp-dev/starter/actions/workflows/test.yaml/badge.svg)](https://github.com/zerohttp-dev/starter/actions/workflows/test.yaml)
[![Coverage Status](https://coveralls.io/repos/github/zerohttp-dev/starter/badge.svg?branch=master)](https://coveralls.io/github/zerohttp-dev/starter?branch=master)

A minimal, production-shaped REST API starter built with [zerohttp](https://github.com/zerohttp-dev/zerohttp).

Use it as a template: keep the wiring, replace the widget domain with yours.

## Features

- Typed handlers with request validation and RFC 9457 Problem Details
- OpenAPI 3.1 document generated from the handlers at `/api/openapi.json`
- Configuration from a TOML file, environment variables, and flags, with sensible defaults
- Prometheus metrics on a dedicated loopback listener
- Optional OpenTelemetry tracing over OTLP/gRPC
- Kubernetes-style `/livez`, `/readyz`, and `/startupz` probes
- Optional `/debug/pprof` with basic auth credentials from configuration; generated passwords are not logged
- Compression on by default; disable it when a proxy already compresses
- Request bodies capped at 1 MiB by middleware
- Graceful shutdown on SIGINT and SIGTERM
- Race-tested, linted, and formatted in CI
- Distroless Docker image and a compose stack with Jaeger

## Requirements

- Go 1.27+

While zerohttp v2 is unreleased, the starter builds against local checkouts.
Clone `zerohttp`, `config`, and `contrib` next to this repository and run:

```shell
make workspace
```

`make workspace` writes a local `go.work` that points at those checkouts. Set
`ZEROHTTP_DIR`, `CONFIG_DIR`, and `CONTRIB_DIR` to use different locations.
Once v2 is published, the workspace is no longer required.

## Quick start

```shell
go run ./cmd/api
```

```shell
curl -s -X POST localhost:8080/api/widgets \
  -H 'Content-Type: application/json' -d '{"name":"hello"}'
curl -s localhost:8080/api/widgets
```

With the compose stack (app and Jaeger):

```shell
docker compose up --build
```

## Configuration

Configuration is layered, in increasing priority: a TOML file, environment
variables, then command-line flags. See `config.example.toml` for the file
format. Environment variables use the `APP_` prefix, with dots replaced by
underscores: `server.addr` reads `APP_SERVER_ADDR`.

Loading is provided by
[`go.zerohttp.dev/config/v2`](https://github.com/zerohttp-dev/config).
The struct in `internal/config/config.go` drives the flags and defaults, so a
new tagged field adds a setting without separate registration.

The config file is selected by `--config`, then `APP_CONFIG`, then a
`config.toml` searched in `.`, `/etc/app/`, and
`$HOME/.config/app`. Without any of those, defaults apply.

```shell
go run ./cmd/api --config config.example.toml
APP_SERVER_ADDR=127.0.0.1:8080 go run ./cmd/api --metrics-addr 127.0.0.1:9090
```

| Variable / flag | Default | Description |
| --- | --- | --- |
| `APP_SERVER_ADDR` / `--addr` | `:8080` | HTTP listen address |
| `APP_SERVER_COMPRESS_ENABLED` / `--compress-enabled` | `true` | Compress responses |
| `APP_METRICS_ENABLED` / `--metrics-enabled` | `true` | Serve Prometheus metrics |
| `APP_METRICS_ADDR` / `--metrics-addr` | `localhost:9090` | Metrics listener address |
| `APP_TRACER_ENABLED` / `--tracer-enabled` | `false` | Enable OpenTelemetry tracing |
| `APP_TRACER_SERVICE_NAME` / `--tracer-service-name` | `app` | OpenTelemetry service name |
| `APP_TRACER_ENDPOINT` / `--tracer-endpoint` | `localhost:4317` | OTLP/gRPC collector address |
| `APP_TRACER_INSECURE` / `--tracer-insecure` | `false` | Disable TLS for the collector |
| `APP_PPROF_ENABLED` / `--pprof-enabled` | `false` | Expose `/debug/pprof` |
| `APP_PPROF_USERNAME` / `--pprof-username` | none | pprof basic auth username |
| `APP_PPROF_PASSWORD` / `--pprof-password` | none | pprof basic auth password; generated passwords are not logged |

Flags accept both `--flag value` and `--flag=value` forms; booleans are
enabled with `--flag` and disabled with `--flag=false`.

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
| GET | `:9090/metrics` | Prometheus metrics |

## Project layout

```text
cmd/api/            # main and dependency wiring
internal/api/       # handlers, models, routes, server setup
internal/config/    # TOML/env/flag configuration
internal/store/     # data store interface and in-memory implementation
```

The in-memory store is for the demo and tests. Implement `store.Store` with
your database and pass it through `api.Options.DataStore`.

## Using this starter

1. Change `config.AppName` in `internal/config/config.go` to rename the app
   across environment variables, config paths, tracing, and the OpenAPI title.
   Then rename the module in `go.mod` and update the internal imports.
2. Replace the widget model, handlers, and store with your domain.
3. Update the OpenAPI tag in `internal/api/server.go`; the title follows
   `config.AppName`. Set `APP_TRACER_SERVICE_NAME` or `tracer.service_name` if
   tracing needs a different service name.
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
| `release` | Creates a GitHub Release when a `v*.*.*` tag is pushed |

## License

[MIT](LICENSE)
