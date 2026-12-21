# Stage 1: Build Vue 3 dashboard
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN npm ci || npm install
COPY web/ ./
RUN npm run build

# Stage 2: Build Go 1.27 static binaries
FROM golang:1.27-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
RUN rm -rf internal/server/webembed/dist && cp -R /src/web/dist internal/server/webembed/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/qingzhou-server ./cmd/qingzhou-server
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/qingzhou-agent ./cmd/qingzhou-agent

# Stage 3: Minimal runtime image
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /out/qingzhou-server /usr/local/bin/qingzhou-server
COPY --from=builder /out/qingzhou-agent /usr/local/bin/qingzhou-agent
EXPOSE 80 443 8080 7844/tcp 7844/udp
VOLUME ["/data"]
ENTRYPOINT ["qingzhou-server", "--data-dir", "/data"]
