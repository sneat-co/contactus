# contactus

Contactus — the Sneat **contacts & membership system of record**. A Sneat
**Space** owns **Contacts** (people, companies, pets) and **Members**, each
carrying typed metadata, communication channels, addresses, roles, and
relationships. Contactus answers *"who is connected to this space?"*.

**License:** [AGPL-3.0](LICENSE)

Shared framework and dependency decisions are recorded in the Sneat Libraries
[`TECH-STACK.md`](https://github.com/sneat-co/sneat-libs/blob/main/TECH-STACK.md).
Read it before introducing a cross-cutting frontend dependency.

## Repository layout

This repo hosts two independent toolchains in subdirectories — neither
`package.json` nor `go.mod` lives at the repo root (mirrors the
[`assetus`](https://github.com/sneat-co/assetus) layout):

| Directory | Stack | Description |
|-----------|-------|-------------|
| [`backend/`](backend) | Go | The `contactus` space module (extraction is a separate planned workstream — see [`backend/README.md`](backend/README.md)) |
| [`frontend/`](frontend) | Nx · Angular · Ionic · pnpm | The `contactus-app` standalone app and the `@sneat/extension-contactus-*` libraries (see [Frontend](#frontend)) |

## Backend

The backend is a Sneat **space module** persisted on **Firestore via dalgo**
under `/spaces/{spaceID}/ext/contactus/...`. Its extraction into this repo is a
separate planned workstream; today it lives in
[`github.com/sneat-co/sneat-core-modules/contactus`](https://github.com/sneat-co/sneat-core-modules/tree/main/contactus).
See [`backend/README.md`](backend/README.md).

## Frontend

```bash
cd frontend
pnpm install
npx nx build contactus-app
npx nx run-many -t lint test
```

### Library structure (extension library-architecture convention)

The Contactus frontend uses a contract, a reusable UI package, and a host-facing
runtime. The UI package is justified here because sibling extensions reuse
Contactus components. Cross-extension service calls go through contract
`InjectionToken`s rather than concrete implementation imports. The convention is defined in
[`sneat-co/sneat-libs` → `spec/features/extension-library-architecture`](https://github.com/sneat-co/sneat-libs/tree/main/spec/features/extension-library-architecture/README.md).

| Lib | nx tags | Holds | May depend on |
|-----|---------|-------|---------------|
| [`@sneat/extension-contactus-contract`](../ext-contactus/frontend) | `layer:contract` | Contact/Member DTOs, types, enums, service interfaces, and injection tokens. Sole source: `ext-contactus`. | contracts + foundational packages |
| [`@sneat/extension-contactus-ui`](frontend/libs/extensions/contactus/ui) | `layer:ui` | Reusable components, pipes, and modals. Obtains services via contract tokens. | contract + foundational; never runtime |
| [`@sneat/extension-contactus`](frontend/libs/extensions/contactus/runtime) | `layer:runtime` | Concrete services, pages, routes, and `provideContactus()`. Its public root API is deliberately narrow. | contract + UI + foundational |

The boundary matrix is enforced by `@nx/enforce-module-boundaries` in
`frontend/eslint.config.mjs` (a `layer:ui → layer:runtime` import fails lint).
The runtime is consumed by the composition-root app, which wires
`provideContactus()` at bootstrap (`frontend/apps/contactus-app/src/main.ts`)
to bind the contactus contract tokens to their concrete services, and mounts
`contactusRoutes` from the runtime.

### Cross-extension imports

Another extension may import `@sneat/extension-contactus-ui` when it reuses a
published component, but it must not import `@sneat/extension-contactus`. For
service capabilities a sibling depends on
[`@sneat/extension-contactus-contract`](../ext-contactus/frontend) and injects
tokens such as `CONTACTUS_SPACE_SERVICE`, `CONTACT_SERVICE`, and
`CONTACT_NAV_SERVICE`. The host app binds them via `provideContactus()`.

Only the composition-root app may import the runtime. This keeps the graph
acyclic and lets each extension build against a light, stable contract instead of
the full implementation bundle. If a capability you need from contactus is only in
the runtime, expose it as a contract token/interface in the contract package (per the [`extension-contract-repo`](https://github.com/sneat-co/sneat-libs/tree/main/spec/features/extension-contract-repo/README.md)
and [`extension-library-architecture`](https://github.com/sneat-co/sneat-libs/tree/main/spec/features/extension-library-architecture/README.md)
conventions).

## Standards

This is a **Sneat extension** — build it against the shared platform standards:

- **[Sneat extension standards](https://github.com/sneat-co/sneat-libs/blob/main/docs/extension-standards/README.md)** — backend wiring, frontend apps, and UX conventions.
- **[Frontend UX standards](https://github.com/sneat-co/sneat-specs/blob/main/standards/frontend-ux/README.md)** — cards, buttons, lists, page layout, forms, modals, and loading/empty/error states.
- **[Screen flows & the UI component checklist](https://github.com/sneat-co/sneat-specs/blob/main/standards/frontend-ux/flows.md)** — read **before** building any form, page, or wizard: it covers how screens connect (entry → action → exit) so they don't end up orphaned.

## Funnel channels

Runtime user-flow hand-offs this product takes part in — how it feeds, and is
fed by, the rest of the Sneat ecosystem. Canonical map (all products, chains
and statuses): [backstage `docs/architecture/funnel-map.md`](https://github.com/sneat-co/backstage/blob/main/docs/architecture/funnel-map.md); [the record format](https://github.com/sneat-co/backstage/blob/main/docs/standards/funnel-channels-format.md).

These are **not** spec dependencies — see this product's backstage Idea doc
(`Related Ideas`) for those. Rows are verbatim excerpts of the canonical map;
edit them there, not here.

### Inbound

| ID | Source | Target | Channel | Trigger | Payload | Acquisition role | Status | Evidence |
|---|---|---|---|---|---|---|---|---|
| FC-school-portal-contactus-01 | school-portal | contactus | teacher-contact-cards | Parent opens a teacher's contact details | contactus contact + linkage edge | acquires:sneat-app — parent | planned | ADR 0021 §4 graduated bridge; no code |
| FC-renewon-contactus-01 | renewon | contactus | consented-save-counterparties | User approves a discovered counterparty | contactus contact (company) | acquires:sneat-app — renewer | planned | [`renewon` idea](https://github.com/sneat-co/backstage/blob/main/spec/ideas/renewon.md); repo is a scaffold |
| FC-togethered-contactus-01 | togethered | contactus | co-presence-to-relationship-graph | Someone posts an intent that overlaps another's | `linkage` co-attendee edge + contactus person | retains:sneat-app — regular | planned | [`togethered` idea](https://github.com/sneat-co/backstage/blob/main/spec/ideas/togethered.md) lists the write-back under "Aspirational (not built)" |
