# Optional updater service

Miuno ships the core and the optional `miuno-updater` service as separate
programs. The core does not require the updater to build, start or serve
requests. An installation that never deploys the updater keeps its current
deployment process.

The updater is an explicitly administrator-driven single-host service. It
never installs or upgrades itself, schedules automatic upgrades, or supports
multi-node, container or Kubernetes orchestration. An administrator may either
provide a local signed manifest and release package or explicitly ask the
updater to check the configured HTTPS release source, then confirm an online
upgrade of the checked channel and version. The core and updater verify, back
up, download into a private staging area when needed, activate and roll back
that release. Nothing is downloaded or installed in the background.

## Components and permission boundary

- **Core `miuno`** runs as the ordinary service user (`miuno`). It never
  replaces its own files, invokes `systemctl`, or holds upgrade privileges.
  It owns the database backup and retention, durable task summaries and
  append-only audit records, and the administration API. It does not pass
  database credentials to the updater; it passes the local paths of the
  backup, manifest and package.
- **`miuno-updater`** runs as the dedicated system user
  `miuno-updater`. It owns updater state, trusted public-key loading, online
  release checking and download, signed manifest and package verification,
  task staging and task execution.
- **Privileged helper** is a root-owned executable called by
  `miuno-updater` through a fixed `sudoers` rule. It requires effective
  UID 0 and accepts only `status`, `restart`,
  `activate <release-id> <task-id>` and `rollback <release-id>`. It
  revalidates that the staged release lives under the managed releases
  directory, rechecks the signed manifest and package, activates only a
  validated release directory under the managed layout, atomically switches
  the release links and restarts only `miuno.service`. It accepts no
  arbitrary paths, units or shell commands.
- **Local IPC**: the core and updater communicate only through a Unix domain
  socket (`/run/miuno-updater/updater.sock` by default), mode `0660`,
  owned by `miuno-updater:miuno-updater`. The core user must be in the
  `miuno-updater` group. The updater checks the caller UID with
  `SO_PEERCRED` against `-allowed-uids` (default `miuno`) and never listens
  on a network address.

## Administration endpoints

All endpoints require an administrator credential. Reading also requires the
application permission `read:admin:meta`. Checking online or creating a task requires
`write:admin:meta`. Ordinary users are rejected.

- `GET /api/admin/updater/status`: capability state, updater metadata,
  current core version and recent durable tasks.
- `GET /api/admin/updater/releases`: signed releases verified by the
  updater for the selected `channel`, including optional `releaseNotes`.
- `POST /api/admin/updater/check`: explicitly ask the updater to fetch and
  verify all signed releases for the selected `channel`. It downloads
  no package and changes no release. The response reports the probe status,
  `checkedAt`, `signatureValid`, `updateAvailable`, the latest `release`, the full
  verified `releases` list or an error code/message.
- `POST /api/admin/updater/tasks`: create one explicit task. Parameters:
  `kind` (`upgrade` or `rollback`), `version`, and for upgrades optional
  `source` (`online` or `local`; omitted means `local` when paths are
  present and `online` otherwise). Upgrades accept a `channel`. An online
  upgrade requires the exact version in the last verified list for that
  channel. A local upgrade requires the
  absolute host paths `manifestPath` and `packagePath`. Rollback accepts
  only `kind` and `version`.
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
  releaseSource: https://releases.example.com/miuno/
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
- `releaseSource` is the optional HTTPS base URL of the signed release
  source; when non-empty it must be an absolute `https://` URL without user
  information, query or fragment. Online checks fetch
  `<releaseSource>/<channel>/manifest.json` and its detached
  `manifest.json.minisig`. A signed manifest's `packageUrl` must use the
  same origin and stay under that base path.
- `publicKeys` is a list of root-managed minisign public key files. Configuration
  validation requires at least one entry when enabled; the core does not read
  the key files. The updater loads them itself and supports rotating several
  keys by listing each `-public-key` flag.
- `backupDir` defaults to `/var/lib/miuno/updater-backups` and must be
  writable by the core. The updater must be able to inspect files in it, so
  create it for the core with group `miuno-updater` and mode `0750` as
  shown below.
- `backupKeep` defaults to `5` and must be between 1 and 100. After a
  successful backup the core removes older managed dumps beyond this count.

The updater accepts the same channel via `-channel` and key files via repeated
`-public-key` flags. Run `miuno-updater -help` for all flags.

## Unix socket protocol v1

Protocol name: `miuno-updater/1`.

- Transport: one request and one response per accepted Unix socket
  connection. Framing is a single JSON object followed by `\n`.
- Maximum frame size is 1 MiB in either direction. A request larger than the
  limit is answered with `invalid_request`; an oversized response is replaced
  with `internal_error`.
- The core uses a 2 second connect and request deadline by default, extended
  to 45 seconds for `check`. The updater closes connections after 3 seconds,
  and extends a `check` connection deadline to 50 seconds while bounding that
  request to 45 seconds.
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
  "releaseSource": "https://releases.example.com/miuno/",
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
`{"channel":"stable","releases":[...]}`. Each release is a signed manifest.
The updater scans `-manifest-dir` (default `<state-dir>/releases`) for
`<name>.json` files, requires the adjacent detached minisign signature
`<name>.json.minisig`, verifies it against the configured trusted keys and
then validates the manifest. A missing or failing signature, malformed JSON,
unknown manifest fields or invalid values fails with `verification_failed`.
Only manifests whose channel matches the requested channel are listed.

`check` accepts the same channel choices as `releases`. The updater fetches
the manifest and detached
signature from its HTTPS `releaseSource`, validates the signature, channel
and every same-origin `packageUrl`, then caches the verified pair under
`<state-dir>/online/<channel>/`. It returns:

```json
{
  "channel": "stable",
  "releaseSource": "https://releases.example.com/miuno/",
  "checkedAt": "2026-12-22T00:00:00Z",
  "signatureValid": true,
  "release": { "...": "latest version" },
  "releases": [{ "...": "validated manifest release fields" }]
}
```

Each HTTP fetch is bounded to 15 seconds and 1 MiB for the manifest or 16 KiB
for the signature. Redirects are limited and every hop must remain on the
same HTTPS origin under the configured source path. Network failure, timeout
or non-200 status returns `network_error`; a URL outside the source returns
`source_mismatch`; malformed or invalid signatures/manifests return
`verification_failed`.

`tasks/create` accepts an explicit upgrade or rollback request:
`taskId` (24 lowercase hex characters supplied by the core for idempotent
submission), `kind`, `version`, `channel`, `fromVersion`, an absolute
`backupPath`, and for upgrades `source` (`online` or `local`; omitted
defaults as in the admin API). Local upgrades require absolute `manifestPath`
and `packagePath`. Online upgrades must omit both paths; the updater pins a
copy of the last verified cached manifest and signature into a task-specific
directory and requires its channel and version to match the request. If no
verified cache exists it returns `check_required`; a mismatched version or
channel returns `source_mismatch`. At most one unfinished task may exist.

### Publishing multiple versions

Publish `<channel>/manifest.json` as a JSON array of the v1 objects below,
one for each version still offered. Sign the exact bytes of the whole array
with minisign and publish the detached `manifest.json.minisig` alongside it.
A single v1 object still advertises one release. An empty signed array clears
the list. The updater cannot discover versions omitted from this document.
Keep the document and the resulting socket response within their 1 MiB limits.

Each entry must belong to the requested channel and have a distinct version.
A bad entry rejects the entire document. The updater pins the signed document
for the task. Both the updater and the privileged helper verify its signature
and select the exact requested version before checking the package. Update
the core, updater and helper together before publishing arrays.

Manifest schema v1:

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
treated as `false`. An online manifest is also required to use a `packageUrl`
on the same HTTPS origin and below the configured `releaseSource` path.

### Protocol errors and core status mapping

Error codes: `invalid_request`, `incompatible_protocol`,
`unsupported_action`, `invalid_params`, `verification_failed`,
`internal_error`, `task_active`, `backup_required`, `network_error`,
`source_mismatch`, `check_required` and `check_failed`. The core status
probe maps `unsupported_action` and `incompatible_protocol` to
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
the updater fails manifest verification it reports `incompatible` and the
core logs the local failure without exposing socket paths.

## Task execution and recovery

1. The administrator submits an explicit upgrade or rollback. The core
   validates the request, acquires the single-task lock, writes a `pending`
   task and `created` audit record, then creates a `pg_dump` custom-format
   database backup under `backupDir`. Older managed dumps beyond
   `backupKeep` are pruned. The core records the backup path and audit event
   before submitting the task to the updater.
2. The updater verifies the task's source version against the running
   service and its health. For a local upgrade it verifies the signed manifest
   and package hash using the trusted keys. For an online upgrade it verifies
   the pinned signed manifest, rejects a target that is not newer than the
   installed version, requires the pinned channel/version to match, and
   streams the package from the verified URL into a private task directory
   with a bounded timeout while checking the signed size and SHA-256; any
   source mismatch, hash mismatch, interrupted download or network failure
   ends the task without stopping or changing the running release. It then
   copies the verified files into a private staging directory and records the
   manifest/package digests and rollback compatibility declaration.
3. The updater invokes the privileged helper to activate the staged release
   (or roll back to the previous compatible release), switches the managed
   links and restarts only `miuno.service`. It then polls the helper's
   status until the service is active, healthy and reports the target version
   through `/api/meta`.
4. On success the task is `succeeded`. If activation or the post-switch
   health/version check fails and the upgrade declared
   `migrationRollbackCompatible: true` with a known previous release, the
   updater tries to activate the previous release and check its health; this
   ends as `rolled_back` when healthy, or a recovery-required failure when
   not. A release without that declaration, or any failed rollback, ends as
   `failed` with a durable error code, backup path and manual recovery
   instructions. The running release is never stopped merely to report a
   failed validation.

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
`hash_mismatch`, `min_version_unsupported`, `backup_failed`,
`helper_failed`, `health_check_failed`, `rollback_failed`,
`manual_recovery_required` and `internal_error`.

### Manual recovery

When a task records `manual_recovery_required` or `rollback_failed`, do not
retry blindly. Read the task detail for the recorded `backupPath` and
instructions. Stop the service, restore the recorded custom-format dump with
`pg_restore` to the database configured in the core, verify the previous or
compatible release directory and its signature, activate it through the
updater/helper workflow (or reinstall the release), then restart the service
and confirm `/healthz` and the version reported by `/api/meta` before
clearing the task.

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
   `-public-key` flag per key for rotation.
3. Install the restricted sudoers rule as root, then validate it:
   ```sh
   install -o root -g root -m 0440 distribution/miuno-updater.sudoers /etc/sudoers.d/miuno-updater
   visudo -cf /etc/sudoers.d/miuno-updater
   ```
4. Let the core user reach the socket:
   ```sh
   usermod -aG miuno-updater miuno
   ```
   Restart the core service after changing its supplementary groups.
5. Install and start the unit:
   ```sh
   install -m 0644 distribution/miuno-updater.service /etc/systemd/system/miuno-updater.service
   systemctl daemon-reload
   systemctl enable --now miuno-updater.service
   systemctl status miuno-updater.service
   ```
   The unit creates `/run/miuno-updater`, binds the socket mode `0660`,
   runs as `miuno-updater`, and allows the sudo helper while keeping the
   updater unprivileged. It does not listen on any network port.
6. Enable the core configuration block shown above and restart `miuno`.
   Set the same HTTPS base URL with `-release-source` on `miuno-updater`
   (optional when only local packages are used). Open the administration
   **System updates** page to confirm `ready`. Choose Stable, Beta or RC to
   check that channel immediately. The browser remembers this choice. Click
   **Check for updates** to refresh the selected channel. Expand an online
   release to review its notes and rollback support, then confirm the upgrade.
   The list combines all checked releases with verified local manifests
   for the selected channel. It shows newer versions whose
   minimum version requirement is met, newest first. For offline installation,
   select a local version or open **Advanced** and choose the local package
   option. Enter the absolute paths of the signed manifest and package on
   the host. Recent tasks and their audit/backup
   details remain visible after a core restart.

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
manual online checks of selectable stable/beta/rc HTTPS channels, same-origin
manifest and package download, minisign verification, staging, task
persistence), restricted root helper with sudoers template, database backup
and retention, durable task/audit records, health/version checks and
automatic rollback for declared-compatible migrations. Local signed packages
remain supported as the offline path. Broader maintenance notices,
notifications, alerting and operations polish (Phase 4) remain outside this
implementation.
