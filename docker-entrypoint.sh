#!/bin/sh
# 挂载进来的上传目录通常属于宿主机 root；启动时交给运行服务的 node 用户（uid 1000），确保可写
set -e
for dir in /app/static/upload /app/server/logs; do
  mkdir -p "$dir"
  if [ "$(stat -c %U "$dir")" != "node" ]; then
    chown -R node:node "$dir"
  fi
done
exec "$@"
