<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="web/packages/frontend/assets/miuno/brand/wordmark-white.svg">
    <img src="web/packages/frontend/assets/miuno/brand/wordmark.svg" width="300" alt="Miuno">
  </picture>
</h1>

<p align="center"><strong>用自己的域名，开一间和世界相通的小站。</strong></p>
<p align="center"><a href="README.md">English</a> · <b>简体中文</b></p>
<p align="center">
  <a href="#快速开始">快速开始</a> ·
  <a href="https://github.com/PaloMiku/Miuno/releases">下载发布版</a> ·
  <a href="#开发指南">开发指南</a> ·
  <a href="https://github.com/PaloMiku/Miuno/issues">问题反馈</a>
</p>

Miuno 是一款自带网页客户端的开源联邦社交服务器。你可以用自己的域名搭建社区，决定如何接纳新成员，上传只有自己人看得懂的表情。通过 **ActivityPub**，大家还能直接在本站关注其他站点的朋友，在时间线上读帖、回帖。

比如，你和朋友办了个街区摄影社。周日扫街的照片发进频道，照片里那只叫不出名字的猫头鹰，恰好被外站的鸟友认了出来。下周采风还剩一个名额？发条抽奖帖，留给站里的伙伴。

## 在 Miuno 玩什么

| 想做的事 | 可以这样玩 |
| --- | --- |
| 追一个话题 | 用**天线**设置想看和排除的关键词，给「夜景摄影」单独开一条时间线。 |
| 找到同好 | 为长期话题开个**频道**，把作品放进图库，也可以约上朋友一起聊天。 |
| 给小站添点个性 | 把社群里的梗做成自定义表情，用来回应帖子，给成员的头像加上专属挂件。 |
| 办一场站内抽奖 | 发帖时选好截止时间和中奖人数。仅本站用户可以报名，开奖后能在浏览器里验证结果。[查看抽奖规则与验证方式](docs/note-lottery.md) |
| 打理社区 | 用邀请和角色管理成员权限，处理举报，通过审核日志回看管理操作。 |

## 快速开始

> [!IMPORTANT]
> **v0.1.4 支持全新安装与从 v0.1.3 升级。** 全新安装请使用空的 PostgreSQL 数据库；已有 v0.1.3 数据库可直接保留，Miuno 会在启动时应用迁移。不支持从更早的 Miuno 构建升级。

准备好 **PostgreSQL**，为 Miuno 创建一个拥有该数据库的专用账号，再启动 **Redis 或 Valkey**。Linux 发布构建面向 **AMD64** 和 **ARM64**。下面两种安装方式任选一种，完成后继续「启动实例」。

### 安装发布版

在 [GitHub Releases](https://github.com/PaloMiku/Miuno/releases) 下载对应架构的**完整包（Full Bundle）**和同一版本的 `SHA256SUMS`，放进一个空目录。完整包包含服务端和网页客户端。如果你会自行提供配套的网页资源，也可以选择仅含服务端的 Core Binary。

以 Linux AMD64 的 v0.1.4 为例，其他版本或架构请替换为实际下载的文件名。

```sh
sha256sum --ignore-missing -c SHA256SUMS &&
tar -xzf miuno-v0.1.4-linux-amd64-full.tar.gz &&
./bin/miuno config
```

留在包含 `bin/` 和 `frontend/` 的目录中，将 `.config.yaml` 里的 `frontend.dir` 设为 `./frontend`。完整包未附带 Fluent Emoji 和 Twemoji 图片。如需提供这两套表情，请将 `frontend.emojiDir` 指向同时包含 `fluent-emoji/` 和 `twemoji/` 的目录，即 `@misskey-dev/emoji-assets` 的 `built/` 目录。

### 从源码构建

按仓库指定的版本安装 [Go](go.mod)、[Node.js](web/.node-version) 和 [pnpm](web/package.json)。在仓库根目录运行以下命令。最后一步会把网页客户端和表情资源的路径写入 `.config.yaml`。

```sh
OUT=./miuno bash scripts/build.sh
./miuno config
export MIUNO_VERSION="$(bash scripts/version.sh)"
(cd web && pnpm install --frozen-lockfile && pnpm build)
bash scripts/frontend-assets.sh
```

### 启动实例

1. 编辑 `.config.yaml`，填写 `db` 和 `redis` 连接信息。取消 `setupPassword` 的注释，为首次设置指定一个独立的强密码。
2. 本地体验可保留 `url: http://localhost:3000`。若要公开运营，请在首次启动前填入最终的 HTTPS 地址，并配置支持 TLS 的反向代理。
3. 完整包运行 `./bin/miuno`，源码构建运行 `./miuno`。Miuno 会在启动时自动应用数据库结构。
4. 打开 [localhost:3000](http://localhost:3000) 或配置好的站点地址，使用 `setupPassword` 创建首位管理员。

请将上传文件保存在持久化存储中。可通过 `/healthz` 检查服务是否存活，通过 `/readyz` 检查服务是否就绪。[Dockerfile](Dockerfile) 构建的是后端镜像，运行时需挂载配置、网页客户端和表情资源。打包方式、校验和与 OCI 镜像标签见[构建与分发指南](docs/build-distribution.md)。

## 开发指南

[Go 服务端](cmd/miuno/)和 [Vue 3 客户端](web/)都在本仓库中。内置客户端使用 Miuno v1 API。构建和验证整个项目无需另行检出 Misskey 源码。

| 接口 | 从这里开始 |
| --- | --- |
| Miuno v1 | 在 `/api/miuno/v1` 下使用 Bearer 认证。可访问运行中实例的 `/api/miuno/v1/openapi.json`，或使用 [TypeScript SDK](sdk/typescript/)。 |
| Misskey 兼容接口 | 查看实例的 `/api.json`，了解 Miuno 在 `/api` 下提供的兼容路由。 |
| ActivityPub | 从 [HTTP 请求处理](internal/server/federation/)到[联邦业务逻辑](internal/core/activitypub/)，了解跨站互动的处理流程。 |

参与开发前请阅读[贡献指南](AGENTS.md)，在仓库根目录执行 `bash scripts/dev.sh` 进行本地检查。一般问题和功能建议请提交到 [Issues](https://github.com/PaloMiku/Miuno/issues)。安全漏洞请按[安全政策](SECURITY.md)报告。

## 许可证

Miuno 采用 [GNU AGPL v3](LICENSE) 许可证。后端版权归 Miuno 所有，沿用的客户端代码版权归 syuilo 及贡献者所有。详见[客户端版权声明](web/COPYING)和[客户端许可证](web/LICENSE)。
