<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="web/packages/frontend/assets/miuno/brand/wordmark-white.svg">
    <img src="web/packages/frontend/assets/miuno/brand/wordmark.svg" width="300" alt="Miuno">
  </picture>
</h1>

<p align="center"><strong>Your own corner of the social web.</strong></p>
<p align="center"><b>English</b> · <a href="README.zh-CN.md">简体中文</a></p>
<p align="center">
  <a href="https://github.com/PaloMiku/Miuno/releases">Releases</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#deployment-options">Deployment</a> ·
  <a href="#upgrades-and-imports">Upgrades and imports</a> ·
  <a href="#developer-guide">Developer guide</a>
</p>

**Miuno is a self-hosted social server with a built-in web client.** Run a community on your own domain, choose who can join and give moderators the permissions they need. Members can follow people on other **ActivityPub** servers and read and reply to their posts in the same timeline.

| Around the community | What you can do in Miuno |
| --- | --- |
| Follow a topic | Set keywords and exclusions in an antenna to collect related posts in a custom timeline. |
| Share work | Open a channel for an ongoing discussion, publish photos in the gallery and chat with members. |
| Make it yours | Upload custom emoji, react to posts and add decorations to avatars. |
| Moderate the instance | Issue invitations, assign roles, handle reports and review actions in the audit log. |

## Quick start

For a first installation, choose the **Full Bundle**. It includes the Go server and a prebuilt web client for **Linux AMD64 or ARM64**. Prepare an empty **PostgreSQL** database owned by a dedicated login and a reachable **Redis or Valkey** service.

> [!IMPORTANT]
> For a public instance, choose the final HTTPS domain before first startup and configure a TLS reverse proxy with WebSocket support. Miuno uses `url` for federated identities. The `localhost` example below is for local use.

### 1. Download and verify

Download the Full Bundle and `SHA256SUMS` from the same [release](https://github.com/PaloMiku/Miuno/releases) into an empty directory. This example uses v0.1.5. Match `version` and `arch` to your download. If `uname -m` prints `x86_64`, choose `amd64`. For `aarch64`, choose `arm64`.

```sh
version=v0.1.5
arch=amd64
bundle="miuno-$version-linux-$arch-full.tar.gz"
awk -v file="$bundle" '$2 == file' SHA256SUMS | sha256sum -c - &&
  tar -xzf "$bundle" &&
  ./bin/miuno config
```

Look for `OK` in the checksum output. Stay in the directory containing `bin/`, `frontend/` and the newly generated `.config.yaml`. For containers, continue with [Docker Compose](#docker-compose).

### 2. Configure the instance

Edit the existing fields in `.config.yaml` using this example. Combine the commented frontend settings under one `frontend` key and replace both password placeholders. See the [configuration template](internal/config/template.go) for more options.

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

- **Public address.** Set `url` to the address visitors use. Point your reverse proxy at the listener defined by `host` and `port`.
- **Uploads.** Give the service account write access to `drive.folder` on persistent storage. You can also configure S3, WebDAV, SFTP or FTPS. Storage settings in the file take precedence over the admin panel.
- **Video thumbnails.** Install FFmpeg in the server environment to generate thumbnails. Without it, the client displays a file type icon.
- **Emoji images.** The bundle omits Fluent Emoji and Twemoji. Set `frontend.emojiDir` to a directory containing both `fluent-emoji/` and `twemoji/`, such as the `built/` directory of `@misskey-dev/emoji-assets`.
- **Built-in CAPTCHA.** The built-in Cap-compatible challenge service keeps pending challenges and verified tokens in the memory of one process. Run one instance or route `/cap/` with sticky sessions, or configure an external Cap server in the administration. See `captcha` in the [configuration template](internal/config/template.go) for difficulty and lifetime settings.

### 3. Start and create an administrator

```sh
./bin/miuno
```

On first startup, Miuno installs the [snapshot](schema/snapshot.sql) into an empty database and runs any later migrations. Existing instances apply only pending migrations. Open [http://localhost:3000](http://localhost:3000) or your public URL and use `setupPassword` to create the first administrator. You can then remove that field from the configuration.

In another terminal, check that the process responds and that the instance is ready to serve requests.

```sh
curl -fsS http://localhost:3000/healthz
curl -fsS http://localhost:3000/readyz
```

<details>
<summary><strong>Blank page or failed readiness check?</strong></summary>

| Symptom | Where to look first |
| --- | --- |
| No response from `/healthz` | Check startup logs, the listening address and port, and the reverse proxy target. |
| `/readyz` reports `postgres` or `redis` | Check database connectivity, permissions and the queue address from the service environment. Check `redisForJobQueue` if configured separately. |
| `/readyz` reports `frontend` or the page is blank | Check the working directory. The process needs to read `vite/manifest.json` and `vite/loader/boot.js` under `frontend.dir`. |
| `/readyz` reports `background` | Look for background worker errors in the server logs. |
| Emoji images are missing | Check both subdirectories under `frontend.emojiDir` and their read permissions. |

Run `./bin/miuno check` locally to inspect dependencies. Its output can contain database credentials. Redact them before sharing.

</details>

## Deployment options

| Option | When to use it | Web assets |
| --- | --- | --- |
| [Full Bundle](#quick-start) | Run the server and client together on one host | `./frontend` |
| Core Binary | Supply your own matching client build | Set `frontend.dir` to the asset root |
| [Docker Compose](#docker-compose) | Run the server in a container with external database and cache services | `/opt/miuno/frontend` inside the container |
| [Source build](#build-from-source) | Work on the Go server or Vue client | The staging script defaults to `frontend/dist/` |

### Docker Compose

The [official image](Dockerfile) contains only the server. The [Compose example](distribution/compose.example.yaml) starts one Miuno service. Provide PostgreSQL and Redis or Valkey separately. For a fresh deployment, start in the extracted Full Bundle directory.

```sh
cp compose.example.yaml compose.yaml
cp config.example.yaml config.yaml
mkdir -p files
```

1. Edit [`config.yaml`](distribution/config.example.yaml). Set `url`, `db` and `redis` and add a top-level `setupPassword`. Use addresses reachable from inside the container. Keep `host: 0.0.0.0` and `frontend.dir: /opt/miuno/frontend`.
2. Compose mounts the host's `config.yaml` at `/app/.config.yaml`. Give container user `65532:65532` read access to the configuration and `frontend/` and write access to `files/`. For emoji, mount the image directory separately and specify its path inside the container.
3. The example publishes port 3000 on the host. For a reverse proxy on the same host, restrict the mapping to `127.0.0.1:3000:3000`. In the Compose `.env` file, set `MIUNO_VERSION` to the matching client release tag, for example `v0.1.5`. Then start the service.

```sh
docker compose up -d
docker compose logs -f miuno
```

Follow the [startup instructions](#3-start-and-create-an-administrator) to create the administrator and check readiness. The [distribution guide](docs/build-distribution.md) covers manifests, checksums and image tags.

### Build from source

This branch uses [Go 1.27.5](go.mod), [Node.js 26.15.1](web/.node-version) and [pnpm 12.11.2](web/package.json). Run each step from the repository root and resolve any errors before continuing.

```sh
export MIUNO_VERSION="$(bash scripts/version.sh)"
bash scripts/build.sh
./bin/miuno config
(cd web && pnpm install --frozen-lockfile && pnpm build)
bash scripts/frontend-assets.sh
```

The last step stages the client, embedded pages and service worker. It updates the frontend path in `.config.yaml` and records the emoji directory if found. Keep those generated `frontend` settings, complete the [instance configuration](#2-configure-the-instance) and run `./bin/miuno`.

## Upgrades and imports

**Upgrading Miuno.** The v0.1.5 release supports upgrades from v0.1.2 onward. Earlier builds are unsupported. For other target versions, check the corresponding [release notes](https://github.com/PaloMiku/Miuno/releases).

1. Stop writes, back up PostgreSQL, the configuration and uploaded files, and verify that the backups can be restored.
2. Verify and extract the new version in a separate directory. Update the server and client together. Keep your configuration and check that relative paths still point to the original persistent storage.
3. On startup, Miuno applies pending [numbered migrations](migrations/) on top of the installed schema. Before restoring traffic, check `/readyz`, sign in and open older posts and attachments.

**Importing from another project.** Prepare a separate empty Miuno database and import before creating an administrator. Point `.config.yaml` at the target and set `SOURCE_DSN` to the source PostgreSQL URL. These commands initialize the target schema and preview the copy plan.

```sh
./bin/miuno -migrate-only
./bin/miuno migrate-from -profile misskey -from "$SOURCE_DSN" -dry-run
```

Profiles include `misskey`, `sharkey`, `iceshrimp-js` and `firefish`. Review the [migration compatibility guide](docs/migration-compatibility.md) and any skipped tables or columns. When ready, repeat the import command without `-dry-run` and inspect the verification report. Transfer uploaded files separately and retain a backup of the source instance.

## Miuno and Misskey

Miuno is independent of the [Misskey](https://github.com/misskey-dev/misskey) project. Its web client and client libraries derive from Misskey. The server is a separate Go implementation. This repository contains everything needed to build and verify Miuno without a Misskey checkout.

| Area | What Miuno supports |
| --- | --- |
| Federation | ActivityPub with HTTP signature verification, persistent delivery jobs and retries. |
| Web client | The built-in client uses Miuno v1 for business operations. Streaming and MiAuth retain their own routes. Miuno-specific features may be unavailable against other servers. |
| Third-party apps | Misskey-compatible endpoints listed in `/api.json`. Retired Mastodon HTTP, OAuth and streaming routes return 404. |
| Data | Import profiles handle known schema differences. Tables and columns specific to a fork may remain only in the source database. |

## Developer guide

Start new integrations with **Miuno v1**. Download the two API descriptions from a running instance to see which operations that version exposes.

```sh
curl -fsS http://localhost:3000/api/miuno/v1/openapi.json -o miuno-v1.json
curl -fsS http://localhost:3000/api.json -o misskey-compat.json
```

| Area | Entry points |
| --- | --- |
| Miuno v1 | `/api/miuno/v1` uses Bearer authentication. The [operation registry](internal/server/api/registry.go) drives the OpenAPI 3.1 document and generated [TypeScript SDK](sdk/typescript/src/miuno.ts). |
| Server | The [CLI](cmd/miuno/) starts the server. The [app package](internal/app/) wires dependencies, the [transport layer](internal/server/) handles requests and [core services](internal/core/) implement business rules. |
| Data and search | PostgreSQL, pgx and [sqlc queries](sql/), Redis or Valkey for caching and queues, optional Meilisearch. |
| Federation | [HTTP handlers and signatures](internal/server/federation/) · [ActivityPub logic](internal/core/activitypub/) · [Delivery queue](internal/core/queue/) |
| Client | [Vue 3, TypeScript and Vite](web/packages/frontend/src/) · [Translations](web/locales/) · [Client guide](web/AGENTS.md) |

After [building from source](#build-from-source), run these checks from the repository root. The development script checks contracts and generated files, lints the client and runs Go build and vet. Its `--fast` option skips client lint. Run the client type check separately.

```sh
bash scripts/dev.sh
(cd web && pnpm --filter frontend typecheck)
```

Read the [contribution guide](AGENTS.md) and [API conventions](internal/server/AGENTS.md) before making changes. Use [Issues](https://github.com/PaloMiku/Miuno/issues) for bug reports and suggestions. Report vulnerabilities privately through the [security policy](SECURITY.md).

## License

Miuno is licensed under the [GNU AGPL v3](LICENSE). Backend copyright belongs to Miuno. The inherited client is copyright syuilo and contributors; see the [client notices](web/COPYING) and [client license](web/LICENSE).
