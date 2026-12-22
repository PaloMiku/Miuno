# Build and distribute Miuno

Official Core Binary and Full Bundle builds target **Linux AMD64** and **Linux ARM64**. The Web client is built once and shared by both target builds. Other platforms can be built from source, but are outside the official build and runtime matrix.

## Local build

Install the Go version from `go.mod`, the Node version from `web/.node-version`, and pnpm 12.11.2 from `web/package.json`. Install Web dependencies once:

```sh
cd web
pnpm install --frozen-lockfile
cd ..
```

Build both Linux targets and assemble the artifacts into a new output directory:

```sh
bash scripts/build-distribution.sh all --out .local/miuno-distribution
```

The output directory must not already exist. The version is resolved from the repository's version script and the source identity is the full 40-character Git commit. To provide either explicitly, set `MIUNO_VERSION` and `MIUNO_COMMIT`, or pass `--version` and `--commit`. The distribution keeps Go symbols for useful production stack traces; `scripts/build.sh` also supports `MIUNO_STRIP=1` for the existing stripped Docker image.

The output contains versioned Core Binaries for both architectures, Full Bundle tarballs for both architectures, a Web asset tarball, safe configuration and Compose examples, `manifest.json`, and `SHA256SUMS`. Verify the files with:

```sh
(cd .local/miuno-distribution && sha256sum -c SHA256SUMS)
```

The manifest records the project, version, full source commit, source-tree cleanliness, official platforms, artifact names, byte sizes, and SHA256 digests. Its checksum file covers every artifact and the manifest itself.

## Split build stages

CI uses the same script in separate jobs so it can build Web once, compile each architecture on a native runner, then assemble the download set:

```sh
bash scripts/build-distribution.sh web --out .local/miuno-web
bash scripts/build-distribution.sh target --arch amd64 --web-dir .local/miuno-web --out .local/miuno-amd64
bash scripts/build-distribution.sh target --arch arm64 --web-dir .local/miuno-web --out .local/miuno-arm64
bash scripts/build-distribution.sh assemble \
  --web-dir .local/miuno-web \
  --amd64-dir .local/miuno-amd64 \
  --arm64-dir .local/miuno-arm64 \
  --out .local/miuno-distribution
bash scripts/build-distribution.sh finalize --out .local/miuno-distribution
```

The output directory for each stage must be new. The Web stage uses the production `pnpm build` path. Target builds reuse the existing release packager, including its archive layout and unpack checks. The default build uses the existing static Go build setting; the release workflow also runs migrations and an HTTP health check on native AMD64 and ARM64 runners.

Only the example configuration and Compose file are packaged. The instance's `.config.yaml`, credentials, databases, and uploaded drive files are not inputs to the build.

## GitHub Actions artifacts

`.github/workflows/build-artifacts.yml` runs for every branch or tag Push, Pull Request, and manual dispatch. It uploads the combined distribution plus independent Web and per-architecture intermediate artifacts. Final artifact retention is 3 days for Pull Requests, 14 days for Pushes to `main`, and 7 days for other Pushes. Intermediate artifacts are retained for one day.

The workflow does not publish images or create Releases. PR jobs receive read-only repository permissions.

## Releases and OCI images

Pushing a version tag starts `.github/workflows/release.yml`. Supported tags are `vX.Y.Z`, `vX.Y.Z-beta.N`, and `vX.Y.Z-rc.N`. The workflow first creates a Draft Release, then builds and checks both native Linux targets, builds the SBOM, and uploads the Release files; the multi-architecture OCI images are built in parallel. After upload, the workflow verifies the remote asset names, sizes and digests against the local `SHA256SUMS`, without downloading the files again. Only after those checks does it publish the OCI manifest and publish the Release.

The image name is `ghcr.io/palomiku/miuno`. The two native jobs push source-commit architecture images; the manifest job verifies the embedded source and version labels before creating `vX.Y.Z`. Stable releases also update `latest`. Beta and RC releases do not update `latest`.

The workflows and local scripts do not push, create remote tags, publish Releases, or deploy when run locally. A local package rehearsal is not evidence of a GitHub Actions run, a GHCR push, or a published Release.

## Reports

- [S0 repository audit](reports/build-distribution/BUILD-DISTRIBUTION-S0-REPORT.md)
- [P0 build and artifact acceptance](reports/build-distribution/BUILD-DISTRIBUTION-P0-REPORT.md)
- [P1 Release and OCI acceptance](reports/build-distribution/BUILD-DISTRIBUTION-P1-REPORT.md)
