# Optional updater service

Miuno ships the core and the optional `miuno-updater` service as separate
programs. The core does not require the updater to build, start or serve
requests. An installation that never deploys the updater keeps its current
deployment process.

The updater is an explicitly administrator-driven single-host service. It
never installs or upgrades itself, schedules automatic upgrades, or supports
multi-node, container or Kubernetes orchestration. An administrator may either
provide a local signed manifest and release package or explicitly ask the
updater to check the configured GitHub repository's Releases, then confirm an
upgrade or rollback for the selected channel and version. The same GitHub
Releases list is used for online upgrades and online rollbacks. The core and
updater verify, back up, download into a private staging area when needed,
activate and recover that release. Nothing is downloaded or installed in the
background.

## Components and permission boundary

- **Core `miuno`** runs as the ordinary service user (`miuno`). It never
  replaces its own files, invokes `systemctl`, or holds upgrade privileges.
  It owns the database backup and retention, durable task summaries and
  append-only audit records, and the administration API. It does not pass
  database credentials to the updater; it passes the local paths of the
  backup, manifest and package.
- **`miuno-updater`** runs as the dedicated system user
  `miuno-updater`. It owns updater state, trusted public-key loading, GitHub
  Releases metadata lookup and package download, local signed manifest and
  package verification, task staging and task execution.
- **Privileged helper** is a root-owned executable called by
  `miuno-updater` through a fixed `sudoers` rule. It requires effective
  UID 0 and accepts only `status`, `restart`,
  `activate <release-id> <task-id>` and `rollback <release-id>`. For a
  local signed package it rechecks the manifest signature against
  `/etc/miuno-updater/keys`. For an online GitHub release it independently
  reads the root-owned `/etc/miuno-updater/release-source` file, queries the
  GitHub Releases API for that exact version and requires every staged
  manifest field to match the current GitHub release metadata before it
  verifies the package size and SHA-256. It activates only a validated
  release directory under the managed layout, atomically switches the
  release links and restarts only `miuno.service`. It accepts no arbitrary
  paths, units or shell commands.
- **Local IPC**: the core and updater communicate only through a Unix domain
  socket (`/run/miuno-updater/updater.sock` by default), mode `0660`,
  owned by `miuno-updater:miuno-updater`. The core user must be in the
  `miuno-updater` group. The updater checks the caller UID with
  `SO_PEERCRED` against `-allowed-uids` (default `miuno`) and never listens
  on a network address.

The updater and helper trust GitHub Releases only for the repository URL
configured on the updater and independently pinned in the root-owned
`/etc/miuno-updater/release-source` file. GitHub's release metadata supplies
the asset size and SHA-256 digest; the downloaded full package is checked
against that size and digest before it reaches staging, and the helper checks
the same metadata again before switching the release. Local packages remain
protected by minisign signatures and the trusted key files.

## Administration endpoints

All endpoints require an administrator credential. Reading also requires the
application permission `read:admin:meta`. Checking online or creating a task requires
`write:admin:meta`. Ordinary users are rejected.

- `GET /api/admin/updater/status`: capability state, updater metadata,
  current core version and recent durable tasks.
- `GET /api/admin/updater/releases`: local signed releases verified by the
  updater for the selected `channel`, including optional `releaseNotes`.
  This local catalog is separate from the GitHub Releases list returned by
  `check`.
- `POST /api/admin/updater/check`: explicitly ask the updater to read all
  valid GitHub Releases for the selected `channel` and the current server
  architecture. It downloads no package and changes no release. The response
  reports the probe status, `checkedAt`, `signatureValid` (kept for protocol
  compatibility; true when GitHub release metadata was validated),
  `updateAvailable`, the latest `release`, the full validated `releases`
  list or an error code/message.
- `POST /api/admin/updater/tasks`: create one explicit task. Parameters:
  `kind` (`upgrade` or `rollback`), `version`, and optional `source`
  (`online` or `local`; omitted means `local` when paths are present and
  `online` otherwise). Upgrades accept a `channel`. Rollbacks accept only
  `kind`, `version` and optional `channel`; their source is always
  `online`. An online upgrade or rollback takes its package from the
  configured GitHub repository Release for that exact version in the selected
  channel; it does not require a prior check. A local upgrade requires the
  absolute host paths `manifestPath` and `packagePath`, and only supports
  upgrade. An upgrade must be newer than the installed version; a rollback
  must be older.
- `GET /api/admin/updater/tasks?taskId=...`: one durable task and its audit
  records, including backup path and recovery instructions when relevant.

The optional `channel` parameter accepts `stable`, `beta` or `rc` and defaults
to the core configuration. Pass it in the query for GET or JSON for POST.
Selecting a channel does not change the server default or other admins' tasks.

The same operations have `/api/miuno/v1` bindings and generated TypeScript
SDK methods.

## Core configuration

```yaml
updater:
  enabled: true
  socket: /run/miuno-updater/updater.sock
  channel: stable          # stable, beta or rc
  releaseSource: https://github.com/PaloMiku/Miuno
  publicKeys:
    - /etc/miuno-updater/keys/release-1.pub
  backupDir: /var/lib/miuno/updater-backups
  backupKeep: 5
```

- `enabled` defaults to `false`. While disabled the status answer is
  `not_configured` and the core never opens the socket.
- `socket` defaults to `/run/miuno-updater/updater.sock`. When enabled it
  must not be empty.
- `channel` defaults to `stable` and is validated against
  `stable`, `beta` and `rc`.
- `releaseSource` is the optional GitHub repository URL used for online
  checks, upgrades and rollbacks. When non-empty it must be exactly
  `https://github.com/<owner>/<repository>` (an optional trailing slash is
  accepted), with no port, user information, query or fragment. Online
  operations use the GitHub Releases API and the full package asset
  `miuno-v<version>-linux-<architecture>-full.tar.gz` from that repository.
- `publicKeys` is a list of root-managed minisign public key files used for
  local signed packages. Configuration validation requires at least one entry
  when enabled; the core does not read the key files. The updater loads them
  itself and supports rotating several keys by listing each `-public-key`
  flag.
- `backupDir` defaults to `/var/lib/miuno/updater-backups` and must be
  writable by the core. The updater must be able to inspect files in it, so
  create it for the core with group `miuno-updater` and mode `0750` as
  shown below.
- `backupKeep` defaults to `5` and must be between 1 and 100. After a
  successful backup the core removes older managed dumps beyond this count.

The updater accepts the same channel via `-channel`, the GitHub repository via
`-release-source`, and key files via repeated `-public-key` flags. The
privileged helper independently reads the same repository URL from the
root-owned file `/etc/miuno-updater/release-source`. Run
`miuno-updater -help` for all flags.

## Unix socket protocol v1

Protocol name: `miuno-updater/1`.

- Transport: one request and one response per accepted Unix socket
  connection. Framing is a single JSON object followed by `\n`.
- Maximum frame size is 1 MiB in either direction. A request larger than the
  limit is answered with `invalid_request`; an oversized response is replaced
  with `internal_error`.
- The core uses a 2 second connect and request deadline by default, extended
  to 45 seconds for `check` and `tasks/create`. The updater closes connections
  after 3 seconds, and extends a `check` or `tasks/create` connection
  deadline to 50 seconds while bounding that request to 45 seconds.
- Requests:
  `{"protocol":"miuno-updater/1","id":"<32 hex chars>","action":"status","params":{}}`
- Responses:
  `{"protocol":"miuno-updater/1","id":"<same id>","ok":true,"result":{...}}`
  or
  `{"protocol":"miuno-updater/1","id":"<same id>","ok":false,"error":{"code":"...","message":"..."}}`.
- The core generates a fresh random request ID per call and requires the
  response protocol and ID to match. Unknown response fields are ignored within
  protocol v1; a different protocol name, malformed frame, empty frame or
  mismatched ID maps to `incompatible`.

### Actions

`status` takes no parameters and returns:

```json
{
  "updaterVersion": "0.0.1-dev",
  "channel": "stable",
  "releaseSource": "https://github.com/PaloMiku/Miuno",
  "publicKeys": [{"id": "0123456789ABCDEF", "algorithm": "ed25519"}],
  "capabilities": ["status", "releases", "check", "tasks"],
  "tasks": []
}
```

`publicKeys` exposes only key ID and algorithm, never key file paths.
`tasks` contains up to 20 recent task summaries with `id`, `kind`,
`state`, `fromVersion`, `toVersion`, timestamps, nullable `errorCode`,
and, when present, `manifestSha256`, `packageSha256`, `backupPath` and
`recoveryInstructions`.

`releases` accepts `{"channel":"stable"}` (or `beta` / `rc`; an omitted
channel uses the updater's configured channel) and returns
`{"channel":"stable","releases":[...]}`. Each release comes from a locally
provided signed manifest. The updater scans `-manifest-dir` (default
`<state-dir>/releases`) for `<name>.json` files, requires the adjacent
detached minisign signature `<name>.json.minisig`, verifies it against the
configured trusted keys and then validates the manifest. A missing or failing
signature, malformed JSON, unknown manifest fields or invalid values fails
with `verification_failed`. Only manifests whose channel matches the
requested channel are listed.

`check` accepts the same channel choices as `releases`. The updater calls the
GitHub Releases API for the configured repository, `per_page=100` for up to
`10` pages, and considers releases whose tag is `v<version>`. A release
belongs to `stable` when its version has no prerelease suffix, or to `beta`
or `rc` when its prerelease suffix is `beta.<digits>` or `rc.<digits>`.
Drafts, unsupported tags, releases for other channels and releases without a
complete current-architecture asset are omitted. The selected asset is
exactly `miuno-v<version>-linux-<GOARCH>-full.tar.gz`; it must have state
`uploaded`, a positive size, a GitHub `sha256:<64 hex>` digest and a
`browser_download_url` under
`https://github.com/<owner>/<repository>/releases/download/v<version>/<asset>`.
The list is sorted newest first by semantic version. The response is:

```json
{
  "channel": "stable",
  "releaseSource": "https://github.com/PaloMiku/Miuno",
  "checkedAt": "2026-12-22T00:00:00Z",
  "signatureValid": true,
  "release": { "...": "latest version" },
  "releases": [{ "...": "validated GitHub release fields" }]
}
```

Each GitHub API request is bounded to 15 seconds and 8 MiB and redirects are
limited to the GitHub API host. Network failure, timeout or non-200 status
returns `network_error`; a URL outside the configured repository returns
`source_mismatch`; oversized responses return `check_failed`; invalid
metadata or responses return `verification_failed`. The updater caches no
online release list: every check and every new task asks GitHub for current
metadata.

For GitHub releases, `minSupportedVersion` is `0.0.0`,
`migrationRollbackCompatible` is `false`, and the release body is exposed
as `releaseNotes` (truncated to 16 KiB on a valid UTF-8 boundary).

`tasks/create` accepts an explicit upgrade or rollback request:
`taskId` (24 lowercase hex characters supplied by the core for idempotent
submission), `kind`, `version`, `channel`, `fromVersion`, an absolute
`backupPath`, and `source`. Online upgrades and all rollbacks use
`source: "online"` and must omit `manifestPath` and `packagePath`; local
upgrades use `source: "local"` and require absolute `manifestPath` and
`packagePath`. An upgrade must have a newer version than `fromVersion` and a
rollback must have an older version. A rollback is not limited to the
previously installed release.

For an online task the updater fetches the exact GitHub Release
`tags/v<version>` while creating the task, verifies that its derived channel
matches the requested `channel`, and writes a strict pinned `manifest.json`
under `<state-dir>/tasks/<taskId>/`. The pinned manifest records the GitHub
asset URL, size, SHA-256, channel, version, release notes and compatibility
fields; it has no minisign signature. At most one unfinished task may exist.

### Publishing releases

The GitHub release pipeline publishes the full package assets used by this
updater. For a version `<Version>`, tag the repository `v<Version>` and
publish as a release (prerelease for `beta` / `rc`) including:

- `miuno-v<Version>-linux-amd64-full.tar.gz`
- `miuno-v<Version>-linux-arm64-full.tar.gz`

The full package is the release archive produced by the repository release
scripts, containing `bin/miuno` and the frontend assets under `frontend/`.
GitHub automatically attaches a `sha256:` digest to each uploaded release
asset; both the updater and the helper require that digest and the asset size
to be present and valid. No minisign manifest is needed for GitHub online
releases. The updater reads the GitHub release body as release notes.

Local signed packages remain available for offline installation and the
`releases` action. Their `manifest.json` schema is:

```json
{
  "schemaVersion": 1,
  "version": "1.2.3",
  "channel": "stable",
  "packageUrl": "https://releases.example.com/miuno/miuno-1.2.3.tar.gz",
  "sha256": "64 lowercase or uppercase hex characters",
  "size": 12345678,
  "minSupportedVersion": "1.0.0",
  "migrationRollbackCompatible": true,
  "releaseNotes": "Optional human-readable release notes"
}
```

Validation requires `schemaVersion: 1`, a non-empty `version`, a valid
channel, an absolute `https://` `packageUrl`, a 64-character hexadecimal
`sha256`, positive `size`, a non-empty `minSupportedVersion`, and optional
`releaseNotes` of at most 16 KiB. Missing `migrationRollbackCompatible` is
treated as `false`. A local signed manifest and its package are supplied by
absolute host paths; the package is verified against the signed manifest's
size and SHA-256. A manifest document may also be a JSON array of entries for
the local `releases` catalog, signed as one file and listing distinct
versions for one channel.

### Protocol errors and core status mapping

Error codes: `invalid_request`, `incompatible_protocol`,
`unsupported_action`, `invalid_params`, `verification_failed`,
`internal_error`, `task_active`, `backup_required`, `network_error`,
`source_mismatch`, `check_required` and `check_failed`. Online task
creation no longer requires a prior `check`; `check_required` remains in
protocol v1 for compatibility. The core status probe maps
`unsupported_action` and `incompatible_protocol` to
`incompatible`; a failed admin `check` returns `status: check_failed`
with its error code/message without changing the installed release.

The core administration status is one of:

| Status | Meaning |
| --- | --- |
| `not_configured` | `updater.enabled` is false; the existing deployment process applies. |
| `not_installed` | Enabled, but the socket is absent, unreachable, stopped or timed out. |
| `incompatible` | A peer answered with another protocol, unsupported action, malformed frame or an error that does not fit v1. |
| `ready` | Protocol v1 handshake succeeded and the updater answered its capability status. |

A failed probe never prevents the core from starting or serving other routes.
The status response includes both the configured channel/release source and
the running updater's reported values, plus current core version and recent
task summaries. The releases response returns the same status values; when
the updater fails local manifest verification it reports `incompatible` and
the core logs the local failure without exposing socket paths.

## Task execution and recovery

1. The administrator submits an explicit upgrade or rollback. The core
   validates the request, acquires the single-task lock, writes a `pending`
   task and `created` audit record, then creates a `pg_dump` custom-format
   database backup under `backupDir`. Older managed dumps beyond
   `backupKeep` are pruned. The core records the backup path and audit event
   before submitting the task to the updater.
2. The updater verifies the task's source version against the running
   service and its health. For a local upgrade it verifies the signed manifest
   and package hash using the trusted keys. For an online upgrade or rollback
   it reads the pinned manifest, asks GitHub again for the exact release, and
   requires every pinned field (version, channel, asset URL, size, SHA-256,
   minimum version, rollback compatibility and notes) to match the current
   GitHub metadata. It validates the target's channel and minimum supported
   version, streams the GitHub asset into a private task directory with a
   bounded timeout while checking the size and SHA-256, and verifies the
   package again. Any source mismatch, metadata change, hash mismatch,
   interrupted download or network failure ends the task without stopping or
   changing the running release. It then copies the verified files into a
   private staging directory and records the manifest/package digests and
   rollback compatibility declaration.
3. The updater invokes the privileged helper with `activate <toVersion>
   <taskId>` for both upgrades and rollbacks. The helper revalidates the
   staged package: local packages use the minisign manifest and trusted keys,
   while online packages are checked against the helper's own GitHub API read
   using the root-owned `/etc/miuno-updater/release-source` file. The helper
   validates the package size and SHA-256, extracts and checks the binary
   version and layout, switches the managed links and restarts only
   `miuno.service`. The updater then polls helper status until the service is
   active, healthy and reports the target version through `/api/meta`.
4. On success the task is `succeeded`. If activation or the post-switch
   health/version check fails and the task is an upgrade that declared
   `migrationRollbackCompatible: true` with a known previous release, the
   updater tries the helper's local `rollback` action to activate the
   previous release and check its health; this ends as `rolled_back` when
   healthy, or a recovery-required failure when not. GitHub release metadata
   currently sets `migrationRollbackCompatible: false`, so GitHub online
   upgrades fail to manual recovery instead of automatic rollback. Local
   signed packages may declare it true. An explicit rollback task installs
   the selected older GitHub release and does not restore the database
   automatically. A release without automatic rollback compatibility, or any
   failed recovery, ends as `failed` with a durable error code, backup path
   and manual recovery instructions. The running release is never stopped
   merely to report a failed validation.

A task interrupted by an updater restart is marked failed with
`manual_recovery_required` unless it had already reached a terminal state.
The core can synchronize task states reported by the updater after a core
restart and keeps task summaries and audit records queryable.

Task states:

`pending` → `preparing` → `backing_up` → `downloading` →
`verifying` → `migrating` → `switching` → `verifying_health` →
`succeeded`

Terminal states are `succeeded`, `failed` and `rolled_back`. Common task
error codes include `source_mismatch`, `signature_invalid`,
`hash_mismatch`, `network_error`, `download_failed`,
`min_version_unsupported`, `backup_failed`, `helper_failed`,
`health_check_failed`, `rollback_failed`, `manual_recovery_required` and
`internal_error`.

### Manual recovery

When a task records `manual_recovery_required` or `rollback_failed`, do not
retry blindly. Read the task detail for the recorded `backupPath` and
instructions. Stop the service, restore the recorded custom-format dump with
`pg_restore` to the database configured in the core, verify the previous or
compatible release directory and its signature, activate it through the
updater/helper workflow (or reinstall the release), then restart the service
and confirm `/healthz` and the version reported by `/api/meta` before
clearing the task. A rollback task restores only the binary and frontend
assets of the selected older release; it does not restore a database dump
automatically, so restore the backup taken before the corresponding upgrade
when schema changes are involved.

## Persistence

Migration `0012` adds:

- `updater_task`: durable task summary and lookup with a partial unique
  constraint allowing at most one non-terminal task.
- `updater_task_audit`: append-only audit records with actor, action,
  from/to state, optional error code, bounded structured JSON detail and
  timestamp.

The updater keeps its own local state under `<state-dir>` (including
`tasks.json` and staged files). The core database stores task summaries and
audit records; database credentials are never handed to the updater.

## Install the updater

The templates are `distribution/miuno-updater.service`,
`distribution/miuno-updater.sudoers` and
`distribution/config.example.yaml`. Transfer the updater and helper binaries
(to `/opt/miuno-updater/bin/miuno-updater` and
`/opt/miuno-updater/bin/miuno-updater-helper`) and the core release, then:

1. Create the dedicated account and directories:
   ```sh
   useradd --system --home-dir /var/lib/miuno-updater --shell /usr/sbin/nologin miuno-updater
   install -d -m 0755 /opt/miuno-updater/bin
   install -d -m 0750 -o miuno-updater -g miuno-updater \
     /var/lib/miuno-updater /var/lib/miuno-updater/releases \
     /var/lib/miuno-updater/staged
   install -d -m 0750 -o miuno -g miuno-updater /var/lib/miuno/updater-backups
   install -d -m 0755 -o root -g root /etc/miuno-updater/keys
   install -o miuno-updater -g miuno-updater -m 0755 \
     /path/to/miuno-updater /opt/miuno-updater/bin/miuno-updater
   install -o root -g root -m 0755 \
     /path/to/miuno-updater-helper /opt/miuno-updater/bin/miuno-updater-helper
   ```
   Ensure `miuno` can write `/var/lib/miuno/updater-backups` and that its
   parent directories are searchable by both service accounts.
2. Put trusted minisign public keys in `/etc/miuno-updater/keys/`
   (root-owned, not writable by `miuno-updater`). Never place a private key
   on the instance. The unit template names `release-1.pub`; add one
   `-public-key` flag per key for rotation. Keys are used for local signed
   packages and are still required by configuration and updater startup.
3. Pin the GitHub repository the privileged helper may trust for online
   releases. Create a root-owned regular file not writable by group or others,
   containing only the repository URL:
   ```sh
   install -o root -g root -m 0644 /dev/stdin /etc/miuno-updater/release-source <<'EOF'
   https://github.com/PaloMiku/Miuno
   EOF
   ```
   Change this file and the unit's `-release-source` value together when
   using another repository. The helper refuses an online activation when
   this file is missing, malformed, writable by non-root or points outside
   GitHub. Keep the updater's `updater.releaseSource` consistent with it.
4. Install the restricted sudoers rule as root, then validate it:
   ```sh
   install -o root -g root -m 0440 distribution/miuno-updater.sudoers /etc/sudoers.d/miuno-updater
   visudo -cf /etc/sudoers.d/miuno-updater
   ```
5. Let the core user reach the socket:
   ```sh
   usermod -aG miuno-updater miuno
   ```
   Restart the core service after changing its supplementary groups.
6. Install and start the unit:
   ```sh
   install -m 0644 distribution/miuno-updater.service /etc/systemd/system/miuno-updater.service
   systemctl daemon-reload
   systemctl enable --now miuno-updater.service
   systemctl status miuno-updater.service
   ```
   The unit creates `/run/miuno-updater`, binds the socket mode `0660`,
   runs as `miuno-updater`, and allows the sudo helper while keeping the
   updater unprivileged. It does not listen on any network port.
7. Enable the core configuration block shown above and restart `miuno`.
   Set the same GitHub repository URL with `-release-source` on
   `miuno-updater` (optional when only local packages are used). Open the
   administration **System updates** page to confirm `ready`. Choose Stable,
   Beta or RC to check that channel immediately. The browser remembers this
   choice. Click **Check for updates** to refresh the selected channel from
   GitHub Releases. The online list includes newer releases offered for
   upgrade and older releases offered for rollback for that channel; expand
   a release to review its notes and compatibility hint, then confirm the
   action. Deploying from GitHub requires the current architecture's full
   package asset. The page also merges verified local manifests for the
   selected channel, which can be installed offline. For local installation
   open **Advanced** and choose the local package option; enter the absolute
   paths of the signed manifest and package on the host. Rollback in
   **Advanced** chooses an older release from the checked GitHub list.
   Recent tasks and their audit/backup details remain visible after a core
   restart.

If the updater is stopped, the management page reports `not_installed`; the
core and all other endpoints continue normally until the 2 second probe
deadline.

## Uninstall the updater

1. Disable the core configuration block (`updater.enabled: false`) or remove
   it, then restart `miuno`. The administration page returns to the
   `not_configured` hint and no core functionality depends on the updater.
2. Stop and remove the unit:
   ```sh
   systemctl disable --now miuno-updater.service
   rm -f /etc/systemd/system/miuno-updater.service /etc/sudoers.d/miuno-updater
   systemctl daemon-reload
   ```
3. Optionally remove `/opt/miuno-updater`, `/etc/miuno-updater`,
   `/var/lib/miuno-updater` and `/var/lib/miuno/updater-backups`, remove the
   `miuno` user from the `miuno-updater` group (restart core afterwards),
   and delete the `miuno-updater` system account.
4. Existing releases and the current `miuno` deployment layout are left
   untouched; the instance returns to the existing release/upgrade process.

## Phase status

Phases 0-3 are implemented: core configuration, admin status/releases/check/
task endpoints and page, independent `miuno-updater` (socket peer UID check,
manual online checks of selectable stable/beta/rc channels against GitHub
Releases with SHA-256 asset digest verification, download and private staging,
task persistence), restricted root helper with sudoers template and
independent root-owned repository pin verification, database backup and
retention, durable task/audit records, health/version checks and automatic
rollback for declared-compatible migrations. Online upgrades and rollbacks
share the GitHub Releases version list; local signed packages remain supported
as the offline path. Broader maintenance notices, notifications, alerting and
operations polish (Phase 4) remain outside this implementation.
