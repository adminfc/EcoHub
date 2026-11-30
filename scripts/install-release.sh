#!/usr/bin/env sh
# EcoHub 安装脚本（源码构建版）
# - 克隆 / 更新源码到 ECOHUB_SRC_DIR（默认 ~/EcoHub-src）
# - 在 ECOHUB_INSTALL_DIR（默认 ~/ecohub）生成 docker-compose.yml 与 .env（首次安装自动生成随机密钥）
# 安装后执行：cd ~/ecohub && docker compose up -d --build
set -eu

repo_url="${ECOHUB_REPO_URL:-https://github.com/adminfc/EcoHub.git}"
repo_ref="${ECOHUB_REPO_REF:-main}"
src_dir="${ECOHUB_SRC_DIR:-$HOME/EcoHub-src}"
install_dir="${ECOHUB_INSTALL_DIR:-$HOME/ecohub}"

need() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "错误：需要先安装 $1。" >&2
    exit 1
  fi
}

need git
need docker

random_hex() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex "$1"
  else
    od -An -N"$1" -tx1 /dev/urandom | tr -d ' \n'
  fi
}

# 1. 源码
if [ -d "$src_dir/.git" ]; then
  echo "更新源码：$src_dir"
  git -C "$src_dir" fetch --quiet origin "$repo_ref"
  git -C "$src_dir" checkout --quiet "$repo_ref"
  git -C "$src_dir" pull --quiet --ff-only origin "$repo_ref"
else
  echo "克隆源码：$repo_url → $src_dir"
  git clone --quiet --branch "$repo_ref" "$repo_url" "$src_dir"
fi
src_dir="$(cd "$src_dir" && pwd)"

# 2. 部署目录
mkdir -p "$install_dir/data/mysql" "$install_dir/data/redis" "$install_dir/data/uploads"
cd "$install_dir"

if [ -f docker-compose.yml ] && ! cmp -s docker-compose.yml "$src_dir/deploy/release/compose.yml"; then
  backup="docker-compose.yml.bak-$(date +%Y%m%d%H%M%S)"
  cp docker-compose.yml "$backup"
  echo "已备份原 docker-compose.yml 为 $backup"
fi
cp "$src_dir/deploy/release/compose.yml" docker-compose.yml

if [ -f .env ]; then
  echo "检测到已有 .env，已保留原配置。"
  if ! grep -q '^ECOHUB_SRC_DIR=.' .env; then
    printf '\nECOHUB_SRC_DIR=%s\n' "$src_dir" >> .env
    echo "已在 .env 中补充 ECOHUB_SRC_DIR=$src_dir"
  fi
else
  sed \
    -e "s#^ECOHUB_SRC_DIR=.*#ECOHUB_SRC_DIR=$src_dir#" \
    -e "s#^JWT_SECRET=.*#JWT_SECRET=$(random_hex 32)#" \
    -e "s#^MYSQL_ROOT_PASSWORD=.*#MYSQL_ROOT_PASSWORD=$(random_hex 16)#" \
    -e "s#^MYSQL_PASSWORD=.*#MYSQL_PASSWORD=$(random_hex 16)#" \
    -e "s#^REDIS_PASSWORD=.*#REDIS_PASSWORD=$(random_hex 16)#" \
    "$src_dir/.env.example" > .env
  chmod 600 .env
  echo "已生成 $install_dir/.env（JWT_SECRET 与数据库密码均为随机值）。"
fi

echo
echo "安装完成。首次启动（会从源码构建镜像，约需几分钟）："
echo "  cd $install_dir && docker compose up -d --build"
echo "以后更新："
echo "  git -C $src_dir pull && cd $install_dir && docker compose up -d --build --no-deps ecohub"
