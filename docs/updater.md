# Optional updater service

Miuno ships the core and the optional `miuno-updater` service as separate
programs. The core does not require the updater to build, start or serve
requests. An installation that never deploys the updater keeps its current
deployment process.

The updater is an explicitly administrator-driven single-host service. It
deliberately does not install itself, upgrade itself, download or install
releases in the background, schedule automatic upgrades, or support
multi-node, container or Kubernetes orchestration. Phase 1 is read-only: the
core can report updater capability and verified release metadata, and the
administration page displays it without applying anything.

## Components and permission boundary

- **Core `miuno`** runs as the ordinary service user (`miuno`). It never
  replaces its own files, invokes `systemctl`, or holds upgrade privileges.
  It owns database backups, task confirmation, audit records and the
  administration API. It does not pass database credentials to the updater.
- **`miuno-updater`** runs as the dedicated system user
  `miuno-updater`. It owns updater state, trusted public key loading, signed
  manifest verification, release staging and task state persistence.
- **Privileged helper** (planned for the controlled upgrade phases, not part
  of the Phase 1 installation) is a root-owned executable called by
  `miuno-updater` through a fixed `sudoers` rule. It accepts only the
  whitelisted actions `activate <release-id>` and `restart`: it revalidates
  that the staged release lives under the managed releases directory,
  rechecks its signed manifest and package hash, atomically switches the
  managed release link and restarts only `miuno.service`. It accepts no
  arbitrary paths, units or shell commands.
- **Local IPC**: the core and updater communicate only through a Unix domain
  socket (`/run/miuno-updater/updater.sock` by default), mode `0660`,
  owned by `miuno-updater:miuno-updater`. The core user must be in the
  `miuno-updater` group. The updater checks the caller UID with
  `SO_PEERCRED` against `-allowed-uids` (default `miuno`) and never listens
  on a network address.

The administration endpoints are `GET /api/admin/updater/status` and
`GET /api/admin/updater/releases` (and their `/api/miuno/v1` bindings).
Both require an administrator credential and the application permission
`read:admin:meta`; ordinary users are rejected. Phase 1 exposes no write
action.

## Core configuration

```yaml
updater:
  enabled: true
  socket: /run/miuno-updater/updater.sock
  channel: stable          # stable, beta or rc
  releaseSource: https://releases.example.com/miuno/
  publicKeys:
    - /etc/miuno-updater/keys/release-1.pub
```

- `enabled` defaults to `false`. While disabled the status answer is
  `not_configured` and the core never opens the socket.
- `socket` defaults to `/run/miuno-updater/updater.sock`. When enabled it
  must not be empty.
- `channel` defaults to `stable` and is validated against
  `stable`, `beta` and `rc`.
- `releaseSource` is an operator-visible URL or identifier; when non-empty it
  must parse as an absolute URL with a scheme.
- `publicKeys` is a list of root-managed minisign public key files. Configuration
  validation requires at least one entry when enabled; the core does not read
  the key files. The updater loads them itself and supports rotating several
  keys by listing each `-public-key` flag.

The updater accepts the same channel via `-channel` and key files via repeated
`-public-key` flags. Run `miuno-updater -help` for all flags.

## Unix socket protocol v1

Protocol name: `miuno-updater/1`.

- Transport: one request and one response per accepted Unix socket
  connection. Framing is a single JSON object followed by `\n`.
- Maximum frame size is 1 MiB in either direction. A request larger than the
  limit is answered with `invalid_request`; an oversized response is replaced
  with `internal_error`.
- The core uses a 2 second connect and request deadline by default. The updater
  closes connections after 3 seconds.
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
  "capabilities": ["status", "releases"],
  "tasks": []
}
```

`publicKeys` exposes only key ID and algorithm, never key file paths.
`tasks` contains recent task summaries with `id`, `kind`, `state`,
`fromVersion`, `toVersion`, `createdAt`, `updatedAt` and nullable
`errorCode`. Phase 1 always answers an empty list.

`releases` accepts `{"channel":"stable"}` (or `beta` / `rc`; an omitted
channel uses the updater's configured channel) and returns
`{"channel":"stable","releases":[...]}`. Each release is a signed manifest.
The updater scans `-manifest-dir` (default `<state-dir>/releases`) for
`<name>.json` files, requires the adjacent detached minisign signature
`<name>.json.minisig`, verifies it against the configured trusted keys and
then validates the manifest. A missing or failing signature, malformed JSON,
unknown manifest fields or invalid values fails with `verification_failed`.
Only manifests whose channel matches the requested channel are listed.
Phase 1 does not download packages.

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
  "migrationRollbackCompatible": true
}
```

Validation requires `schemaVersion: 1`, a non-empty `version`, a valid
channel, an absolute `https://` `packageUrl`, a 64-character hexadecimal
`sha256`, positive `size`, and a non-empty `minSupportedVersion`. Missing
`migrationRollbackCompatible` is treated as `false`.

### Protocol errors and core status mapping

Error codes: `invalid_request`, `incompatible_protocol`,
`unsupported_action`, `invalid_params`, `verification_failed`,
`internal_error`.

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

## Task state machine

A task is one upgrade or rollback operation. Only one task may be active at a
time; attempts to create a second active task are rejected. Tasks and their
states are persisted so they remain queryable after a core restart.

States:

`pending` → `preparing` → `backing_up` → `downloading` →
`verifying` → `migrating` → `switching` → `verifying_health` →
`succeeded`

Failure transitions:

- Any active state may go to `failed` with an `errorCode`.
- If the target release declares `migrationRollbackCompatible: true` and
  the database was already migrated, the task may go from `failed` through
  `verifying_health` on the restored previous release to `rolled_back`.
- If migration is incompatible, unconfirmed or the rollback itself fails,
  the task stays in a recovery state (`failed` with
  `manual_recovery_required` / `rollback_failed`) instead of blindly
  switching binaries. The answer exposes the database backup location and
  manual recovery steps.

Task kinds are `upgrade` and `rollback`. Typical task error codes are
`cancelled`, `source_mismatch`, `downgrade_refused`,
`min_version_unsupported`, `download_failed`, `signature_invalid`,
`hash_mismatch`, `backup_failed`, `deep_migration_failed`,
`helper_failed`, `health_check_failed`, `rollback_failed` and
`manual_recovery_required`.

`migrationRollbackCompatible: true` means the signed release asserts that
the migration path to that release is tested for automatic downgrade back to
the directly preceding supported release. It does not authorize automatic
rollback across multiple skipped versions. Absent or false always requires
manual recovery once an irreversible migration ran.

## Planned audit and summary fields

Phase 1 does not create new database tables. The Phase 2 persistence contract
is:

- `updater_task` (recent task summary and lookup): `id`, `kind`,
  `state`, `fromVersion`, `toVersion`, `channel`, `operatorId`,
  `manifestSha256`, `packageSha256`, `backupPath` (nullable), `errorCode`
  (nullable), `createdAt`, `updatedAt`, `startedAt`, `finishedAt`.
- `updater_task_audit` (append-only audit): `id`, `taskId`,
  `actorUserId` (nullable for system transitions), `action`, `fromState`,
  `toState`, `errorCode` (nullable), `detail` (bounded structured JSON
  without credentials or tokens), `createdAt`.

The updater keeps its own local state under `<state-dir>`; the core database
holds only audit records and task summaries. The core database credentials are
never handed to the updater.

## Install the updater (Phase 1)

The unit template is `distribution/miuno-updater.service`. Transfer the
updater binary (packaged separately from the core) to
`/opt/miuno-updater/bin/miuno-updater`.

1. Create the dedicated account and directories:
   ```sh
   useradd --system --home-dir /var/lib/miuno-updater --shell /usr/sbin/nologin miuno-updater
   install -d -m 0755 /opt/miuno-updater/bin
   install -d -m 0750 -o miuno-updater -g miuno-updater /var/lib/miuno-updater /var/lib/miuno-updater/releases
   install -d -m 0755 -o root -g root /etc/miuno-updater/keys
   install -o miuno-updater -g miuno-updater -m 0755 /path/to/miuno-updater /opt/miuno-updater/bin/miuno-updater
   ```
2. Put trusted minisign public keys in `/etc/miuno-updater/keys/`
   (root-owned, not writable by `miuno-updater`). Never place a private key
   on the instance. The unit template names `release-1.pub`; add one
   `-public-key` flag per key for rotation.
3. Let the core user reach the socket:
   ```sh
   usermod -aG miuno-updater miuno
   ```
   Restart the core service after changing its supplementary groups.
4. Install the unit and start it:
   ```sh
   install -m 0644 distribution/miuno-updater.service /etc/systemd/system/miuno-updater.service
   systemctl daemon-reload
   systemctl enable --now miuno-updater.service
   systemctl status miuno-updater.service
   ```
   The unit creates `/run/miuno-updater`, binds the socket mode `0660`,
   and applies `NoNewPrivileges`, read-only system files, private tmp/devices
   and `AF_UNIX` only address family restrictions. The unit does not listen
   on any port.
5. Enable the core configuration block shown above and restart `miuno`.
   Open the administration **Updater** page to confirm `ready`, or leave the
   block disabled to keep the `not_configured` hint.
6. To publish a signed manifest for testing, place
   `<version>.json` and its detached `<version>.json.minisig` in
   `/var/lib/miuno-updater/releases`.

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
   rm -f /etc/systemd/system/miuno-updater.service
   systemctl daemon-reload
   ```
3. Optionally remove `/opt/miuno-updater`, `/etc/miuno-updater` and
   `/var/lib/miuno-updater`, remove the `miuno` user from the
   `miuno-updater` group (restart core afterwards), and delete the
   `miuno-updater` system account. Any signed manifests or staged files are
   deleted with those directories.
4. Existing releases and the current `miuno` deployment layout are left
   untouched; the instance returns to the existing release/upgrade process.

## Phase status

Phase 0 contracts and Phase 1 read-only skeleton are implemented: core
configuration, admin status/releases endpoints, administration page,
`miuno-updater` Unix socket service with peer UID verification and minisign
verification, configuration template and systemd unit. Download, staging,
privileged activation, database backup orchestration, task persistence and
rollback are Phase 2/3 work.
