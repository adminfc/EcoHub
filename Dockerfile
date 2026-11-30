# syntax=docker/dockerfile:1.7

# ==========================================
# 1. 编译 Go 后端服务 (server)
# ==========================================
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS server-builder

ENV GO111MODULE=on \
    CGO_ENABLED=0 \
    GOOS=linux \
    TZ=Asia/Shanghai

ARG TARGETARCH

WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY server/ .
RUN --mount=type=cache,target=/root/.cache/go-build \
    GOARCH=$TARGETARCH go build -o /out/main ./cmd/server/... && \
    GOARCH=$TARGETARCH go build -o /out/migrate_match_keys ./cmd/tool/migrate_match_keys/... && \
    GOARCH=$TARGETARCH go build -o /out/migrate_slave_playlist_keys ./cmd/tool/migrate_slave_playlist_keys/...

# ==========================================
# 2. 编译 Next.js 前端应用 (web)
# ==========================================
FROM --platform=$BUILDPLATFORM node:20-alpine AS web-deps
RUN apk add --no-cache libc6-compat
WORKDIR /app
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci

FROM --platform=$BUILDPLATFORM node:20-alpine AS web-builder
WORKDIR /app
COPY --from=web-deps /app/node_modules ./node_modules
COPY web/ .

ENV NEXT_TELEMETRY_DISABLED=1
ARG API_URL=http://127.0.0.1:8080
ENV API_URL=${API_URL}

RUN --mount=type=cache,target=/app/.next/cache npm run build

# ==========================================
# 3. 运行环境 (Runner): 合并为一个镜像
# ==========================================
FROM node:20-alpine AS runner

LABEL org.opencontainers.image.title="EcoHub All-in-One" \
      org.opencontainers.image.description="EcoHub All-in-One single image containing both Go server and Next.js web." \
      org.opencontainers.image.source="https://github.com/fe-spark/EcoHub"

ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    TZ=Asia/Shanghai \
    PORT=8080 \
    API_URL=http://127.0.0.1:8080

RUN apk add --no-cache ca-certificates tzdata supervisor

WORKDIR /app

# 拷贝 Go 服务二进制文件及迁移工具
COPY --from=server-builder /out/main /app/server/main
COPY --from=server-builder /out/migrate_match_keys /usr/local/bin/migrate_match_keys
COPY --from=server-builder /out/migrate_slave_playlist_keys /usr/local/bin/migrate_slave_playlist_keys
RUN chmod +x /usr/local/bin/migrate_match_keys /usr/local/bin/migrate_slave_playlist_keys && \
    ln -s /usr/local/bin/migrate_match_keys /app/migrate_match_keys && \
    ln -s /usr/local/bin/migrate_match_keys /app/server/migrate_match_keys && \
    ln -s /usr/local/bin/migrate_slave_playlist_keys /app/migrate_slave_playlist_keys && \
    ln -s /usr/local/bin/migrate_slave_playlist_keys /app/server/migrate_slave_playlist_keys

# 拷贝 Next.js 产物
COPY --from=web-builder /app/public /app/web/public
COPY --from=web-builder /app/.next/standalone /app/web/
COPY --from=web-builder /app/.next/static /app/web/.next/static

# Supervisord 进程配置
COPY supervisord.conf /etc/supervisord.conf
COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh

# Go 服务与 Next.js 以非 root 用户（基础镜像自带的 node，uid 1000）运行；
# supervisord 仍以 root 启动以便切换用户、修正挂载目录权限。uid 1000 通常就是宿主机第一个普通用户，挂载目录无需改属主
RUN mkdir -p /app/static/upload /app/server/logs /app/web/.next/cache && \
    chown -R node:node /app/static /app/server /app/web/.next && \
    chmod +x /usr/local/bin/docker-entrypoint.sh

EXPOSE 3000 8080

ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
CMD ["/usr/bin/supervisord", "-c", "/etc/supervisord.conf"]
