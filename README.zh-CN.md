<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="web/packages/frontend/assets/miuno/brand/wordmark-white.svg">
    <img src="web/packages/frontend/assets/miuno/brand/wordmark.svg" width="300" alt="Miuno">
  </picture>
</h1>

<p align="center"><strong>用自己的域名，开一间和世界相通的小站。</strong></p>
<p align="center"><a href="README.md">English</a> · <b>简体中文</b></p>
<p align="center">
  <a href="https://github.com/PaloMiku/Miuno/releases">下载发布版</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#部署方式">部署方式</a> ·
  <a href="#升级与迁移">升级与迁移</a> ·
  <a href="#开发指南">开发指南</a>
</p>

**Miuno 是一款自带网页客户端的自托管联邦社交服务器。** 你可以用自己的域名开站，决定谁能加入、谁来管理。成员在本站就能关注其他 **ActivityPub** 站点的账号，在同一条时间线上阅读和回复远端帖子。

| 社区里的日常 | 在 Miuno 里怎么做 |
| --- | --- |
| 追踪话题 | 用「天线」设置关键词和排除词，把散落在时间线上的讨论收进一处。 |
| 分享作品 | 为长期话题开设频道，在图库展示照片，和成员聊天。 |
| 打造社区风格 | 上传自定义表情，用表情回应帖子，给头像添加挂件。 |
| 管理成员 | 发放邀请，按角色分配权限，处理举报，通过审核日志回看操作。 |

## 快速开始

首次安装推荐使用 **Full Bundle**，内含 Go 服务端和编译好的网页客户端。官方发布包支持 **Linux AMD64 和 ARM64**。准备好一个由专用账号拥有的空 **PostgreSQL** 数据库，以及可访问的 **Redis 或 Valkey** 服务。

> [!IMPORTANT]
> 公网站点请在首次启动前确定最终的 HTTPS 域名，并配置支持 WebSocket 的 TLS 反向代理。`url` 会用于联邦身份。下面的 `localhost` 示例仅供本机体验。

### 1. 下载并校验

从[发布页](https://github.com/PaloMiku/Miuno/releases)下载同一版本的完整包和 `SHA256SUMS`，放进空目录。下面以 v0.1.4 为例，按下载的文件调整 `version` 和 `arch`。`uname -m` 显示 `x86_64` 时选 `amd64`，显示 `aarch64` 时选 `arm64`。

```sh
version=v0.1.4
arch=amd64
bundle="miuno-$version-linux-$arch-full.tar.gz"
awk -v file="$bundle" '$2 == file' SHA256SUMS | sha256sum -c - &&
  tar -xzf "$bundle" &&
  ./bin/miuno config
```

确认校验输出为 `OK`。后续命令都在含有 `bin/`、`frontend/` 和新生成的 `.config.yaml` 的目录运行。使用容器请转到 [Docker Compose](#docker-compose)。

### 2. 配置站点

编辑 `.config.yaml`，按下例修改已有字段。将注释里的前端设置合并到同一个 `frontend` 节点，替换两个密码占位符。完整选项见[配置模板](internal/config/template.go)。

```yaml
url: http://localhost:3000
host: localhost
port: 3000

db:
  host: localhost
  port: 5432
  db: miuno
  user: miuno
  pass: "REPLACE_WITH_DATABASE_PASSWORD"

redis:
  host: localhost
  port: 6379

setupPassword: "REPLACE_WITH_UNIQUE_SETUP_SECRET"

frontend:
  dir: ./frontend

drive:
  folder: ./files/
```

- **访问地址**由 `url` 指定，`host` 和 `port` 控制进程监听的位置。代理应将请求转发到这个监听地址。
- **上传文件**默认保存在本地。请让运行账号能写入 `drive.folder`，并将它放在持久存储上。也可配置 S3、WebDAV、SFTP 或 FTPS，配置文件中的存储设置优先于管理页面。
- **视频缩略图**依赖运行环境中的 FFmpeg。未安装时，视频会显示文件类型图标。
- **表情图片**需单独准备。完整包未附带 Fluent Emoji 和 Twemoji。将 `frontend.emojiDir` 指向同时包含 `fluent-emoji/` 和 `twemoji/` 的目录，例如 `@misskey-dev/emoji-assets` 的 `built/`。
- **内置人机验证**：内置 Cap 兼容挑战服务的待验证挑战与已通过令牌保存在单个进程的内存中。请运行单实例，或为 `/cap/` 路由配置会话粘性；也可以在后台填写外部 Cap 服务器。难度与有效期等设置见[配置模板](internal/config/template.go)中的 `captcha` 段。

### 3. 启动并创建管理员

```sh
./bin/miuno
```

首次启动会在空数据库中安装[快照](schema/snapshot.sql)，并执行后续迁移。已有实例只应用待执行的迁移。打开 [http://localhost:3000](http://localhost:3000) 或你配置的公网地址，输入 `setupPassword` 创建首个管理员。完成后可从配置文件移除该字段。

在另一个终端检查服务。第一条命令确认进程能响应，第二条确认实例已就绪。

```sh
curl -fsS http://localhost:3000/healthz
curl -fsS http://localhost:3000/readyz
```

<details>
<summary><strong>启动后打不开页面，或就绪检查失败？</strong></summary>

| 现象 | 优先检查 |
| --- | --- |
| `/healthz` 无响应 | 查看启动日志，核对监听地址、端口和反向代理的转发目标。 |
| `/readyz` 报 `postgres` 或 `redis` | 从服务运行环境检查数据库连接、账号权限和队列地址。单独配置队列时核对 `redisForJobQueue`。 |
| `/readyz` 报 `frontend` 或页面空白 | 确认 `frontend.dir` 下能读到 `vite/manifest.json` 和 `vite/loader/boot.js`，检查进程工作目录。 |
| `/readyz` 报 `background` | 查看服务日志中的后台任务错误。 |
| 页面正常但表情缺图 | 检查 `frontend.emojiDir` 的两个资源子目录及读取权限。 |

可在本机运行 `./bin/miuno check` 检查依赖。输出可能包含数据库连接凭据，分享前请脱敏。

</details>

## 部署方式

| 方式 | 适用场景 | 前端目录 |
| --- | --- | --- |
| [Full Bundle](#快速开始) | 一台主机直接运行服务端和网页客户端 | `./frontend` |
| Core Binary | 自行提供配套的网页资源 | `frontend.dir` 指向资源根目录 |
| [Docker Compose](#docker-compose) | 用容器管理服务进程，外接数据库和缓存 | 容器内 `/opt/miuno/frontend` |
| [源码构建](#源码构建) | 修改 Go 服务端或 Vue 客户端 | 脚本默认写入 `frontend/dist/` |

### Docker Compose

[官方镜像](Dockerfile)只包含服务端。[Compose 示例](distribution/compose.example.yaml)启动一个 Miuno 服务，需另备 PostgreSQL 和 Redis 或 Valkey。从已解压的完整包目录开始，首次部署执行以下命令。

```sh
cp compose.example.yaml compose.yaml
cp config.example.yaml config.yaml
mkdir -p files
```

1. 编辑 [`config.yaml`](distribution/config.example.yaml)，填写 `url`、`db`、`redis`，添加顶层 `setupPassword`。数据库和缓存地址要能从容器内访问。保留 `host: 0.0.0.0` 和 `frontend.dir: /opt/miuno/frontend`。
2. 示例将宿主机的 `config.yaml` 挂载到 `/app/.config.yaml`。确保容器用户 `65532:65532` 能读取配置和 `frontend/`，能写入 `files/`。如需表情图片，另挂载资源目录并填写容器内路径。
3. 示例默认发布主机的 3000 端口。仅供同机反向代理访问时，将端口映射改为 `127.0.0.1:3000:3000`。在 Compose 的 `.env` 中将 `MIUNO_VERSION` 设为与前端一致的标签，例如 `v0.1.4`，再启动服务。

```sh
docker compose up -d
docker compose logs -f miuno
```

按上面的[启动指引](#3-启动并创建管理员)完成管理员创建和就绪检查。[分发指南](docs/build-distribution.md)介绍了产物清单、校验和与镜像标签。

### 源码构建

当前分支使用 [Go 1.27.5](go.mod)、[Node.js 26.15.1](web/.node-version) 和 [pnpm 12.11.2](web/package.json)。在仓库根目录逐步执行，任一步失败请先处理错误。

```sh
export MIUNO_VERSION="$(bash scripts/version.sh)"
bash scripts/build.sh
./bin/miuno config
(cd web && pnpm install --frozen-lockfile && pnpm build)
bash scripts/frontend-assets.sh
```

最后一步整理客户端、嵌入页和 Service Worker，更新 `.config.yaml` 中的前端路径，并在找到表情资源时写入其路径。保留脚本生成的 `frontend` 设置，按[配置站点](#2-配置站点)填写其余字段，再运行 `./bin/miuno`。

## 升级与迁移

**升级已有 Miuno 实例**时，v0.1.4 支持从 v0.1.2 及之后的版本升级。更早的构建不在支持范围内。其他目标版本请先阅读对应的[发布说明](https://github.com/PaloMiku/Miuno/releases)。

1. 停止写入，备份 PostgreSQL、配置和上传文件，确认备份可恢复。
2. 在新目录校验并解压目标版本。同步更新服务端和前端，沿用现有配置，确保相对路径仍指向原来的持久存储。
3. 启动时 Miuno 会在已安装的结构之上应用待执行的[编号迁移](migrations/)。确认 `/readyz` 通过，登录后检查旧帖和附件再恢复流量。

**从其他项目迁入**时，请准备独立的 Miuno 空库，在创建管理员之前执行导入。先让 `.config.yaml` 指向目标库，将 `SOURCE_DSN` 设为源库的 PostgreSQL 连接地址。以下示例仅初始化目标结构并预览复制计划。

```sh
./bin/miuno -migrate-only
./bin/miuno migrate-from -profile misskey -from "$SOURCE_DSN" -dry-run
```

支持 `misskey`、`sharkey`、`iceshrimp-js` 和 `firefish`。核对[迁移兼容说明](docs/migration-compatibility.md)和计划中跳过的表与字段，确认后去掉 `-dry-run` 执行复制并检查校验报告。另行迁移上传文件，保留源站备份。

## 与 Misskey 的关系

Miuno 是独立项目，与 [Misskey](https://github.com/misskey-dev/misskey) 无隶属关系。网页客户端和客户端库派生自 Misskey，服务端用 Go 独立实现。构建与验证都只需本仓库。

| 范围 | Miuno 的实现与兼容边界 |
| --- | --- |
| 联邦 | 通过 ActivityPub 与其他站点互通，验证 HTTP 签名，持久化投递任务并在失败时重试。 |
| 网页客户端 | 内置客户端的业务操作调用 Miuno v1，流式连接和 MiAuth 各用自己的路由。直接连接其他服务端时，Miuno 专有功能可能不可用。 |
| 第三方应用 | 提供 `/api.json` 列出的 Misskey 兼容接口。已下线的 Mastodon HTTP、OAuth 和流式路由返回 404。 |
| 数据 | 导入工具按来源处理结构差异。分支独有的表和字段可能只保留在源库。 |

## 开发指南

新应用建议从 **Miuno v1** 入手。运行实例后，可直接读取两份接口描述，核对目标版本实际提供的操作。

```sh
curl -fsS http://localhost:3000/api/miuno/v1/openapi.json -o miuno-v1.json
curl -fsS http://localhost:3000/api.json -o misskey-compat.json
```

| 开发方向 | 代码入口 |
| --- | --- |
| Miuno v1 | `/api/miuno/v1` 使用 Bearer 认证。由[操作注册表](internal/server/api/registry.go)定义接口，提供 OpenAPI 3.1 和生成的 [TypeScript SDK](sdk/typescript/src/miuno.ts)。 |
| 服务端 | [命令行](cmd/miuno/)启动服务，[应用层](internal/app/)组装依赖，[传输层](internal/server/)处理请求，[核心层](internal/core/)实现业务规则。 |
| 数据与搜索 | PostgreSQL、pgx 和 [sqlc 查询](sql/)，Redis 或 Valkey 负责缓存与队列，可选 Meilisearch。 |
| 联邦 | [HTTP 处理与签名](internal/server/federation/) · [ActivityPub 逻辑](internal/core/activitypub/) · [投递队列](internal/core/queue/) |
| 客户端 | [Vue 3、TypeScript 和 Vite](web/packages/frontend/src/) · [翻译](web/locales/) · [客户端开发指南](web/AGENTS.md) |

完成[源码构建](#源码构建)后，从仓库根目录运行以下检查。`dev.sh` 包括接口契约、生成文件、前端 lint、Go 构建和 vet。`--fast` 跳过前端 lint。前端类型检查单独运行。

```sh
bash scripts/dev.sh
(cd web && pnpm --filter frontend typecheck)
```

请先阅读[贡献指南](AGENTS.md)和[接口约定](internal/server/AGENTS.md)。使用 [Issues](https://github.com/PaloMiku/Miuno/issues) 提交问题或建议。发现安全漏洞请按[安全政策](SECURITY.md)私下报告。

## 许可证

Miuno 采用 [GNU AGPL v3](LICENSE) 许可证。后端版权归 Miuno 所有，沿用的客户端代码版权归 syuilo 及贡献者所有，详见[客户端版权声明](web/COPYING)和[客户端许可证](web/LICENSE)。
