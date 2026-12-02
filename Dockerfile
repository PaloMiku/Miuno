# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
#
# 构建 Miuno 的镜像。
#
# 两段：第一段有工具链，第二段只有二进制。最终层用 distroless 的 static 变体，
# 它带着 CA 证书与 tzdata 而没有 shell —— 联邦要求出站 HTTPS 的证书校验，
# 缺了证书根，投递会在运行期才失败，而那种失败在容器里很难看出来。
#
# 为什么不用 alpine：alpine 的 musl 与 distroless 的 glibc 对 Go 的二进制都无所谓
# （纯 Go 静态链接），但 alpine 带 shell 与包管理器，等于给一个只需要联网的进程
# 一份可以执行任意命令的能力。distroless 的 static 变体把这份能力去掉。
#
# 构建：
#     docker build --build-arg VERSION=$(bash scripts/version.sh) \
#       --build-arg COMMIT=$(git rev-parse HEAD) -t miuno .
#
# 运行（绑定 .config.yaml 与数据库，本机 PG/Redis）：
#     docker run --rm -p 3000:3000 \
#         -v "$PWD/.config.yaml:/app/.config.yaml:ro" \
#         --network host miuno
#
# 实例的观测端口（9464 pprof / 9465 expvar / 9466 metrics）默认关闭，由
# `.config.yaml` 的 `profile.addr` / `profile.varsAddr` / `metrics.addr` 打开；
# 打开时请让它们留在容器的 loopback 上，或另开一份仅运维可读的网络。

# ---------------------------------------------------------------------------
# 第一段：构建
# ---------------------------------------------------------------------------
FROM golang:1.26.11-bookworm AS build

# 版本来自仓库的 tag，而不是树里的常量。构建上下文里没有 .git（见 .dockerignore），
# 所以 tag 由外面传进来：
#
#     docker build --build-arg VERSION=$(bash scripts/version.sh) -t miuno .
#
# 不传时二进制报的是开发版本，而不是一个看起来像发布的版本。
ARG VERSION=0.0.1-dev
ARG COMMIT=unknown

# CGO_ENABLED=0 是最终层能用 distroless static 的前提，也让 `go build` 不去找
# 系统的 C 工具链。这个仓库没有一处 `import "C"`，所以静态链接不改变行为。
ENV CGO_ENABLED=0 \
    GOOS=linux

WORKDIR /src

# 先只拷依赖清单：源码变了不必重下模块，这一层的缓存能一直命中。
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# -trimpath 把构建机器的路径从二进制里去掉：pprof 的栈与 panic 的路径会带
# 上 /src/internal/... 而不是 /home/someone/miuno/internal/...，同一个 commit
# 在两台机器上构建出的二进制因此一致。
#
# -ldflags "-s -w" 去掉符号表与调试信息。pprof 需要符号表才能把地址解成函数名，
# 但那种需求属于开发期的本机构建，生产镜像里没有 pprof 的端口被打开；
# 需要可读栈的镜像请去掉这两个参数重建。
RUN MIUNO_STRIP=1 MIUNO_VERSION="$VERSION" MIUNO_COMMIT="$COMMIT" OUT=/out/miuno bash scripts/build.sh

# ---------------------------------------------------------------------------
# 第二段：运行
# ---------------------------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot

ARG VERSION=0.0.1-dev
ARG COMMIT=unknown
LABEL org.opencontainers.image.title="Miuno" \
      org.opencontainers.image.version="$VERSION" \
      org.opencontainers.image.revision="$COMMIT"

# 实例的默认监听端口。上游 backend 也是 3000。
EXPOSE 3000

WORKDIR /app

COPY --from=build /out/miuno /app/miuno

# 前端构建产物与 emoji 资产在运行期由 `.config.yaml` 的 `frontend.dir` /
# `frontend.emojiDir` 指名，不烘进镜像：它们来自另一个仓库的构建，跟着镜像走
# 会让镜像的每一次重建都等前端。运行镜像时把这两个目录挂进来。
#
# 同理，`.config.yaml` 不进镜像。

# nonroot 变体已经带着用户 65532:65532，这里再写一次是为了让读这份文件的人
# 不必去查基础镜像：进程不以 root 跑，挂载进去的目录需要这个 uid 可读。
USER nonroot:nonroot

ENTRYPOINT ["/app/miuno"]
