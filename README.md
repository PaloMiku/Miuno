# Miuno

Miuno is a self-hosted federated social server based on [Misskey](https://github.com/misskey-dev/misskey), with a Go backend, a Vue 3 web client, and ActivityPub federation. The built-in client uses the Miuno v1 API. The server also exposes Misskey-compatible API routes.

**Release 0.1.0 supports fresh installations.** Use an empty PostgreSQL database. Upgrades from earlier Miuno builds are outside this release's scope.

## Install a release binary

Download the Linux amd64 archive and `SHA256SUMS` from [GitHub Releases](https://github.com/PaloMiku/Miuno/releases). Verify the archive with `sha256sum -c SHA256SUMS`, then extract it with `tar -xzf miuno-v0.1.0-linux-amd64.tar.gz` (use the filename for your version). Use the extracted `miuno` in the setup steps below, starting with `./miuno config`. Build and stage the web client from a checkout of the same release tag.

## Install from source

These steps use Linux and start a local instance. Start with a clone of this repository and run the commands from its root.

- Install the Go version in [`go.mod`](go.mod), the Node.js version in [`web/.node-version`](web/.node-version), and the pnpm version specified by `packageManager` in [`web/package.json`](web/package.json).
- Start PostgreSQL and Redis or Valkey. CI uses PostgreSQL 18 and Valkey 9.1. Create an empty database and a dedicated login that owns it. [CI service configuration](.github/workflows/verify.yml)

1. Build the server and generate its configuration.

   ```sh
   OUT=./miuno bash scripts/build.sh
   ./miuno config
   ```

   Edit `.config.yaml` with the PostgreSQL settings under `db` and the Redis or Valkey settings under `redis`. For a local instance keep `url: http://localhost:3000`. Set `setupPassword` to a strong, unique value for first-time administrator setup. For a public instance, set `url` to its final HTTPS origin and use a TLS reverse proxy.

2. Build and stage the web client. The staging script writes the frontend and emoji paths into `.config.yaml`.

   ```sh
   version=$(bash scripts/version.sh)
   (cd web && pnpm install --frozen-lockfile && export MIUNO_VERSION="$version" && pnpm build-pre && pnpm -r build)
   bash scripts/frontend-assets.sh
   ```

3. Start Miuno. The server applies the database schema on startup.

   ```sh
   ./miuno
   ```

   Open `http://localhost:3000` or the configured URL. Create the first administrator through the setup screen using `setupPassword`. The server exposes `/healthz` and `/readyz` for health and readiness checks.

The [Dockerfile](Dockerfile) builds a backend image. Provide `.config.yaml`, the staged frontend, and the emoji assets at runtime. Keep the drive directory on persistent storage for an instance you intend to keep.

## Contributing

Use GitHub Issues for general bugs and feature requests. For security reports, follow the [security policy](SECURITY.md).

See [AGENTS.md](AGENTS.md) for repository conventions and links to the module guides. Before running `bash scripts/dev.sh` in a clone without the local `legacy/frontend` reference, fetch the pinned Misskey commit into that reference. The check uses the reference to compare inherited client files and locales.

```sh
upstream_commit=$(sed -n 's/^UPSTREAM_COMMIT ?= //p' Makefile)
git fetch --no-tags --depth=1 https://github.com/misskey-dev/misskey.git \
  "$upstream_commit:refs/heads/legacy/frontend"
bash scripts/dev.sh
```

Backend pull requests need a `## 后端验收` section covering `行为与兼容性`, `风险与拒绝路径`, `验证记录`, and `剩余风险与回滚`. [Acceptance check](scripts/check-backend-acceptance.mjs)

## License

Miuno is distributed under the [GNU Affero General Public License v3](LICENSE). Backend attribution includes misskey-go contributors. The inherited client is copyright syuilo and contributors. See the [client notices](web/COPYING) and [client license](web/LICENSE).
