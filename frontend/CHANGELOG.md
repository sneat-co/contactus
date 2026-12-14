## 0.14.23 (2026-12-14)

### 🚀 Features

- **backend:** generic durable member-removal hook for extensions ([3cee5da](https://github.com/sneat-co/contactus/commit/3cee5da))
- **backend:** member-removal hook records the founder's Task 20 rulings ([ae36e67](https://github.com/sneat-co/contactus/commit/ae36e67))
- **backend:** durable member-removal hook (CodeGrapher Team Task 20) ([#204](https://github.com/sneat-co/contactus/pull/204))

### 🩹 Fixes

- **backend:** gate membership-ending DeleteContact and SetContactsStatus ([b102d3c](https://github.com/sneat-co/contactus/commit/b102d3c))
- **backend:** member-removal hook decides who left from briefs too; review round 1 ([390a72f](https://github.com/sneat-co/contactus/commit/390a72f))
- **backend:** refuse an invite claim of a contact whose document names another user ([2ebe1cb](https://github.com/sneat-co/contactus/commit/2ebe1cb))
- **backend:** member-removal hook decides departures on the user's own evidence; review round 2 ([b545c5a](https://github.com/sneat-co/contactus/commit/b545c5a))
- **backend:** member-removal hook review round 3 ([4faf5d4](https://github.com/sneat-co/contactus/commit/4faf5d4))
- **backend:** UpdateContact reads holder evidence before ending a membership ([1fd7469](https://github.com/sneat-co/contactus/commit/1fd7469))
- **backend:** a fixed-ID contact create cannot replace a member brief ([5a2a0e7](https://github.com/sneat-co/contactus/commit/5a2a0e7))
- **deps:** update module github.com/sneat-co/sneat-go-core to v0.90.4 ([d49a97d](https://github.com/sneat-co/contactus/commit/d49a97d))
- **deps:** update module github.com/sneat-co/sneat-go-core to v0.90.4 ([#208](https://github.com/sneat-co/contactus/pull/208))
- **deps:** update sneat-co dependencies to v0.27.56 ([f4b660c](https://github.com/sneat-co/contactus/commit/f4b660c))
- **deps:** update sneat-co dependencies to v0.27.56 ([#211](https://github.com/sneat-co/contactus/pull/211))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.142.3 ([5d2e2c7](https://github.com/sneat-co/contactus/commit/5d2e2c7))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.142.3 ([#212](https://github.com/sneat-co/contactus/pull/212))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.142.4 ([3cd0bf5](https://github.com/sneat-co/contactus/commit/3cd0bf5))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.142.4 ([#215](https://github.com/sneat-co/contactus/pull/215))
- **deps:** update module github.com/sneat-co/sneat-go-core to v0.91.1 ([1a3178e](https://github.com/sneat-co/contactus/commit/1a3178e))
- **deps:** update module github.com/sneat-co/sneat-go-core to v0.91.1 ([#216](https://github.com/sneat-co/contactus/pull/216))
- **deps:** update sneat-co dependencies ([cc7159c](https://github.com/sneat-co/contactus/commit/cc7159c))
- **deps:** update sneat-co dependencies ([#217](https://github.com/sneat-co/contactus/pull/217))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.142.6 ([61d64ae](https://github.com/sneat-co/contactus/commit/61d64ae))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.142.6 ([#218](https://github.com/sneat-co/contactus/pull/218))
- **deps:** update sneat-co dependencies ([b0c5b79](https://github.com/sneat-co/contactus/commit/b0c5b79))
- **deps:** update sneat-co dependencies ([#220](https://github.com/sneat-co/contactus/pull/220))
- **deps:** update sneat-co dependencies ([783a84a](https://github.com/sneat-co/contactus/commit/783a84a))
- **deps:** update sneat-co dependencies ([#222](https://github.com/sneat-co/contactus/pull/222))
- **deps:** update sneat-co dependencies to v0.27.61 ([327764a](https://github.com/sneat-co/contactus/commit/327764a))
- **deps:** update sneat-co dependencies to v0.27.61 ([#224](https://github.com/sneat-co/contactus/pull/224))
- **deps:** update dependency @sneat/auth-ui to v0.27.61 ([b690a38](https://github.com/sneat-co/contactus/commit/b690a38))
- **deps:** update dependency @sneat/auth-ui to v0.27.61 ([#225](https://github.com/sneat-co/contactus/pull/225))
- **invites:** use shared sign-in before accepting ([2287af7](https://github.com/sneat-co/contactus/commit/2287af7))
- **invites:** use shared sign-in when accepting a Contactus invitation ([#223](https://github.com/sneat-co/contactus/pull/223))
- **membership:** close findings F3, F4, F9, F10, F11, F13, F14, M3 ([d6faaaa](https://github.com/sneat-co/contactus/commit/d6faaaa))
- **membership:** address review r1 on #213 ([#213](https://github.com/sneat-co/contactus/issues/213))
- **membership:** named-contact precedence and no duplicate brief on restore ([2b1907f](https://github.com/sneat-co/contactus/commit/2b1907f))
- **membership:** one brief per user when restoring several contacts ([79d0465](https://github.com/sneat-co/contactus/commit/79d0465))
- **membership:** address review r2 on #213 ([#213](https://github.com/sneat-co/contactus/issues/213))
- **membership:** one binding rule for the edit path; newcomer test ([adea9a8](https://github.com/sneat-co/contactus/commit/adea9a8))
- **membership:** close findings F3, F4, F9, F10, F11, F13, F14, M3 ([#213](https://github.com/sneat-co/contactus/pull/213))
- **security:** patch transitive cross-spawn ([b4672ae](https://github.com/sneat-co/contactus/commit/b4672ae))
- **security:** patch transitive cross-spawn ([#221](https://github.com/sneat-co/contactus/pull/221))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok

## 0.14.22 (2026-12-11)

### 🚀 Features

- **contactus-ui:** role tabs per space type, configurable by the app ([c54833c](https://github.com/sneat-co/contactus/commit/c54833c))
- **contactus-ui:** role tabs per space type, configurable by the app ([#206](https://github.com/sneat-co/contactus/pull/206))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok

## 0.14.21 (2026-12-11)

### 🚀 Features

- verify current member roles against an original space epoch ([566f8c4](https://github.com/sneat-co/contactus/commit/566f8c4))
- **contactus:** verify current canonical owner contact in session ([a649612](https://github.com/sneat-co/contactus/commit/a649612))
- **contactus:** verify current canonical owner contact in session ([#135](https://github.com/sneat-co/contactus/pull/135))
- **contactus:** fence project access on membership lifecycle ([8b23b0a](https://github.com/sneat-co/contactus/commit/8b23b0a))
- **contactus:** emit native authority events and enroll legacy epochs ([5f83051](https://github.com/sneat-co/contactus/commit/5f83051))
- **contactus:** fence project access on membership lifecycle ([4530984](https://github.com/sneat-co/contactus/commit/4530984))
- **contactus:** expose transaction-scoped room membership proof ([4b9eba3](https://github.com/sneat-co/contactus/commit/4b9eba3))
- **contactus:** expose transaction-scoped room membership proof ([#154](https://github.com/sneat-co/contactus/pull/154))
- **contactus:** protect server-assigned private Space roles ([#155](https://github.com/sneat-co/contactus/pull/155))
- **contactus:** SearchSpaceContactBriefs over a Space's brief list ([27a1b61](https://github.com/sneat-co/contactus/commit/27a1b61))
- **contactus:** search a Space's contact briefs ([#156](https://github.com/sneat-co/contactus/pull/156))
- **contactus:** EnsureNonMemberUserContact for invited non-member guests ([d0212a6](https://github.com/sneat-co/contactus/commit/d0212a6))
- **contactus:** EnsureNonMemberUserContact for invited non-member guests ([#157](https://github.com/sneat-co/contactus/pull/157))
- **contactus:** list members of company and team spaces; fix mass-invite links ([b719f51](https://github.com/sneat-co/contactus/commit/b719f51))
- **landings:** serve contactius.app as assets-only static (no Worker script) ([5e4717e](https://github.com/sneat-co/contactus/commit/5e4717e))
- **landings:** serve contactius.app as assets-only static (no Worker script) ([#116](https://github.com/sneat-co/contactus/pull/116))

### 🩹 Fixes

- patch Undici advisory in landing dependencies ([8e2f7fc](https://github.com/sneat-co/contactus/commit/8e2f7fc))
- do not send Firebase providerId as authProvider to init_user_record ([0f73c1a](https://github.com/sneat-co/contactus/commit/0f73c1a))
- do not send Firebase providerId as authProvider to init_user_record ([#117](https://github.com/sneat-co/contactus/pull/117))
- **backend:** align go.sum with record v0.1.5 ([f99e8ff](https://github.com/sneat-co/contactus/commit/f99e8ff))
- **backend:** tidy go.mod and go.sum ([1f8d4dd](https://github.com/sneat-co/contactus/commit/1f8d4dd))
- **backend:** sync go.sum with tidy for renovate digest update ([db647c4](https://github.com/sneat-co/contactus/commit/db647c4))
- **contactus:** reuse shared contact name helpers ([a3a4ba0](https://github.com/sneat-co/contactus/commit/a3a4ba0))
- **contactus:** reuse shared contact name helpers ([#105](https://github.com/sneat-co/contactus/pull/105))
- **contactus:** preserve native cohort repairs and transition provenance ([8ff8977](https://github.com/sneat-co/contactus/commit/8ff8977))
- **contactus:** contact search skips title-less, name-less briefs ([2dfdfdf](https://github.com/sneat-co/contactus/commit/2dfdfdf))
- **contactus:** keep the contacts page watching its space's contacts ([f3ee0fc](https://github.com/sneat-co/contactus/commit/f3ee0fc))
- **contactus:** company and team members are added by a personal invite ([0d4bf0c](https://github.com/sneat-co/contactus/commit/0d4bf0c))
- **contactus:** a company or team member is created with an unknown age group ([2bc1ca5](https://github.com/sneat-co/contactus/commit/2bc1ca5))
- **contactus:** new-member waits for the space type; review follow-ups ([1b68f03](https://github.com/sneat-co/contactus/commit/1b68f03))
- **contactus:** no stray "or" when self-add is not offered ([9cebb6c](https://github.com/sneat-co/contactus/commit/9cebb6c))
- **contactus:** no "No members" under "Loading..."; full-width Add member ([1bd1155](https://github.com/sneat-co/contactus/commit/1bd1155))
- **contactus:** string column sizes; hide gender when required so; readiness test ([ff21eff](https://github.com/sneat-co/contactus/commit/ff21eff))
- **contactus:** contacts and members for company and team spaces ([#201](https://github.com/sneat-co/contactus/pull/201))
- **deps:** patch Undici advisory resolutions ([#113](https://github.com/sneat-co/contactus/pull/113))
- **deps:** resolve remaining security advisories ([9103b73](https://github.com/sneat-co/contactus/commit/9103b73))
- **deps:** resolve remaining security advisories ([#114](https://github.com/sneat-co/contactus/pull/114))
- **deps:** update dependency @angular/ssr to v22.1.7 [security] ([f7e96ce](https://github.com/sneat-co/contactus/commit/f7e96ce))
- **deps:** update dependency @angular/ssr to v22.1.7 [security] ([#121](https://github.com/sneat-co/contactus/pull/121))
- **deps:** update dependency @angular/platform-server to v22.2.1 [security] ([49ba18e](https://github.com/sneat-co/contactus/commit/49ba18e))
- **deps:** update dependency @angular/platform-server to v22.2.1 [security] ([#123](https://github.com/sneat-co/contactus/pull/123))
- **deps:** update dependency @angular/router to v22.2.1 [security] ([0faf5a7](https://github.com/sneat-co/contactus/commit/0faf5a7))
- **deps:** update dependency @angular/router to v22.2.1 [security] ([#124](https://github.com/sneat-co/contactus/pull/124))
- **deps:** update module github.com/dal-go/record to v0.1.5 ([96a880a](https://github.com/sneat-co/contactus/commit/96a880a))
- **deps:** update module github.com/dal-go/record to v0.1.5 ([#130](https://github.com/sneat-co/contactus/pull/130))
- **deps:** update javascript dependencies ([a1e033e](https://github.com/sneat-co/contactus/commit/a1e033e))
- **deps:** update javascript dependencies ([#137](https://github.com/sneat-co/contactus/pull/137))
- **deps:** update sneat-co dependencies ([4fd6c7c](https://github.com/sneat-co/contactus/commit/4fd6c7c))
- **deps:** update sneat-co dependencies ([#133](https://github.com/sneat-co/contactus/pull/133))
- **deps:** update github.com/sneat-co/sneat-ext-contracts/contactus digest to b2f1c74 ([689afa6](https://github.com/sneat-co/contactus/commit/689afa6))
- **deps:** update github.com/sneat-co/sneat-ext-contracts/contactus digest to b2f1c74 ([#143](https://github.com/sneat-co/contactus/pull/143))
- **deps:** update javascript dependencies ([70eb94c](https://github.com/sneat-co/contactus/commit/70eb94c))
- **deps:** update javascript dependencies ([#146](https://github.com/sneat-co/contactus/pull/146))
- **deps:** @sneat/extension-calendarius-contract 0.28.0 ([#144](https://github.com/sneat-co/contactus/pull/144))
- **deps:** keep 0.27 consumers in contactus-ui's calendarius peer range ([c80e082](https://github.com/sneat-co/contactus/commit/c80e082))
- **deps:** update sneat-co dependencies ([ab3fe69](https://github.com/sneat-co/contactus/commit/ab3fe69))
- **deps:** update sneat-co dependencies ([#160](https://github.com/sneat-co/contactus/pull/160))
- **deps:** update sneat-co dependencies ([9a27a29](https://github.com/sneat-co/contactus/commit/9a27a29))
- **deps:** update sneat-co dependencies ([#161](https://github.com/sneat-co/contactus/pull/161))
- **deps:** update sneat-co dependencies ([ad1dc47](https://github.com/sneat-co/contactus/commit/ad1dc47))
- **deps:** update sneat-co dependencies ([#162](https://github.com/sneat-co/contactus/pull/162))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.128.15 ([9f47d32](https://github.com/sneat-co/contactus/commit/9f47d32))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.128.15 ([#163](https://github.com/sneat-co/contactus/pull/163))
- **deps:** update sneat-co dependencies ([743ba49](https://github.com/sneat-co/contactus/commit/743ba49))
- **deps:** update sneat-co dependencies ([#164](https://github.com/sneat-co/contactus/pull/164))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.129.4 ([ffa889e](https://github.com/sneat-co/contactus/commit/ffa889e))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.129.4 ([#165](https://github.com/sneat-co/contactus/pull/165))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.131.0 ([2d4f06b](https://github.com/sneat-co/contactus/commit/2d4f06b))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.131.0 ([#166](https://github.com/sneat-co/contactus/pull/166))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.132.0 ([df008d6](https://github.com/sneat-co/contactus/commit/df008d6))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.132.0 ([#167](https://github.com/sneat-co/contactus/pull/167))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.133.0 ([12d864d](https://github.com/sneat-co/contactus/commit/12d864d))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.133.0 ([#169](https://github.com/sneat-co/contactus/pull/169))
- **deps:** update sneat-co dependencies ([bfd79a1](https://github.com/sneat-co/contactus/commit/bfd79a1))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.135.0 ([#170](https://github.com/sneat-co/contactus/pull/170))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.135.3 ([0f9c105](https://github.com/sneat-co/contactus/commit/0f9c105))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.135.3 ([#174](https://github.com/sneat-co/contactus/pull/174))
- **deps:** update third-party non-major dependencies ([5e5d608](https://github.com/sneat-co/contactus/commit/5e5d608))
- **deps:** update third-party non-major dependencies ([#172](https://github.com/sneat-co/contactus/pull/172))
- **deps:** update module github.com/sneat-co/sneat-go-core to v0.87.2 ([f723dba](https://github.com/sneat-co/contactus/commit/f723dba))
- **deps:** update module github.com/sneat-co/sneat-go-core to v0.87.2 ([#175](https://github.com/sneat-co/contactus/pull/175))
- **deps:** update sneat-co dependencies ([a07cf2e](https://github.com/sneat-co/contactus/commit/a07cf2e))
- **deps:** update sneat-co dependencies ([#176](https://github.com/sneat-co/contactus/pull/176))
- **deps:** update sneat-co dependencies ([fd4d58c](https://github.com/sneat-co/contactus/commit/fd4d58c))
- **deps:** update sneat-co dependencies ([#177](https://github.com/sneat-co/contactus/pull/177))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.135.9 ([bc62be3](https://github.com/sneat-co/contactus/commit/bc62be3))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.135.9 ([#178](https://github.com/sneat-co/contactus/pull/178))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.135.10 ([f97cb5a](https://github.com/sneat-co/contactus/commit/f97cb5a))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.135.10 ([#179](https://github.com/sneat-co/contactus/pull/179))
- **deps:** update module github.com/sneat-co/sneat-go-core to v0.87.6 ([879aa93](https://github.com/sneat-co/contactus/commit/879aa93))
- **deps:** update module github.com/sneat-co/sneat-go-core to v0.87.6 ([#180](https://github.com/sneat-co/contactus/pull/180))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.135.12 ([1049085](https://github.com/sneat-co/contactus/commit/1049085))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.135.12 ([#181](https://github.com/sneat-co/contactus/pull/181))
- **deps:** update sneat-co dependencies ([fd66295](https://github.com/sneat-co/contactus/commit/fd66295))
- **deps:** update sneat-co dependencies ([#182](https://github.com/sneat-co/contactus/pull/182))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.135.14 ([00f90b3](https://github.com/sneat-co/contactus/commit/00f90b3))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.135.14 ([#183](https://github.com/sneat-co/contactus/pull/183))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.135.15 ([7a06f61](https://github.com/sneat-co/contactus/commit/7a06f61))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.135.15 ([#184](https://github.com/sneat-co/contactus/pull/184))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.137.0 ([8e3c7b2](https://github.com/sneat-co/contactus/commit/8e3c7b2))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.137.0 ([#185](https://github.com/sneat-co/contactus/pull/185))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.137.1 ([c2c59f6](https://github.com/sneat-co/contactus/commit/c2c59f6))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.137.1 ([#186](https://github.com/sneat-co/contactus/pull/186))
- **deps:** update sneat-co dependencies ([1f5cdc6](https://github.com/sneat-co/contactus/commit/1f5cdc6))
- **deps:** update sneat-co dependencies ([#187](https://github.com/sneat-co/contactus/pull/187))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.138.1 ([3988e26](https://github.com/sneat-co/contactus/commit/3988e26))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.138.1 ([#188](https://github.com/sneat-co/contactus/pull/188))
- **deps:** update sneat-co dependencies ([9f488a6](https://github.com/sneat-co/contactus/commit/9f488a6))
- **deps:** update sneat-co dependencies ([#189](https://github.com/sneat-co/contactus/pull/189))
- **deps:** update sneat-co dependencies ([930e40b](https://github.com/sneat-co/contactus/commit/930e40b))
- **deps:** update sneat-co dependencies ([#191](https://github.com/sneat-co/contactus/pull/191))
- **deps:** update sneat-co dependencies ([2d4d9d4](https://github.com/sneat-co/contactus/commit/2d4d9d4))
- **deps:** update sneat-co dependencies ([#192](https://github.com/sneat-co/contactus/pull/192))
- **deps:** update third-party non-major dependencies ([fab43ea](https://github.com/sneat-co/contactus/commit/fab43ea))
- **deps:** update third-party non-major dependencies ([#190](https://github.com/sneat-co/contactus/pull/190))
- **deps:** update sneat-co dependencies ([e7b704a](https://github.com/sneat-co/contactus/commit/e7b704a))
- **deps:** update sneat-co dependencies ([#193](https://github.com/sneat-co/contactus/pull/193))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.141.2 ([77955ee](https://github.com/sneat-co/contactus/commit/77955ee))
- **deps:** update module github.com/sneat-co/sneat-core-modules to v0.141.2 ([#194](https://github.com/sneat-co/contactus/pull/194))
- **deps:** update sneat-co dependencies ([719cb09](https://github.com/sneat-co/contactus/commit/719cb09))
- **deps:** update sneat-co dependencies ([#195](https://github.com/sneat-co/contactus/pull/195))
- **deps:** update sneat-co dependencies ([b4c2c7b](https://github.com/sneat-co/contactus/commit/b4c2c7b))
- **deps:** update sneat-co dependencies ([#196](https://github.com/sneat-co/contactus/pull/196))
- **deps:** update sneat-co dependencies ([4ce2415](https://github.com/sneat-co/contactus/commit/4ce2415))
- **deps:** update sneat-co dependencies ([#197](https://github.com/sneat-co/contactus/pull/197))
- **deps:** update sneat-co dependencies ([7ead9a4](https://github.com/sneat-co/contactus/commit/7ead9a4))
- **deps:** update sneat-co dependencies ([#198](https://github.com/sneat-co/contactus/pull/198))
- **deps:** update sneat-co dependencies to v0.27.55 ([c30cb33](https://github.com/sneat-co/contactus/commit/c30cb33))
- **deps:** update sneat-co dependencies to v0.27.55 ([#199](https://github.com/sneat-co/contactus/pull/199))
- **ui:** explain refused invites on the join page ([e5bb22a](https://github.com/sneat-co/contactus/commit/e5bb22a))
- **ui:** keep the gated invite copy product-neutral ([5e9d231](https://github.com/sneat-co/contactus/commit/5e9d231))
- **ui:** keep members and refused invitees moving on the join page ([4b378f3](https://github.com/sneat-co/contactus/commit/4b378f3))
- **ui:** do not assume who opened an accepted invite link ([3ee5e4f](https://github.com/sneat-co/contactus/commit/3ee5e4f))
- **ui:** show clear join page states for invite refusals ([#134](https://github.com/sneat-co/contactus/pull/134))

### ❤️ Thank You

- Alexander Trakhimenok @trakhimenok
- trakhimenok @trakhimenok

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
