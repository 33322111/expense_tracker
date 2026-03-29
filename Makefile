GOCACHE ?= /tmp/go-build
GOPATH ?= /tmp/go

.PHONY: generate test build run-auth run-expense run-web

generate:
	GOCACHE=$(GOCACHE) GOPATH=$(GOPATH) go generate ./...

test: generate
	GOCACHE=$(GOCACHE) GOPATH=$(GOPATH) go test ./...

build: generate
	GOCACHE=$(GOCACHE) GOPATH=$(GOPATH) go build ./cmd/auth-service ./cmd/expense-service ./cmd/web

run-auth:
	GOCACHE=$(GOCACHE) GOPATH=$(GOPATH) go run ./cmd/auth-service

run-expense:
	GOCACHE=$(GOCACHE) GOPATH=$(GOPATH) go run ./cmd/expense-service

run-web:
	GOCACHE=$(GOCACHE) GOPATH=$(GOPATH) go run ./cmd/web
