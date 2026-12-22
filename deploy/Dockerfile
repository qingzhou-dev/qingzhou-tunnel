# Stage 1: Build Vue 3 dashboard
FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN npm ci || npm install
COPY web/ ./
RUN npm run build

# Stage 2: Build Go 1.27 static binaries (server + all platform agent packages)
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder
WORKDIR /src
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=
ARG COMMIT=docker
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
COPY --from=web /src/web/dist ./internal/server/webembed/dist
RUN VER="${VERSION:-$(cat VERSION 2>/dev/null || echo 0.1.0)}" && \
    BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)" && \
    PKG="github.com/qingzhou/qingzhou-tunnel/internal/buildinfo" && \
    LDFLAGS="-s -w -X ${PKG}.Version=${VER} -X ${PKG}.Commit=${COMMIT} -X ${PKG}.BuildTime=${BUILD_TIME}" && \
    mkdir -p /out && \
    CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" go build -trimpath -ldflags="${LDFLAGS}" -o /out/qingzhou-server ./cmd/qingzhou-server && \
    CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags="${LDFLAGS}" -o /out/qingzhou-agent-linux-amd64 ./cmd/qingzhou-agent && \
    CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags="${LDFLAGS}" -o /out/qingzhou-agent-linux-arm64 ./cmd/qingzhou-agent && \
    CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags="${LDFLAGS}" -o /out/qingzhou-agent-darwin-arm64 ./cmd/qingzhou-agent && \
    CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags="${LDFLAGS}" -o /out/qingzhou-agent-darwin-amd64 ./cmd/qingzhou-agent && \
    CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="${LDFLAGS}" -o /out/qingzhou-agent-windows-amd64.exe ./cmd/qingzhou-agent

# Stage 3: Minimal runtime image
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /out/qingzhou-server /usr/local/bin/qingzhou-server
COPY --from=builder /out/qingzhou-agent-* /usr/local/bin/
RUN ln -sf /usr/local/bin/qingzhou-agent-linux-$(apk --print-arch | sed 's/x86_64/amd64/;s/aarch64/arm64/') /usr/local/bin/qingzhou-agent
EXPOSE 80 443 8080 7844/tcp 7844/udp
VOLUME ["/data"]
ENTRYPOINT ["qingzhou-server", "--data-dir", "/data"]
