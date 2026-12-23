# Qingzhou Tunnel (轻舟隧道)

使用 **Go 1.27** 与 **Vue 3.5 + Vite 8 + Tailwind CSS v4** 构建的自托管内网穿透服务，核心体验对标 **Cloudflare Tunnel**。

## 核心特性

- **双栈多路复用传输**：`7844` 端口同时监听 **QUIC (UDP)** 主通道与 **TLS 1.3 + yamux (TCP)** 回退通道，Agent 启动后自动优选 QUIC，UDP 受限时无缝回退 TLS+yamux。
- **全协议支持**：HTTP / HTTPS / WebSocket 透明反向代理，以及 **TCP / SSH 穿透**（支持本地端口映射和 OpenSSH `ProxyCommand` `--stdio` 直连，公网无需额外开端口）。
- **实时热更新**：在 Vue 3 控制台修改域名、路径、源站地址或访问策略后，通过 Control Stream 毫秒级热推给在线 Agent，无需重启客户端。
- **内建访问控制**：支持单路由 Basic Auth、API Key、IP/CIDR 白名单、单 IP 限流（RPS）。
- **自动 HTTPS**：集成 CertMagic 支持按需签发 Let's Encrypt 证书（On-Demand TLS）。
- **安全加固**：Token 仅存 SHA-256 哈希、支持一键轮换与踢下线；隧道通信支持 SHA-256 证书指纹 Pinning；Agent 内置本地 Target Guard（默认拦截 `169.254.169.254` 云元数据地址）。
- **单二进制部署**：Vue 3 构建产物通过 `//go:embed` 嵌入 `qingzhou-server`，默认纯 Go SQLite（无 CGO）。

## 快速开始

### 1. 构建

```bash
make build
```

产物位于 `bin/qingzhou-server` 与 `bin/qingzhou-agent`。

### 2. 启动服务端

```bash
./bin/qingzhou-server \
  --http-addr :8000 \
  --admin-addr :8080 \
  --tunnel-addr :7844 \
  --public-tunnel-addr 127.0.0.1:7844 \
  --public-edge-url http://127.0.0.1:8000 \
  --admin-user admin \
  --admin-password your-strong-password
```

访问 `http://127.0.0.1:8080` 登录控制台，创建一条隧道并获取启动命令。

### 3. 启动内网 Agent

```bash
./bin/qingzhou-agent run \
  --server 127.0.0.1:7844 \
  --token qz_xxx \
  --server-fingerprint <控制台显示的SHA-256指纹>
```

可用 `--transport auto|quic|tls-yamux` 指定传输模式（默认 `auto`）。

### 4. 访问 HTTP / WebSocket 服务

在控制台添加路由（例如主机名 `app.localhost`，协议 `HTTP`，内网目标 `http://127.0.0.1:3000`）：

```bash
curl -H "Host: app.localhost" http://127.0.0.1:8000/
```

### 5. 访问 TCP / SSH 服务

在控制台添加 `SSH` 路由（例如主机名 `ssh.localhost`，内网目标 `ssh://127.0.0.1:22`），然后在任意终端执行：

```bash
# 方式 A：映射为本地端口
./bin/qingzhou-agent access tcp --edge http://127.0.0.1:8000 --hostname ssh.localhost --listen 127.0.0.1:2222
ssh -p 2222 user@127.0.0.1

# 方式 B：作为 OpenSSH ProxyCommand 直连
ssh -o ProxyCommand="./bin/qingzhou-agent access tcp --edge http://127.0.0.1:8000 --hostname ssh.localhost --stdio" user@ssh.localhost
```

## 生产部署（Docker Compose）

默认使用 `network_mode: host`，新增 TCP/RDP/SSH 公网直连端口无需重启容器。直接运行：

```bash
cd deploy && docker compose up -d
```

首次启动后打开 `http://<服务器IP>:8080` 进入网页初始化向导设置管理员账号与公网接入地址。如需内置自动 HTTPS（443），取消 `deploy/docker-compose.yml` 中 `QZ_HTTPS_ADDR` / `QZ_TLS_MODE` / `QZ_ACME_EMAIL` 的注释即可。
