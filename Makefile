.PHONY: web build build-server build-agent build-agents clean dev-server version

BINARY_DIR := bin
EMBED_DIST := internal/server/webembed/dist
VERSION ?= $(shell cat VERSION 2>/dev/null || echo 0.1.0)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
BUILD_TIME ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
PKG_BUILDINFO := github.com/qingzhou/qingzhou-tunnel/internal/buildinfo
LDFLAGS := -s -w -X $(PKG_BUILDINFO).Version=$(VERSION) -X $(PKG_BUILDINFO).Commit=$(COMMIT) -X $(PKG_BUILDINFO).BuildTime=$(BUILD_TIME)

version:
	@echo "version=$(VERSION) commit=$(COMMIT) build_time=$(BUILD_TIME)"

web:
	cd web && npm run build
	rm -rf $(EMBED_DIST)
	cp -R web/dist $(EMBED_DIST)
	touch $(EMBED_DIST)/.gitkeep

build-server:
	mkdir -p $(BINARY_DIR)
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY_DIR)/qingzhou-server ./cmd/qingzhou-server

build-agent:
	mkdir -p $(BINARY_DIR)
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY_DIR)/qingzhou-agent ./cmd/qingzhou-agent

build-agents:
	mkdir -p $(BINARY_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY_DIR)/qingzhou-agent-linux-amd64 ./cmd/qingzhou-agent
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY_DIR)/qingzhou-agent-linux-arm64 ./cmd/qingzhou-agent
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY_DIR)/qingzhou-agent-darwin-arm64 ./cmd/qingzhou-agent
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY_DIR)/qingzhou-agent-darwin-amd64 ./cmd/qingzhou-agent
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY_DIR)/qingzhou-agent-windows-amd64.exe ./cmd/qingzhou-agent

build: web build-server build-agent

dev-server:
	go run -ldflags="$(LDFLAGS)" ./cmd/qingzhou-server --http-addr :8000 --admin-addr :8080 --tunnel-addr :7844

clean:
	rm -rf $(BINARY_DIR) web/dist $(EMBED_DIST)/*
