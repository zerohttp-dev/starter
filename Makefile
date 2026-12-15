.DEFAULT_GOAL := help

.PHONY: help dev workspace audit cover cover-html fmt lint pre-commit run test bench tidy update-deps docker-build docker-run compose-up compose-down

GOTESTSUM := go run gotest.tools/gotestsum@v1.13.0 -f testname -- ./... -race -count=1
TESTFLAGS := -shuffle=on
COVERFLAGS := -covermode=atomic
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
GOVULNCHECK := go run golang.org/x/vuln/cmd/govulncheck@v1.11.0

help:
	@echo "make dev"
	@echo "	setup development environment"
	@echo "make workspace"
	@echo "	create a local go.work for zerohttp, config, and the tracer adapter"
	@echo "make audit"
	@echo "	conduct quality checks"
	@echo "make cover"
	@echo "	generate coverage report"
	@echo "make cover-html"
	@echo "	generate coverage HTML report"
	@echo "make fmt"
	@echo "	fix code format issues"
	@echo "make lint"
	@echo "	run lint checks"
	@echo "make pre-commit"
	@echo "	run pre-commit hooks"
	@echo "make run"
	@echo "	run application"
	@echo "make test"
	@echo "	run all tests"
	@echo "make bench"
	@echo "	run all benchmarks"
	@echo "make tidy"
	@echo "	clean and tidy dependencies"
	@echo "make update-deps"
	@echo "	update dependencies"
	@echo "make docker-build"
	@echo "	build docker image"
	@echo "make docker-run"
	@echo "	run docker image"
	@echo "make compose-up"
	@echo "	run the starter and Jaeger with docker compose"
	@echo "make compose-down"
	@echo "	stop the compose stack"

check-pre-commit:
ifeq (, $(shell which pre-commit))
	$(error "pre-commit not in $(PATH), pre-commit (https://pre-commit.com) is required")
endif

# Local checkouts used to build against the unreleased v2 modules.
ZEROHTTP_DIR ?= ../zerohttp
CONFIG_DIR ?= ../zerohttp-config
CONTRIB_DIR ?= ../zerohttp-contrib

# Temporary scaffolding for unreleased v2 modules. Remove the workspace
# target and local checkouts once the modules resolve from the module proxy.
workspace:
	rm -f go.work go.work.sum
	go work init
	go work use .
	@if [ -f "$(ZEROHTTP_DIR)/go.mod" ]; then \
		go work use "$(ZEROHTTP_DIR)"; \
		go work edit -replace=go.zerohttp.dev/zerohttp/v2@v2.0.0="$(ZEROHTTP_DIR)"; \
	fi
	@if [ -f "$(CONFIG_DIR)/go.mod" ]; then \
		go work use "$(CONFIG_DIR)"; \
		go work edit -replace=go.zerohttp.dev/config/v2@v2.0.0="$(CONFIG_DIR)"; \
	fi
	@if [ -f "$(CONTRIB_DIR)/middleware/tracer/otel/go.mod" ]; then \
		go work use "$(CONTRIB_DIR)/middleware/tracer/otel"; \
		go work edit -replace=go.zerohttp.dev/contrib/middleware/tracer/otel/v2@v2.0.0="$(CONTRIB_DIR)/middleware/tracer/otel"; \
	fi

dev: check-pre-commit workspace
	pre-commit install

audit: workspace
	go mod verify
	$(GOVULNCHECK) ./...

cover: workspace
	$(GOTESTSUM) $(TESTFLAGS) $(COVERFLAGS)

cover-html: workspace
	$(GOTESTSUM) $(TESTFLAGS) $(COVERFLAGS) -coverprofile=coverage.out
	go tool cover -html=coverage.out

fmt:
	$(GOLANGCI_LINT) fmt

lint: workspace
	$(GOLANGCI_LINT) run

pre-commit: check-pre-commit
	pre-commit run --all-files

run: workspace
	go run ./cmd/api

test: workspace
	$(GOTESTSUM) $(TESTFLAGS)

bench: workspace
	go test -bench=. -benchmem -run=^$$ ./...

tidy:
	go mod tidy -v

update-deps: tidy
	go get -u ./...

docker-build:
	docker build -t zerohttp-starter .

docker-run:
	docker run --name zerohttp-starter --rm -p 8080:8080 zerohttp-starter

compose-up:
	docker compose up --build

compose-down:
	docker compose down
