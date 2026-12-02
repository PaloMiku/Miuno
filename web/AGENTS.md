# Frontend engineering guide

Read the [repository guide](../AGENTS.md). `web/` is the Vue 3 and pnpm client workspace. Use the Go backend for Miuno. The workspace manifest retains some upstream Misskey scripts that refer to the upstream Node backend.

| Area | Source |
| --- | --- |
| Pages, components, routes, and boot code | [`packages/frontend/src/`](packages/frontend/src/) |
| Shared client and styling code | [`packages/frontend-shared/`](packages/frontend-shared/) |
| Embedded client and service worker | [`packages/frontend-embed/`](packages/frontend-embed/) and [`packages/sw/`](packages/sw/) |
| Translations | [`locales/`](locales/) and the [i18n generator](packages/i18n/build.ts) |
| API clients | [Miuno v1 SDK](../sdk/typescript/src/miuno.ts), [built-in request adapter](packages/frontend/src/utility/misskey-api.ts), and [Misskey client library](packages/misskey-js/) |

- Preserve the built-in client's strict Miuno v1 dispatch for business operations. Coordinate changes to routes, parameters, responses, and authentication with the [server guide](../internal/server/AGENTS.md). Keep non-business routes such as streaming and MiAuth on their own contracts.
- Preserve existing translations. Make locale changes in `locales/` and keep the i18n package's generated declarations aligned through its generator. Keep Miuno branding in the existing assets and locale sources. [`check-miuno-brand-assets.sh`](../scripts/check-miuno-brand-assets.sh) checks the shipping brand assets.
- Keep changes to inherited packages and locale files within the existing upstream divergence budget. Use [`check-upstream.sh`](../scripts/check-upstream.sh) and [`divergence-budget.txt`](../scripts/divergence-budget.txt) as the source for its scope and limit. Lower the budget when differences are removed.
- Keep build outputs out of source. [`scripts/frontend-assets.sh`](../scripts/frontend-assets.sh) stages the client, embedded client, assets, and service worker for the Go server.

## Verification

When execution is in scope, start with the affected package tests or typecheck. Use `web/.node-version` and the pnpm version in [`package.json`](package.json). In `web/`, install with `pnpm install --frozen-lockfile`. [`verify.yml`](../.github/workflows/verify.yml) builds the shared i18n, Misskey client, and game packages before `pnpm lint`, which also checks declarations. It uses `pnpm build-pre && pnpm -r build` and `pnpm --filter frontend typecheck` for bundle verification.

From the repository root, apply `node web/scripts/check-spdx.mjs`, `bash scripts/check-upstream.sh`, and the relevant brand or API checks. API call changes should include `bash scripts/check-contract.sh`. Use the [root validation levels](../AGENTS.md#validation-levels) for the full gate.
