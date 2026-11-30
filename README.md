<div align="center">

<img src="logo.png" alt="EcoHub" width="120" />

# EcoHub

[![Release](https://img.shields.io/github/v/release/fe-spark/EcoHub)](https://github.com/fe-spark/EcoHub/releases)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Next.js](https://img.shields.io/badge/Next.js-16-black?logo=nextdotjs&logoColor=white)](https://nextjs.org/)
[![MySQL](https://img.shields.io/badge/MySQL-8-4479A1?logo=mysql&logoColor=white)](https://www.mysql.com/)
[![Redis](https://img.shields.io/badge/Redis-7-DC382D?logo=redis&logoColor=white)](https://redis.io/)
[![License](https://img.shields.io/github/license/fe-spark/EcoHub)](./LICENSE)

**自托管影视聚合系统**

中文 | [English](./docs/README_EN.md)

[在线演示](https://eco.fe-spark.cn) · [管理后台](https://eco.fe-spark.cn/manage) · [部署指南](./docs/README-Deploy.md) · [常见问题](./docs/README-FAQ.md) · [交流群组](https://t.me/ecohub_club)

</div>

> **使用须知**  
> EcoHub 不提供、不存储任何影视文件。片源来自使用者自行配置的采集接口。请遵守所在地区的法律法规以及各源站的使用约定，由此产生的风险由使用者自行承担。本项目仅供学习与技术交流。

## 简介

EcoHub 是一款高性能、现代化的全栈多源影视聚合系统。它不仅提供极致流畅的 Web 观影体验，还集成了强大的自动化采集与管理后台，旨在帮助开发者和影视爱好者快速搭建属于自己的私人影视库。

客户端是独立 App 仓库（本项目以 Git Submodule 形式接入在 `app-for-ohos/` 与 `app-for-android/`）：

- **EcoHub for OHOS** (鸿蒙客户端): [fe-spark/EcoHub-for-OHOS](https://github.com/fe-spark/EcoHub-for-OHOS)
- **EcoHub for Android** (安卓客户端): [fe-spark/EcoHub-for-Android](https://github.com/fe-spark/EcoHub-for-Android)（正在适配开发中）


## 在线演示

| 入口 | 地址 |
| --- | --- |
| 前台 | [https://eco.fe-spark.cn](https://eco.fe-spark.cn) |
| 管理后台 | [https://eco.fe-spark.cn/manage](https://eco.fe-spark.cn/manage) |

访客登录使用 `guest` / `guest`。该账号只读，不能保存配置。正式部署请使用自有账号并修改默认密码。

> **网络提示**：官方网站因海外服务商不支持移动线路，请使用联通/电信等网络访问。

## 推荐

### 服务器

| 服务商 | 说明 | 链接 |
| --- | --- | --- |
| CloudCone | 1. 演示站点所用服务商<br>2. 高性价比 VPS，磁盘 I/O 不受限 | [前往选购](https://app.cloudcone.com/?ref=14393) |

### 网络服务

| 服务商 | 特点 / 价格 | 链接 |
| --- | --- | --- |
| 良心云 | 低至 2 元/月 <br>新用户注册即获体验流量 | [前往注册](https://xn--9kqz23b19z.com/#/register?code=xAmvfdic) |
| 赔钱机场 | 低至 1.5 元/月 <br>适合高流量与备用需求 | [前往注册](https://xn--mes358aby2apfg.com/register?code=FA4xlzHD&cover=sfw) |
| iKuuu | 老牌稳定机场 <br>新用户注册即获体验流量 | [前往注册](https://ikuuu.top/auth/register?code=Uubm) |

## 快速开始

> 本仓库为自行维护的版本（基于 v2.7.9，含 TVBox 订阅配置、观看密码、直播频道等功能），**从源码构建部署**，不使用上游发布镜像。
> 上游 v3 与 v2 数据库不兼容，请勿使用后台的「立即升级」（部署配置已不再挂载 `docker.sock`，该功能会自动隐藏）。

要求 Docker 20+、Compose 2+、git，建议配置不低于 2 核 2 GB 内存（首次构建需要约 2 GB 空闲内存）。

### 1. 安装

```bash
curl -fsSL https://raw.githubusercontent.com/adminfc/EcoHub/main/scripts/install-release.sh | sh
```

脚本会：

- 把源码克隆到 `~/EcoHub-src`（可用 `ECOHUB_SRC_DIR` 修改）
- 在 `~/ecohub`（可用 `ECOHUB_INSTALL_DIR` 修改）生成 `docker-compose.yml` 与 `.env`，**`JWT_SECRET` 与 MySQL / Redis 密码自动生成随机值**

<details>
<summary>手动安装（不使用脚本）</summary>

```bash
git clone https://github.com/adminfc/EcoHub.git ~/EcoHub-src
mkdir -p ~/ecohub/data/{mysql,redis,uploads} && cd ~/ecohub
cp ~/EcoHub-src/deploy/release/compose.yml docker-compose.yml
cp ~/EcoHub-src/.env.example .env && chmod 600 .env
```

编辑 `.env`：`ECOHUB_SRC_DIR` 填源码目录的绝对路径；`JWT_SECRET` 填 `openssl rand -hex 32` 的输出；MySQL / Redis 密码填随机字符串。留空或使用公开默认值时服务会拒绝启动。

</details>

### 2. 启动

```bash
cd ~/ecohub && docker compose up -d --build
```

首次会从源码构建镜像，需要几分钟。

| 地址 | 说明 |
| --- | --- |
| `http://<主机>:3000` | 前台 |
| `http://<主机>:3000/manage` | 管理后台 |
| `http://<主机>:3000/api/provide/app` | 客户端（[EcoHub for OHOS](https://github.com/fe-spark/EcoHub-for-OHOS) / [EcoHub for Android](https://github.com/fe-spark/EcoHub-for-Android)）软件源地址 |
| `http://<主机>:3000/api/provide/tvbox` | TVBox / 影视仓 订阅地址 |
| `http://<主机>:3000/api/provide/vod` | MacCMS 兼容接口 |

默认账号：`admin` / `admin`。对外部署前须立即修改默认密码（登录有失败次数限制，但默认密码仍可被直接猜中）。

安装完成后前台无数据，属预期行为。须在管理后台 **采集中心** 完成全量采集并发布后，前台才会展示影片。

### 3. 更新与重新部署

代码有改动（`git pull` 或本地修改）后，一条命令完成构建与重启，MySQL / Redis 不受影响：

```bash
git -C ~/EcoHub-src pull && cd ~/ecohub && docker compose up -d --build --no-deps ecohub
```

构建使用源码目录的**当前文件**（包括未提交的改动），部署前请确认 `git status` 干净。

如需保留回滚点，部署前先给当前镜像打标签：

```bash
docker tag ecohub:local ecohub:prev-$(date +%Y%m%d)
```

新版本有问题时切回：

```bash
docker tag ecohub:prev-<日期> ecohub:local && cd ~/ecohub && docker compose up -d --no-deps ecohub
```

（镜像名默认为 `ecohub:local`，可在 `.env` 中用 `ECOHUB_IMAGE` 修改；不再需要的回滚镜像用 `docker rmi` 删除。）

### 安全与性能建议

- 生产环境建议通过 Nginx / 1Panel 配置反向代理与 HTTPS。不对公网暴露裸端口时，把 `docker-compose.yml` 中的端口写成 `127.0.0.1:3000:3000`；TVBox 等客户端也走 3000 端口时，可注释掉 `18080` 端口映射。
- 内存充足时在 `.env` 设置 `MYSQL_INNODB_BUFFER_POOL_SIZE`（如 16 GB 内存设为 `2G`），可明显加快未缓存的列表与详情请求；也可在 compose 中为各服务加 `mem_limit`。
- 订阅密钥（观看密码）建议 12 位以上。

Telegram 通知在管理后台 **系统设置 → 通知配置** 中填写。境内服务器访问 Telegram 时经常出现超时，可在 `.env` 中设置 `TG_PROXY=http://host.docker.internal:7890`。详见 [server/docs/notify.md](./server/docs/notify.md)。

## 本地开发

请先在本地启动 MySQL 8 与 Redis 7。后端与前端需两个终端，均从仓库根目录执行。

API：

```bash
cd server
cp .env.example .env
go run ./cmd/server
```

Web：

```bash
cd web
cp .env.example .env.local
npm install
npm run dev
```

前台 `http://127.0.0.1:3000`，后台 `/manage`，API `http://127.0.0.1:8080`。[服务端](./server/README.md) · [前端](./web/README.md)

## 文档

| 文档 | 内容 |
| --- | --- |
| [部署指南](./docs/README-Deploy.md) | 1Panel、手动部署、反向代理、环境变量（发布镜像相关内容为上游版本，本仓库以上文源码部署为准） |
| [常见问题](./docs/README-FAQ.md) | 空站、采集、缓存、登录 |
| [版本说明](./docs/RELEASE.md) | 变更记录、镜像 tag |
| [服务端](./server/README.md) / [前端](./web/README.md) | 环境变量、接口、本地启动 |
| [English](./docs/README_EN.md) | English overview |

## 交流社区

- Telegram 交流群：[https://t.me/ecohub_club](https://t.me/ecohub_club)

---

[PolyForm Noncommercial 1.0.0](./LICENSE) · [fe-spark/EcoHub](https://github.com/fe-spark/EcoHub) · [Issues](https://github.com/fe-spark/EcoHub/issues) · [Telegram Group](https://t.me/+6O6MiUdVSOplNjQ0)
