## 0.14.20 (2026-10-07)

### 🚀 Features

- **backend:** bring all contactus/backend packages to 100.0% statement coverage ([0f5a824](https://github.com/sneat-co/contactus/commit/0f5a824))

### 🩹 Fixes

- **backend:** resolve staticcheck SA9004 and QF1008 linter issues ([8c09fd6](https://github.com/sneat-co/contactus/commit/8c09fd6))
- **ci:** authenticate private Git reads during frontend release ([520c526](https://github.com/sneat-co/contactus/commit/520c526))
- **contact-selector:** preserve existing-only selection flows ([610f70c](https://github.com/sneat-co/contactus/commit/610f70c))
- **contactus:** support selector modal input props ([1860ad8](https://github.com/sneat-co/contactus/commit/1860ad8))
- **contactus:** publish checked protected releases ([cbed846](https://github.com/sneat-co/contactus/commit/cbed846))
- **contactus:** publish checked protected releases ([#110](https://github.com/sneat-co/contactus/pull/110))
- **contactus:** harden existing-only selection and release auth ([#109](https://github.com/sneat-co/contactus/pull/109))
- **space:** ensure contactus space context subscribes properly and members card shows loading state ([56d79fd](https://github.com/sneat-co/contactus/commit/56d79fd))
- **space:** ensure contactus space context subscribes properly and members card shows loading state ([49a4d45](https://github.com/sneat-co/contactus/commit/49a4d45))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok

## 0.14.18 (2026-09-08)

### 🚀 Features

- add Contactus media avatar integration ([a0305bd](https://github.com/sneat-co/contactus/commit/a0305bd))
- add Contactus media avatar integration ([#106](https://github.com/sneat-co/contactus/pull/106))
- **contactus:** validate Space contact references ([048b15f](https://github.com/sneat-co/contactus/commit/048b15f))
- **facade4contactus:** add ContactUserResolver for financial-agreement contact parties ([0d6acc7](https://github.com/sneat-co/contactus/commit/0d6acc7))

### 🩹 Fixes

- create company contacts without person fields ([ad85ec0](https://github.com/sneat-co/contactus/commit/ad85ec0))
- complete contact avatar presentation ([29702a6](https://github.com/sneat-co/contactus/commit/29702a6))
- complete contact avatar media integration ([8f5d597](https://github.com/sneat-co/contactus/commit/8f5d597))
- make frontend build self-contained ([9df61c5](https://github.com/sneat-co/contactus/commit/9df61c5))
- **facade4contactus:** reject non-alphanumeric entity reference IDs ([8349a19](https://github.com/sneat-co/contactus/commit/8349a19))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok
- Claude Fable 5.1

## 0.14.17 (2026-09-06)

### 🩹 Fixes

- **invites:** align member request contract ([3f64483](https://github.com/sneat-co/contactus/commit/3f64483))
- **ui:** describe invite email as queued ([76c10d2](https://github.com/sneat-co/contactus/commit/76c10d2))
- **ui:** distinguish unavailable invites ([021c3c3](https://github.com/sneat-co/contactus/commit/021c3c3))

### ❤️ Thank You

- Alexander Trakhimenok

## 0.14.16 (2026-09-06)

### 🩹 Fixes

- preserve Space after removing another member ([#102](https://github.com/sneat-co/contactus/pull/102))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok

## 0.14.15 (2026-09-06)

### 🩹 Fixes

- configure Contactus member actions ([#101](https://github.com/sneat-co/contactus/pull/101))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok

## 0.14.14 (2026-09-06)

### 🩹 Fixes

- remove Contactus Firebase SDK imports ([#100](https://github.com/sneat-co/contactus/pull/100))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok

## 0.14.13 (2026-09-05)

### 🩹 Fixes

- **contactus:** accept plain Ionic modal inputs without replacing the selector's Angular signal state ([#98](https://github.com/sneat-co/contactus/pull/98))

## 0.14.12 (2026-09-03)

### 🩹 Fixes

- **contactus:** drain deferred renders in the runtime test setup too; guard the drain against fake timers ([#83](https://github.com/sneat-co/contactus/issues/83))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok
- Claude Fable 5.1

## 0.14.11 (2026-09-03)

### 🩹 Fixes

- **contactus:** define requestAnimationFrame for tests unconditionally so deferred Ionic renders cannot fail after teardown ([#83](https://github.com/sneat-co/contactus/pull/83))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok
- Claude Fable 5.1

## 0.14.10 (2026-09-03)

### 🩹 Fixes

- **contactus:** write contact briefs by field path, never the whole map ([492ae61](https://github.com/sneat-co/contactus/commit/492ae61))
- **contactus:** guard the invitus whole-brief write; keep space-module update batches prefix-free ([#77](https://github.com/sneat-co/contactus/issues/77))
- **contactus:** make ArchiveContact work for a contact that holds a member role ([3bb3c59](https://github.com/sneat-co/contactus/commit/3bb3c59))
- **contactus:** name every membership-managing role in the refusal; pin both halves of the archive gate's caller resolution ([4b6313d](https://github.com/sneat-co/contactus/commit/4b6313d))
- **contactus:** make RemoveSpaceMember mark the space-module record as changed ([#81](https://github.com/sneat-co/contactus/pull/81))
- **contactus:** "Leave team" posts to the registered remove_space_member route ([#89](https://github.com/sneat-co/contactus/pull/89))
- **deps:** update module github.com/sneat-co/sneat-ext-contracts/contactus to v0.12.8 ([2960e0c](https://github.com/sneat-co/contactus/commit/2960e0c))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok
- Claude Fable 5.1

## 0.14.9 (2026-09-02)

### 🩹 Fixes

- **contactus:** gate update_contact role writes by the caller's own authority ([2b246d2](https://github.com/sneat-co/contactus/commit/2b246d2))
- ⚠️  **contactus:** gate create_contact roles and consume the shared authority table ([b80e9e1](https://github.com/sneat-co/contactus/commit/b80e9e1))
- ⚠️  **contactus:** refuse caller-supplied cross-space related refs on create_contact ([be15572](https://github.com/sneat-co/contactus/commit/be15572))
- **deps:** update module github.com/dal-go/dalgo to v0.74.2 ([#36](https://github.com/sneat-co/contactus/pull/36))
- **deps:** update module github.com/strongo/delaying to v0.2.5 ([#63](https://github.com/sneat-co/contactus/pull/63))
- **deps:** update module github.com/strongo/strongoapp to v0.31.56 ([#38](https://github.com/sneat-co/contactus/pull/38))
- **packaging:** publish caret peer ranges for @sneat/* (no exact peer pins) ([365f7ee](https://github.com/sneat-co/contactus/commit/365f7ee))

### ⚠️  Breaking Changes

- **contactus:** refuse caller-supplied cross-space related refs on create_contact  ([be15572](https://github.com/sneat-co/contactus/commit/be15572))
- **contactus:** gate create_contact roles and consume the shared authority table  ([b80e9e1](https://github.com/sneat-co/contactus/commit/b80e9e1))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok
- Claude Fable 5
- Claude Fable 5.1

## 0.14.8 (2026-09-01)

### 🩹 Fixes

- **contactus:** keep replayed space watcher alive ([#68](https://github.com/sneat-co/contactus/pull/68))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok

## 0.14.7 (2026-09-01)

### 🩹 Fixes

- **deps:** update javascript dependencies ([#39](https://github.com/sneat-co/contactus/pull/39))

## 0.14.6 (2026-08-31)

### 🩹 Fixes

- **contactus:** allow current assetus contract peer ([3b7a7ab](https://github.com/sneat-co/contactus/commit/3b7a7ab))

### ❤️ Thank You

- Alexander Trakhimenok

## 0.14.5 (2026-08-29)

### 🩹 Fixes

- **contactus:** repair frontend CI checks ([aa742ef](https://github.com/sneat-co/contactus/commit/aa742ef))

### ❤️ Thank You

- Alexander Trakhimenok

## 0.14.4 (2026-08-29)

### 🩹 Fixes

- **contactus:** stabilize progressive member loading ([87e819e](https://github.com/sneat-co/contactus/commit/87e819e))

### ❤️ Thank You

- Alexander Trakhimenok

## 0.14.3 (2026-08-28)

### 🩹 Fixes

- hoist reads before writes in bulk status change and create-contact transactions ([#60](https://github.com/sneat-co/contactus/issues/60))
- **contactus:** render self-add QR codes with better-qr ([c782c22](https://github.com/sneat-co/contactus/commit/c782c22))

### ❤️ Thank You

- Alexander Trakhimenok
- Claude Opus 5

## 0.14.2 (2026-08-26)

### 🩹 Fixes

- **ui:** never leave the join page spinning on an empty invite response ([4a4587d](https://github.com/sneat-co/contactus/commit/4a4587d))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok

## 0.14.1 (2026-08-26)

### 🚀 Features

- **ui:** member-invite + join pages, extracted from sneat.club ([854f23b](https://github.com/sneat-co/contactus/commit/854f23b))

### 🩹 Fixes

- **release:** let nx release own the package versions ([f05a048](https://github.com/sneat-co/contactus/commit/f05a048))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok
- Claude Fable 5

## 0.14.0 (2026-08-25)

### 🚀 Features

- ⚠️  remove @angular/fire, migrate to sneat-libs 0.27.0 ([3ee4c6d](https://github.com/sneat-co/contactus/commit/3ee4c6d))

### ⚠️  Breaking Changes

- remove @angular/fire, migrate to sneat-libs 0.27.0  ([3ee4c6d](https://github.com/sneat-co/contactus/commit/3ee4c6d))
  @sneat/extension-contactus and @sneat/extension-contactus-ui
  drop the @angular/fire peer entirely, add a `firebase` peer, and raise every
  internal @sneat/* peer floor to ^0.27.0 (^0.26.3 -> excluded by sneat-libs
  0.27.0's own peer widening). Consumers must be on sneat-libs ^0.27.0 and
  @angular/fire-free before upgrading past this release; contactus-ui's
  previously published 0.13.x builds silently NullInjectorError against
  sneat-libs 0.27.0's Firestore token (different DI identity), which is why
  this repo publishes first in the fleet wave.
  Validation: `pnpm why -r @angular/fire` empty; lint/test/build green across
  ext-contactus-runtime, ext-contactus-ui and contactus-app (453/453 tests,
  0 skipped, same it() counts as before per touched spec file); dist bundles
  grepped clean of `@angular/fire` import statements; dist peerDependencies
  confirmed floor-raised.

### ❤️ Thank You

- Alexander Trakhimenok
- Claude Fable 5

## 0.13.9 (2026-08-25)

### 🩹 Fixes

- **frontend:** stabilize app tests and bump @sneat packages to 0.26.4 ([32dc330](https://github.com/sneat-co/contactus/commit/32dc330))

### ❤️ Thank You

- Alexander Trakhimenok
- Claude Fable 5

## 0.13.8 (2026-08-24)

### 🩹 Fixes

- align Contactus peers with Sneat 0.26.1 ([0ca0330](https://github.com/sneat-co/contactus/commit/0ca0330))
- update removed member by user record key ([1262300](https://github.com/sneat-co/contactus/commit/1262300))

### ❤️ Thank You

- Alexander Trakhimenok

## 0.13.7 (2026-08-24)

### 🚀 Features

- **frontend:** migrate to Ionic Framework 9 and Angular 22 ([6026a16](https://github.com/sneat-co/contactus/commit/6026a16))

### ❤️ Thank You

- Alexander Trakhimenok

## 0.13.6 (2026-08-17)

### 🩹 Fixes

- **deps:** bump Go dependencies to latest and adopt dalgo v0.64 ([#35](https://github.com/sneat-co/contactus/pull/35))
- **deps:** update module github.com/sneat-co/sneat-go-core to v0.63.1 ([2b1dd7a](https://github.com/sneat-co/contactus/commit/2b1dd7a))
- **deps:** reconcile Angular 21.2 security updates ([0701b33](https://github.com/sneat-co/contactus/commit/0701b33))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok
- Claude Opus 5 (1M context)

## 0.13.5 (2026-08-06)

### 🚀 Features

- **contactus:** adapt conversations through the backend facade ([#30](https://github.com/sneat-co/contactus/pull/30))
- **contactus:** add policy-authorised member promotion ([7d0774b](https://github.com/sneat-co/contactus/commit/7d0774b))

### 🩹 Fixes

- **ci:** authenticate private sneat-co modules via strongo/go-ci-action ([fd7992e](https://github.com/sneat-co/contactus/commit/fd7992e))
- **ci:** point backend job at renamed strongo/cicd reusable workflow ([#38](https://github.com/sneat-co/contactus/issues/38))
- **deps:** update dependency @angular/ssr to v21.2.9 [security] ([#18](https://github.com/sneat-co/contactus/pull/18))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok
- Claude Fable 5
- Claude Opus 4.8

## 0.13.4 (2026-07-16)

### 🩹 Fixes

- **contactus:** allow @sneat core family ^0.23 in peer ranges ([83e11fc](https://github.com/sneat-co/contactus/commit/83e11fc))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok
- Claude Opus 4.8 (1M context)

## 0.13.3 (2026-07-14)

### 🩹 Fixes

- **contactus:** export service module from package entrypoint ([157d269](https://github.com/sneat-co/contactus/commit/157d269))

### ❤️ Thank You

- Alexander Trakhimenok

## 0.13.2 (2026-07-14)

### 🩹 Fixes

- **contactus:** export runtime services ([25bb07c](https://github.com/sneat-co/contactus/commit/25bb07c))

### ❤️ Thank You

- Alexander Trakhimenok

## 0.13.1 (2026-07-14)

### 🩹 Fixes

- **release:** enable conventional Contactus package publishing ([6f069b6](https://github.com/sneat-co/contactus/commit/6f069b6))
- **release:** enable Nx version actions for packages ([ace2845](https://github.com/sneat-co/contactus/commit/ace2845))

### ❤️ Thank You

- Alexander Trakhimenok

# 0.0.0 (2026-07-14)

### 🩹 Fixes

- **release:** enable conventional Contactus package publishing ([6f069b6](https://github.com/sneat-co/contactus/commit/6f069b6))

### ❤️ Thank You

- Alexander Trakhimenok
