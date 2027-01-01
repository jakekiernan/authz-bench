GO ?= go
BIN := bin/authz-bench

.PHONY: all build test cover lint demo bench bench-quick charts fmt tidy

all: test

build:
	$(GO) build -o $(BIN) ./cmd/authz-bench

test:
	$(GO) test ./...

cover:
	$(GO) test ./... -coverpkg=./... -coverprofile=coverage.out -covermode=atomic
	$(GO) tool cover -func=coverage.out

lint:
	golangci-lint run ./...

demo: build
	./$(BIN) demo

bench: build
	./$(BIN) bench

bench-quick: build
	./$(BIN) bench-quick

charts: build
	./$(BIN) charts

fmt:
	$(GO) fmt ./...

tidy:
	$(GO) mod tidy
