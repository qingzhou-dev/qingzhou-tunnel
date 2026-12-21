.PHONY: web build build-server build-agent clean dev-server

BINARY_DIR := bin
EMBED_DIST := internal/server/webembed/dist

web:
	cd web && npm run build
	rm -rf $(EMBED_DIST)
	cp -R web/dist $(EMBED_DIST)

build-server:
	mkdir -p $(BINARY_DIR)
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(BINARY_DIR)/qingzhou-server ./cmd/qingzhou-server

build-agent:
	mkdir -p $(BINARY_DIR)
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(BINARY_DIR)/qingzhou-agent ./cmd/qingzhou-agent

build: web build-server build-agent

dev-server:
	go run ./cmd/qingzhou-server --http-addr :8000 --admin-addr :8080 --tunnel-addr :7844

clean:
	rm -rf $(BINARY_DIR) web/dist $(EMBED_DIST)/*
