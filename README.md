<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="web/packages/frontend/assets/miuno/brand/wordmark-white.svg">
    <img src="web/packages/frontend/assets/miuno/brand/wordmark.svg" width="300" alt="Miuno">
  </picture>
</h1>

<p align="center"><strong>Your own corner of the social web.</strong></p>
<p align="center"><b>English</b> · <a href="README.zh-CN.md">简体中文</a></p>
<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="https://github.com/PaloMiku/Miuno/releases">Releases</a> ·
  <a href="#developer-guide">Developer guide</a> ·
  <a href="https://github.com/PaloMiku/Miuno/issues">Issues</a>
</p>

Miuno is a self-hosted social server with a built-in web client. Run a community on your own domain, give it a set of custom emoji, and decide who can join. Through **ActivityPub**, members can follow people on other servers and reply to their posts from the same timeline.

Imagine a neighborhood photo club. Sunday’s shots go in a channel, a birder on another server identifies the owl, and the club draws a name for the last spot on next week’s walk. The conversation can travel while the giveaway stays local.

## Life on Miuno

| What you want to do | How it works |
| --- | --- |
| Follow a subject | Set up an **Antenna** with keywords to include and exclude. Give night photography its own feed. |
| Give a group a home | Start a **channel** for a recurring topic, share photos in a gallery, or take the conversation into chat. |
| Make the place yours | Upload custom emoji for reactions and give members avatar decorations to wear. |
| Run a local giveaway | Set a deadline and winner count in a post. Local members can enter, then verify the draw in their browser. [Draw rules and verification (Chinese)](docs/note-lottery.md) |
| Look after the community | Use invitations and roles to manage access, review reports, and inspect the moderation log. |

## Quick start

> [!IMPORTANT]
> **v0.1.4 supports fresh installations and upgrades from v0.1.3.** Start with an empty PostgreSQL database for a fresh install, or keep the v0.1.3 database and let Miuno apply its migrations on startup. Upgrades from earlier Miuno builds are unsupported.

You’ll need **PostgreSQL** with a dedicated login that owns the database, plus **Redis or Valkey**. The Linux builds target **AMD64** and **ARM64**. Choose one installation path, then follow the shared setup below.

### Install a release

From [GitHub Releases](https://github.com/PaloMiku/Miuno/releases), download the **Full Bundle** for your architecture and its `SHA256SUMS` into an empty directory. The bundle includes the server and web client. The Core Binary is for operators who supply their own matching web assets.

For Linux AMD64 on v0.1.4, run the following commands. Substitute the exact archive name for other builds.

```sh
sha256sum --ignore-missing -c SHA256SUMS &&
tar -xzf miuno-v0.1.4-linux-amd64-full.tar.gz &&
./bin/miuno config
```

Stay in the directory containing `bin/` and `frontend/`. In `.config.yaml`, set `frontend.dir` to `./frontend`. The bundle does not include the Fluent Emoji and Twemoji image sets. To serve them, point `frontend.emojiDir` to a directory containing both `fluent-emoji/` and `twemoji/` (the `built/` directory of `@misskey-dev/emoji-assets`).

### Build from source

Install [Go](go.mod), [Node.js](web/.node-version), and [pnpm](web/package.json) at the versions pinned in the linked files. From the repository root, build the server and stage the web client. The last script writes the web and emoji asset paths to `.config.yaml`.

```sh
OUT=./miuno bash scripts/build.sh
./miuno config
export MIUNO_VERSION="$(bash scripts/version.sh)"
(cd web && pnpm install --frozen-lockfile && pnpm build)
bash scripts/frontend-assets.sh
```

### Start your instance

1. Edit `.config.yaml`. Fill in `db` and `redis`, then uncomment `setupPassword` and set a strong, unique value.
2. Keep `url: http://localhost:3000` for local use. For a public instance, choose your final HTTPS origin before first startup and configure a TLS reverse proxy.
3. Run `./bin/miuno` for the bundle or `./miuno` for a source build. Miuno applies the database schema on startup.
4. Open [localhost:3000](http://localhost:3000) or your configured URL. Use `setupPassword` to create the first administrator.

Keep uploaded files on persistent storage. Monitor liveness at `/healthz` and readiness at `/readyz`. The [Dockerfile](Dockerfile) builds the backend image. Mount the configuration, web client, and emoji assets at runtime. See the [distribution guide](docs/build-distribution.md) for packaging, checksums, and OCI tags.

## Developer guide

The [Go server](cmd/miuno/) and [Vue 3 client](web/) live in this repository. The client uses Miuno v1. You can build and verify both without a separate Misskey checkout.

| Interface | Start here |
| --- | --- |
| Miuno v1 | Use Bearer authentication under `/api/miuno/v1`. Explore `/api/miuno/v1/openapi.json` on a running instance or use the [TypeScript SDK](sdk/typescript/). |
| Misskey compatibility | See `/api.json` for the routes Miuno exposes under `/api`. |
| ActivityPub | Trace incoming requests through the [HTTP handlers](internal/server/federation/) and [federation logic](internal/core/activitypub/). |

Read the [contribution guide](AGENTS.md) and run the local checks from the repository root with `bash scripts/dev.sh`. Use [Issues](https://github.com/PaloMiku/Miuno/issues) for bugs and feature requests. Report vulnerabilities through the [security policy](SECURITY.md).

## License

Miuno is licensed under the [GNU AGPL v3](LICENSE). Backend copyright belongs to Miuno. The inherited client is copyright syuilo and contributors. See the [client notices](web/COPYING) and [client license](web/LICENSE).
