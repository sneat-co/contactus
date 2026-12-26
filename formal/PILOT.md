# Lean-as-specification pilot: Space membership

The record of the space-membership half of the SpecScore formal-specifications pilot: plan `formal-specifications-mvp` in `specscore/specscore`, task 8 (part 1: an executable model, a differential test and property tests, with no proofs). Umbrella: `sneat-co/backstage#890`. The work is in this public repository so others can see how it is done.

## Scope

- **Rules:** the membership rules of a Sneat Space, as stated in the Feature [`spec/features/space-membership`](../spec/features/space-membership/README.md): 17 REQs and 27 ACs, on one fixture Space with two owners.
- **Code under test:** `backend/facade4contactus` in this repository (remove, archive, status, delete, role edit, create member, ensure member), and the shared role tables it calls in `sneat-co/sneat-core-modules` `v0.142.2` (`invitus/facade4invitus/grantable_member_role.go`, `server_assigned_space_role.go`, `spaceus/dal4spaceus/space_worker.go`).
- **Baseline:** `origin/main` at `2e2c862`. The Feature's operations table states the intended semantics only. Every place where `origin/main` differs is listed once in its "Known divergences on origin/main" table, with the finding id and whether the unmerged branch `cg-team-mvp` (head `b545c5a`) fixes it; the harness marks those cases expected-mismatch by finding id.
- **Out of scope:** system Spaces, the invite lifecycle (Invitus), Space creation and deletion, hook delivery mechanics, concurrency.
- **Not decided:** the Feature's eight Open Questions, including whether the last owner may leave while members remain. Six of them map to seven named **policy parameters** with today's value (`lastOwnerMayStepDown`, `contributorManages`, `ownerFlagBy`, `actOnHigherRank`, `endingByStatusOrDelete`, `memberLabelBy`, `removeUnbindsDocument`), so the model can run under every answer.

### Scope additions (model author, part 1)

- **Model:** `formal/` (Lean 4 `v4.36.0`, core only): `SpaceMembership/Model.lean` (state, the seven policy parameters, the nine operations with checks in table order, and `consistent`, a computable check of REQ `projections-consistent`), `Fixture.lean`, `Examples.lean` (every AC as `#guard`), and the `membership-oracle` executable. Protocol: [`formal/README.md`](README.md). No theorems or propositions in part 1.
- **One operation beyond the table's rows:** `editContact`, the table's "any other contact edit (names, gender, …) that changes the document", which applies `setRoles` checks 2 and 8 and re-creates an absent brief. Without it F11's non-role path has no model counterpart.
- **`Policy.today.endingByStatusOrDelete = revokeAccess`:** the Feature gives no intended today value (M2). Every delete/status-ending AC is checked under both values.
- **Not expressible:** the "aborted before commit" clause of AC `departure-notified-once-committed` (transactions are out of scope). Covered as "a refused write adds no notice" (M11).
- **Expected mismatches** for the harness are listed in `formal/README.md`, keyed by finding id (F2, F3, F4, F5, F6, F9, F10, F11) and two local keys for the table's unnumbered rows (`D-notices`, `D-delete-missing-doc`).
- **Model findings (M1-M11)** were found by writing the model, not by reading code. Unlike F1-F12, each M repro (except M11) is executed: a `#guard` in `formal/SpaceMembership/Examples.lean` runs it in the model. None was run against Go.

## Cost log

| date | part | activity | agent (runtime/model) | wall-clock minutes | review rounds | tokens |
|---|---|---|---|---|---|---|
| 2026-12-11 | 1 | requirements: read code, specs and the pending branch; write the Feature and this record | local Claude Code subagent (claude-opus-5-5) | 15 | 0 | |
| 2026-12-11 | 1 | requirements fix round: verify Gemini Neon review r1 (4 blockers, 7 majors, 4 minors) against the code; add modes, policy parameters, an operations table, a second owner; 4 new findings | local Claude Code subagent (claude-opus-5-5) | 6 | 1 | |
| 2026-12-11 | 1 | requirements fix round 2: verify Gemini Neon review r2 (2 blockers, 4 majors, 2 minors); operations table to intended semantics only, known-divergences table replaces the mode, rank order and non-default policy branches stated | local Claude Code subagent (claude-opus-5-5) | 3 | 2 | |
| 2026-12-11 | 1 | requirements fix round 3: verify Gemini Neon review r3 (0 blockers, 2 majors, 3 minors); setRoles no-op edits, one rank rule, last-owner wording, signatures, finding references | local Claude Code subagent (claude-opus-5-5) | 1 | 3 | |
| 2026-12-11 | 1 | model: executable Lean 4 model from the Feature text alone (no Go read); 26/27 ACs fully and 1 partly (M11) as 168 `#guard` checks under today's and non-default policies; `membership-oracle` JSON-lines protocol in `formal/README.md`; 11 model findings (M1-M11) | local Claude Code subagent (claude-opus-5-5) | 23 | 1 | |
| 2026-12-11 | 1 | harness: merge `origin/main` (#204); differential test (26 ACs + 3 finding cases, seeded random sequences), property tests, CI job; 0 unexplained mismatches; 1 new finding (F13), M3 confirmed in production, 4 pre-#204 divergences verified fixed | local Claude Code subagent (claude-opus-5-5) | 35 | 0 | |
| 2026-12-11 | 1 | harness fix round 1: Codex Sol review (3 blockers, 4 majors, 2 minors); F13 reclassified and pinned, per-step duplicate-binding exclusion, route decoder, both Lean targets in CI, evidence completeness, quickstart; F13 rule and the two new ACs against Feature `64b56ba` and model `7d6682e`; 1 new finding (F14) | local Claude Code subagent (claude-opus-5-5) | 40 | 1 | |
| 2026-12-11 | 1 | harness fix round 2: Codex Sol review (0 blockers, 1 major, 2 minors); F13-order split from F13 (own rule, counter, pin and README row), narrower F13 property attribution, F14 listed after Feature `552bfbc` | local Claude Code subagent (claude-opus-5-5) | 15 | 2 | |
| 2026-12-11 | fixes | production fixes for F3, F4, F9, F10, F11, F13, F13-order, F14, M3 and D-delete-missing-doc (#213, `d6faaaa`); M3 fixed in the Feature and the model; every pin and divergence rule removed, all suites must agree | local Claude Code subagent (claude-opus-5-5) | 40 | 0 | |
| 2026-12-12 | fixes | fix round 1 on PR #213: Codex Sol review r1 (1 blocker, 3 majors, 2 minors); setRoles 7b, ending ownership by surviving briefs and the user record, binding competition (active documents, every brief, idempotent re-join), fresh module object per transaction attempt, setStatus check order; founder rulings recorded; divergence machinery removed | local Claude Code subagent (claude-opus-5-5) | 30 | 1 | |
| 2026-12-12 | fixes | fix round 2 on PR #213: Codex Sol review r2 (2 majors, 2 minors); restore checks every activated binding, internal pre-binding checked at creation, re-join skip only for Space users, named contact confirmed by its active document, role gate reads the target's brief; binding-per-user property counts active documents | local Claude Code subagent (claude-opus-5-5) | 30 | 1 | |

## Findings

Every finding below was found by reading code against the intent the Feature states; "review" means the independent reviewer (Gemini Neon, round 1 on `f9ce8ff`) found it and the requirements author confirmed it in the code. None was executed: each repro is a scenario on the Feature's fixture, not a run test. None was fixed in part 1; the "issue" column records later fixes (see "Fixes" below).

| id | found by | REQ/AC | description | repro | severity | issue |
|---|---|---|---|---|---|---|
| F1 | spec-reading | Open Question 2; REQ `authority-roles-need-a-grantor` | Two stated intents conflict. `EnsureSpaceMember` with `owner: true` checks only that the actor is a membership manager (`ensure_space_member.go:92-97`), then adds `owner` and `contributor` (`121-129`); `ensure_space_member.go:187-189` and core-modules `grantable_member_role.go:41-48` say managers may mint owners. But `grantable_member_role.go:171-181` says only an owner, admin or creator may write an elevated role and nobody may elevate their own contact. So a contributor, not a grantor, can make anyone an owner, themself included. Internal callers only (sneat-go `pkg/modules/sportius/core_port.go:91` uses the self case on purpose; `pkg/modules/sso/membership.go` uses self-join). Left as an Open Question, not an AC. | By reading, not executed: E (contributor) calls `EnsureSpaceMember{contactID: cE, userID: E, owner: true, authorisation: manager}`; `cE` gains `owner`. | medium (pending ruling) | |
| F2 | spec-reading | REQ `remove-member-authority`, AC `drifted-contact-is-not-self` | On `main`, a contact counts as the caller's own when only its document binds the caller (`update_contact_roles.go:73-74`). With a drifted contact whose brief binds another user, an ordinary member can `remove_space_member` it and evict that other user (`remove_member.go:69-74`). Fixed on the pending `cg-team-mvp` (`b545c5a`). | By reading, not executed: `cX` document binds C, brief binds B; C calls `remove_space_member(cX)`; B leaves `spaces/{S}.userIDs`. | medium (needs drifted data) | |
| F3 | spec-reading | REQ `authority-roles-need-a-grantor`, AC `contact-edit-cannot-restore-briefs` | `remove_space_member` leaves the contact document bound to the removed user, with every role except `member` (`remove_member.go:65-67`). `set_contacts_status` `active` then re-creates a missing brief from that document with no role or membership gate (`set_contact_status.go:169-182`; `ContactBrief` carries `userID` and `roles`). Any Space user can thereby restore an `owner` brief bound to a removed owner. Invitus reads the inviter's current brief when an authority-granting invite is claimed (`grantable_member_role.go:305-315`), and a self-join adds to the existing brief's roles, so the restored brief can confer authority again. | By reading, not executed: A2 removes `cA`; C calls `set_contacts_status([cA], active)`; brief `cA` = {user A, roles [creator, owner, contributor]}. | medium | fixed #213 (`d6faaaa`) |
| F4 | spec-reading | REQ `projections-consistent`, AC `membership-ending-keeps-projections` | `delete_contact` and `set_contacts_status` `archived`/`deleted` remove a member's brief (`delete_contact.go:53`, `set_contact_status.go:164-168`) but leave the user in `spaces/{S}.userIDs`, in the module's `userIDs` and in their own `spaceIDs`. The user keeps access with no brief: the "ghost" that `remove_member.go:124-132` calls pre-existing drift is created by these two routes. `cg-team-mvp` does not change it. | By reading, not executed: B calls `delete_contact(cC)`; `userIDs` still `[A, A2, B, E, C]`, no brief binds C. | medium | fixed #213 (`d6faaaa`) |
| F5 | spec-reading | REQ `membership-ending-gate`, AC `membership-ending-delete-and-status-gated` | `delete_contact` and `set_contacts_status` have no membership gate (`delete_contact.go:32-102`, `set_contact_status.go:50-185`): any Space user can delete or archive the owner's contact, while `remove_space_member` and `archive_contact` require a manager or self. Fixed on the pending `cg-team-mvp` (`b102d3c`, `390a72f`, `b545c5a`). | By reading, not executed: C calls `delete_contact(cA)`; it succeeds. | high (pending fix) | |
| F6 | spec-reading | REQ `projections-consistent`, AC `delete-removes-descendant-briefs` | `delete_contact` marks every descendant `deleted` but removes only the top contact's brief (`delete_contact.go:53`, `70-79`), leaving briefs for deleted contacts. `set_contacts_status` removes the briefs of the whole cascade (`set_contact_status.go:166-167`). Fixed on the pending `cg-team-mvp` (`b545c5a`). | By reading, not executed: `cP` with child `cK`; B calls `delete_contact(cP)`; brief `cK` remains. | low | |
| F7 | spec-reading | REQ `remove-member-authority` | The comment at `remove_member.go:100-106` says no frontend caller reaches `remove_space_member` and that "Leave team" posts to an unregistered path. The frontend now posts to `contactus/remove_space_member` (`frontend/libs/extensions/contactus/runtime/src/lib/services/contact-service.ts:212-217`), from the members list and the member page. The stale comment misstates who can trigger the last-user guard. | Read the two files. | low | |
| F8 | spec-reading | Open Question 7 | Two authority records diverge. `update_contact` role edits and `archive_contact` change only the contact document and brief (`update_contact_roles.go:78-117`, `154-177`); the user record's `spaces[S].roles`, written at join, is never updated. Core-modules' owner/admin gates read that user record (`space_owner_authority.go:83-92`), contrary to their doc "requires the actor to be a current owner" (`29-31`): invite revoke and Space delete (owner), and root Space archive/restore (owner or admin, `spaceus/facade4spaceus/root_space_lifecycle.go:74`). A demoted owner or admin keeps those powers, including archiving a Space others use; a promoted one does not get them. Severity raised from medium after review. | By reading, not executed: A2 calls `update_contact(cA, roles.remove [owner])`; A's user record still has `owner` for `S`; A calls `revoke_space_invites` and passes the owner check. | high | |
| F9 | review | REQ `unbound-member-by-any-user`, `one-binding-per-user`; AC `created-contact-binds-no-user` | `create_member` and `create_contact` copy the request's `person` (a `ContactBase`, which carries `userID`) onto the new document and brief (`create_contact.go:214-215`, `269-278`); only `joined` is cleared (`43-46`), and no uniqueness or manager check applies. Any member can create a contact bound to another member (a second brief for that user, which makes every brief-by-user lookup ambiguous) or to an outsider. | By reading, not executed: C posts `create_member` with `userID: A`; a second brief binds A. | medium | fixed #213 (`d6faaaa`) |
| F10 | review | REQ `one-binding-per-user`, AC `binding-is-unique` (c) | `EnsureSpaceMember` searches only briefs for another contact bound to the user (`ensure_space_member.go:143`). `remove_space_member` leaves the document bound (`remove_member.go:65-67`), so a manager can bind the removed user to a second contact. | By reading, not executed: A2 removes `cA`; A2 calls `EnsureSpaceMember(cK, user A, manager)`; `cA` and `cK` both bind A. | low | fixed #213 (`d6faaaa`) |
| F11 | review | REQ `authority-roles-need-a-grantor`, `projections-consistent` item 5; AC `contact-edit-cannot-restore-briefs` | `update_contact` re-creates a missing brief from the document after any change, gated only on server-assigned roles and regardless of the document's status (`update_contact.go:186-206`). It is a second F3 path (an ordinary member edits a removed owner's contact and restores an `owner` brief bound to them) and it gives `archived` and `deleted` contacts a brief again. | By reading, not executed: A2 removes `cA`; C calls `update_contact(cA, roles.add [adult])`; brief `cA` = {user A, roles [creator, owner, contributor, adult]}. | medium | fixed #213 (`d6faaaa`) |
| F12 | review | Open Question 8; REQ `member-role-not-removed-by-role-edit` | Any Space user may add `member` to any contact by role edit (`grantable_member_role.go:195-199`), so an ordinary member can undo a manager's `archive_contact`, whose own doc names manager-gated `EnsureSpaceMember` as its add side (`archive_contact.go:47-49`). Conflicting stated intents; left as policy `memberLabelBy`. | By reading, not executed: B archives `cE`; C calls `update_contact(cE, roles.add [member])`; `cE` has `member` again. | low (pending ruling) | |
| M1 | model | REQ `one-manager-table`; every role gate | "The caller's brief" is not defined when the user record's `spaces[S].contactID` and the briefs disagree, or several briefs bind the caller (as B's do with the drifted `cX`). The model takes the brief named by `spaces[S].contactID` when it binds the caller, else the binding brief with the smallest contact ID (so the answer does not depend on list order). | Executed in the model: fixture plus `cX` (brief binds B), B's record without `S`, `cX` listed first: the model reads `cB`. | low | |
| M2 | model | Policy `endingByStatusOrDelete`; AC `membership-ending-keeps-projections` | The parameter has two values but its Today cell says "neither" (today's code keeps access, F4), and the AC's implementation note calls that `keepAccess`, a value the table does not list. `Policy.today` therefore has no intended value; the model keeps the two values and defaults to `revokeAccess`. Origin/main mismatches under both (F4). | `#guard`s in `Examples.lean` run the AC under `refuse` and `revokeAccess`. | low (needs ruling with Open Question 4) | |
| M3 | model | REQ `membership-ending-gate`, `membership-ending-effects`, `projections-consistent` item 3, `authority-roles-revoked-by-a-grantor` | `setStatus` archived/deleted and `deleteContact` gate and revoke only for **membership holders**. Once a contact has lost `member` (`archiveContact`), any Space user may delete or archive it: its brief is removed, its user stays a Space user with no brief (item 3 fails), and the last-owner rule is bypassed (an archived last owner's contact can be deleted by an ordinary member, leaving `S` ownerless under `lastOwnerMayStepDown = false`). The Feature's text is the model, so this is a hole in the intent, not a code divergence. | Executed in the model: A `archiveContact(cA)`; C `deleteContact(cA)` is allowed; A in `spaceUsers`, no brief binds A; `consistent` is false. Last-owner variant: `lastOwnerMayStepDown = false`, A2 steps down, A archives `cA`, C deletes `cA`: `owners = []` with users left. | medium | resolved in the Feature, model and Go (#213, `d6faaaa`) |
| M4 | model | REQ `authority-roles-need-a-grantor`; `setRoles` check 8, `setStatus` check 3 | Brief re-creation is gated "as in check 4"; check 4 has a no-self rule and a grantor rule, and the reference does not say whether the no-self rule applies. The REQ says no caller may add an authority role to a contact bound to them "through these paths", including a re-created brief, so the model applies both. | A caller with a grantor role restoring an `owner` brief for a contact bound to themself is Forbidden (`.8` / `setStatus.3`). Executed in the model: `cY` (document binds A2, `[owner]`, no brief); A2 `setRoles(cY, add [adult])` is Forbidden `setRoles.8`, `setStatus([cY], active)` Forbidden `setStatus.3`. | low | |
| M5 | model | REQ `membership-ending-effects` | `revokeAccess` "ends U's access exactly as REQ `remove-member-effects` does". That REQ also removes `member` from the document and, with `removeUnbindsDocument`, unbinds it; the operations table says only that the user "loses access". The model ends access only (user lists and record) and leaves the document's roles to the status change. It also revokes a holder bound only through its document. | `revokeAccess`, B `setStatus([cC], archived)`: executed in the model, `cC` is `archived` and keeps `member` on the document. | low | |
| M6 | model | Policy `actOnHigherRank` (rank rule) | "A contact's rank is the highest of its roles": document or brief roles are not specified. The model takes the highest over both. | Executed in the model: `cW` with document `[owner]`, brief `[member]`; under `actOnHigherRank = false` admin B `removeMember(cW)` is Forbidden. | low | |
| M7 | model | Policy `lastOwnerMayStepDown` | Read literally ("would leave S with Space users but no owner") the rule refuses every removal in a Space that already has no owner. The model reads it as a transition: refused only when the Space had an owner before and would have Space users but none after. | Executed in the model: A2 removes `owner` from `cA`, A from `cA2`; under `false`, B `removeMember(cC)` is allowed. | low | |
| M8 | model | REQ `departure-notified` | The REQ gives the triggers and one exemption but not a full rule for which (contact, user) pairs depart. The model: a user bound by a cascade contact departs when removed from `spaceUsers`, or when that contact stops being a membership holder for them and their record does not name another contact whose brief still binds them with `member`. One notice each, though the REQ allows "at least once". | AC `departure-notified-once-committed` `#guard`s. | low | |
| M9 | model | REQ `remove-member-effects`; `removeMember` row | The operations table applies `removeUnbindsDocument` to every `removeMember`; the REQ only when the brief binds a user. The model follows the REQ. | `removeUnbindsDocument = true`, B `setRoles(cK, add [adult])` then `removeMember(cK)` (brief binds nobody): executed in the model, `cK`'s document keeps `adult`. | low | |
| M10 | model | `setStatus` check 2 | Only the listed documents must exist; a descendant without a document is not mentioned. The model includes it in the cascade and skips it (no status to set), whereas `deleteContact` check 2 refuses it (Other). | Executed in the model: `cP` with child `cGhost` (no document); B `setStatus([cP], archived)` is allowed, `deleteContact(cP)` is Other `deleteContact.2`. | low | |
| M11 | model | AC `departure-notified-once-committed` | "The same call is aborted before commit" cannot be stated: transactions are out of scope and every operation is one atomic step. Covered as "a refused write adds no notice"; the clause is partly covered. | — | low | |

## Part 1, differential and property tests (harness author)

The harness author read the Go code. The model author did not. Code under test: `origin/main` after `sneat-co/contactus#204` (merged into `lean-pilot` as `65c3bcc`; the merge brought the cg-team-mvp membership changes: the member-removal hook, the membership gates on `DeleteContact` and `SetContactsStatus`, the stricter own-contact rule, and descendant briefs). Core-modules is still `v0.142.2`. While the PR was open, `main` moved twice more and was merged in: #208 (`sneat-go-core` v0.90.4, which holds the HTTP error classification used below; merge `b8483dd`, both suites rerun on the CI seed with identical counts) and #211 (frontend dependencies only).

**The Feature's "Known divergences on origin/main" table and the expected-mismatch table in `formal/README.md` were written against `origin/main` before #204 (`2e2c862`).** The harness author did not edit them. In review round 1 their authors re-based both on `8048b08`: Feature `64b56ba`, README in `7d6682e`. Running against current main gives:

| key | pre-#204 table | now, by test |
|---|---|---|
| F2 | diverges, fixed on cg-team-mvp | **agrees** (AC `drifted-contact-is-not-self`: both answer Forbidden and change nothing) |
| F5 | diverges, fixed on cg-team-mvp | **agrees** (AC `membership-ending-delete-and-status-gated`: C on `cB` is Forbidden for delete and for archived status) |
| F6 | diverges, fixed on cg-team-mvp | **agrees** (AC `delete-removes-descendant-briefs`: `cP` and `cK` both `deleted`, neither has a brief) |
| D-notices | diverges, fixed on cg-team-mvp | **agrees** on every step compared. Extension `x` is registered in every case and every random sequence. The departure-AC notices are also pinned separately. |
| F3, F4, F9, F10, F11 | diverge | still diverge. Each is pinned with complete states on both sides, and is a rule in the random runs. |
| D-delete-missing-doc | same class | not exercised: no fixture has a cascade child without a document |

### How it works

- Files: `backend/facade4contactus/membership_harness_test.go` (model state in Go, seeding, projection, op mapping, error table, oracle runner), `membership_differential_test.go` (step comparison, random sequences, evidence), `membership_acceptance_test.go` (the ACs), `membership_property_test.go`, and `.github/workflows/formal-membership.yml`.
- **Per-step comparison.** Go runs each op first, on an in-memory DB (`sneatcoretesting.NewInMemoryTestDB`, the Firestore profile that rejects a read after a write). The harness then asks the oracle the same op, using Go's own projected pre-state as an explicit `fixture`. The two are compared in full: `ok` or the error class, and the whole projected state (spaceUsers, moduleUsers and spaceIDs as sets; briefs; docs with status, roles, userID and children; userRecords with spaces, roles and defaultSpace; and this step's committed notices as a set of tuples). A sequence can therefore go on past a known divergence, and every mismatch is a one-step repro (state, op). The tests also report the shortest failing op prefix from the fixture, shrunk by removing earlier ops one at a time.
- **Op mapping** (the facade each route calls): `createMember`→`CreateMember`, `createContact`→`CreateContact(_, false, _)`, `ensureMember`→`EnsureSpaceMember`, `setRoles`→`UpdateContact{Roles}`, `editContact`→`UpdateContact{Names}` (a new first name each time, so the document really changes), `removeMember`→`RemoveSpaceMember`, `archiveContact`→`ArchiveContact`, `setStatus`→`SetContactsStatus`, `deleteContact`→`DeleteContact`. A created contact's ID comes from its nickname (`person.GenerateIDFromNameOrRandom` takes an unused nickname as is), so both sides use the same ID. The harness checks this.
- **Route decoder.** Every op that has an HTTP route sends its request through that route's own body decoder, `apicore.DecodeRequestBody`, before the facade is called. The decoder does the JSON decoding and then the request's `Validate`, and the route answers every `Validate` failure with 400. A refusal by the decoder is classified by the HTTP status it wrote; the facade then gets the decoded request. This matters for `UpdateContact`, which validates inside its worker after check 0, while the route validates before check 0 (the Feature says so). `ensureMember` is an internal facade and has no decoder. (Review round 1 replaced an earlier shim that called `Validate()` and fed its raw error to the facade classifier.)
- **Error table**, in the HTTP layer's own precedence (`sneat-go-core httpserver/errors_handling.go`):

  | Go error | class |
  |---|---|
  | `httpserver.IsBadRequestError` (`validation` bad-request errors, `facade.ErrBadRequest`) | BadRequest |
  | `httpserver.IsUnauthorizedError` (`facade.ErrUnauthorized`, including `ErrNotSpaceMember`) | Unauthorized |
  | `httpserver.IsForbiddenError` (`facade.ErrForbidden`) | Forbidden |
  | anything else | Other |
  | a recovered panic | Panic (no model counterpart, so always a finding; none occurred) |

- **Notices.** The member-removal hook's queue is a fake. A queued task counts as a notice only if its proof event (the contact authority event) exists after the op. This is the hook's own commit check, so a task queued by a transaction that later failed is not a notice.
- **Divergence rules** (random runs; removed in fix round 1 on PR #213, once no finding was open). While findings were open, a mismatch was tolerated only when a rule for a listed finding fired and Go equalled the rule's exact computation of class and full state (F9 and F10 through a shadow oracle question, F3/F11 by recomputing the brief re-creation, F4 from the model's revokeAccess post-state); the acceptance cases pinned each divergence with complete states on both sides. Now every mismatch fails.
- **Domain exclusion, per step.** Go resolves a user's brief by ranging a map (`GetContactBriefByUserID`). It does this for the caller in role edits and membership checks, for the subject in `ensureMember` and `createContact`, and for user records. With two briefs binding one user, Go's answer for that user is non-deterministic, which is model finding M1 seen from the code side. Only F9 creates such states.
  - Differential: a step is run but not compared when the caller or the op's user is double-bound, or when a contact the op touches (with its cascade) is bound to a double-bound user. Steps before it are compared, even while some user is double-bound. The excluded step still runs in Go, and the sequence ends after it. Each such stop is counted.
  - Properties: on such a step, no-self-elevation and repeated-remove are not checked. The other properties are checked on it, and the sequence ends after it.
  - Why the sequence ends: an intermediate version continued past the excluded step. Its counts then varied between runs (7396 or 7397 agree on the CI seed, locally and in CI). The excluded step's own outcome is not deterministic, and it fed the later pre-states and the generator's next choices; ending the sequence after it made the counts stable over repeated runs. A shrunk repro of a sequence containing such a step might not reproduce, which is why none is kept.
  - (Before review round 1, a sequence stopped before its next op as soon as any user was double-bound, whether or not the op involved that user.)
- **Gate.** `CONTACTUS_MEMBERSHIP_ORACLE` unset: both tests skip, so plain `go test ./...` and the 100% coverage job are unaffected (test files are not in the coverage profile). Set but empty, missing or not executable: FAIL. `MEMBERSHIP_CASES` must be positive. `MEMBERSHIP_SEED` defaults to the clock locally; CI fixes it (`20261211`, 1500 cases). With `MEMBERSHIP_EVIDENCE=<path>` the tests write conformance JSON. It records the method, the tested SHA (`git rev-parse HEAD`; on a `pull_request` run that is GitHub's merge commit, not the PR head), the reference model, the generator, the seed, counts, per-suite outcomes, mismatches with their shortest repro, and `result`. `result` is pass only when all three suites (`differential-acceptance`, `differential-random`, `properties`) are recorded and passed, so a run that aborts before a suite records says fail.
- **Run it locally** (from the repository root):

  ```sh
  (cd formal && lake build membership-oracle)
  cd backend
  CONTACTUS_MEMBERSHIP_ORACLE=$PWD/../formal/.lake/build/bin/membership-oracle \
  MEMBERSHIP_SEED=20261211 MEMBERSHIP_CASES=1500 \
    go test ./facade4contactus -run 'TestMembershipDifferential|TestMembershipProperty' -count=1 -v
  ```

### Results

Figures after review round 1. They were taken against the Feature at `64b56ba` and the model at `7d6682e`, which add check 5a (a self-join confers no authority) and check 6a (a role edit that ends a membership is gated and notified), and which re-base the expected-mismatch list on `origin/main` `8048b08`.

- **Acceptance:** 48 cases over the 28 ACs that production implements, plus 4 finding cases (F13-order, F14, F4+F11, M3), 91 steps.
  - 76 steps agree.
  - 15 are pinned divergences (F3 ×1, F4 ×4, F9 ×2, F10 ×1, F11 ×3, F13 ×1, F13-order ×1, F14 ×2), each matching its pin exactly on both sides.
  - AC `non-default-policy-branches` is model-only.
  - New ACs, both covered:
    - `self-join-acquires-no-authority`: D's self-join onto `cm` is pinned as F13. A's exempt re-join of `cA` must agree.
    - `role-edit-ending-membership-gated`: C's edit on drifted `cB` is refused with no notice; B's and C's edits on drifted `cC` are allowed and notify (`x`, `S`, `cC`, C). All three must agree, and the notices are pinned as well.
  - F2, F5, F6 and the notices have no rule, so they must agree: a mismatch fails as unexplained.
  - The case "invalid input from outsider D" checks that invalid input outranks missing membership: the route validates the body before check 0.
- **Random, CI seed 20261211, 1500 sequences:** 8286 compared steps, the same on every repeated run.
  - 7398 agree; 888 are listed divergences (F4 478, F13-order 171, F9 135, F11 90, F3 7, F10 5, F13 2); **0 unexplained**.
  - 42 sequences ended at a step not compared (ambiguous lookup).
  - Seeds 1, 2, 3, 11, 12, 13, 14 and 22 (2000 each, about 10.7k compared steps each) also gave 0 unexplained.
  - **F13 and F13-order are counted apart** (review round 2). F13 counts only self-joins Go allows, acquiring the contact's authority roles: 2 on the CI seed, 0 or 1 on seeds 1-22.
    - F13-order counts self-joins both refuse, with different classes: 171 on the CI seed, 170-222 on seeds 1-22.
    - In F13-order, the model refuses first at check 5a (Forbidden). Go has no check 5a and refuses at its binding check 7 (BadRequest, for example "contact is already bound to another user"), changing nothing. The Feature and the model both put 5a before 7.
    - Both rules ask the model the same op on a pre-state without the authority roles. F13 needs that answer to be allowed. F13-order needs it to be refused at `ensureMember.7` as BadRequest, and Go's state to be unchanged. A refusal at any other check is unexplained.
    - Harness case `finding:F13-order` pins one (A2 self-joining `cE`, bound to E). `formal/README.md` lists F13-order.
  - Mutation check: with the F13 rule disabled, the run reports unexplained mismatches that shrink to one op from the fixture (for example A2 `ensureMember(cE, user A2, by self_join)`), and the F13 acceptance pin fails.
- **Mutation check:** with the F4 rule disabled, the run fails at once with unexplained mismatches, and the repro shrinks to one op on the standard fixture (`deleteContact(cC)` by B). The tolerance is a rule, not a filter.
- **Properties (production alone), CI seed, 1500 sequences:** 9497 steps, 1352 repeated removes; 38 no-self-elevation and 9 repeated-remove checks skipped as lookup-dependent.
  - These held: never-empty-space; projections-consistent items 1, 2, 4 and 6; refused-op-writes-nothing (no committed transaction write, every stored record byte-identical, no notice); repeated-remove. The repeat of a removal gets the same committed-write, raw-record and notice checks, whether it is allowed or refused.
  - Items 3 and 5 and no-self-elevation broke only in ways attributed to a listed finding or M3: item 3 to F4 (479), F9 (63), M3 (12) and F11 (2); item 5 to F11 (80); no-self-elevation to F3 (3), F9 (3) and F11 (4).
  - **0 unattributed** on the CI seed.
  - F13 on no-self-elevation is attributed only to a self-join by the caller where the role gained was already on the target's brief, and that brief binds the caller afterwards (review round 2: the property reads briefs, so a role only on the document or record would be a different regression).
    - Between the review and `7d6682e`, F13 was not attributed, and seeds 3, 11, 12, 13 and 22 failed on it.
    - With F13 now a listed divergence (the Feature's check 5a), it is attributed like F3, F9 and F11. All nine seeds above give 0 unattributed.
- **Classification of every mismatch:**
  - F3, F4, F9, F10, F11: **production bugs**, already known, unchanged by #204.
  - No model bug was found: wherever the model and Go disagreed, the Feature's intent sided with the model.
  - F14 (new, found by the differential's hand case): Go refuses an unknown status late, as Other. The Feature did not say where to refuse it; it now does (`552bfbc`: `setStatus` check 1 refuses an unknown status as BadRequest, and F14 is a listed divergence).
  - F13 (property test): a production authorization finding at the facade boundary. The model shared it (a model gap) until the Feature added check 5a and the model followed (`7d6682e`); it is now a listed divergence.
  - The property tests confirmed M3 in production.

### Findings from the differential and property tests

Found here, not by reading. None is fixed here.

| id | found by | REQ/AC | description | repro | classification | severity |
|---|---|---|---|---|---|---|
| F13 | property | REQ `access-grant-channels`, `authority-roles-need-a-grantor`, `no-self-elevation` | **A self-join acquires the authority roles already on the contact.** The extension's join decision establishes only that the caller may become a member. `EnsureSpaceMember` (`ensure_space_member.go`) has no separate check on acquiring the contact's existing roles: it refuses only the `owner` flag. So a caller who self-joins a contact that carries `contributor` becomes a membership manager, and one that carries `owner` makes them an owner. Invitus checks exactly this on invite claims (`grantable_member_role.go` `validateClaimedRoleSetStillGrantable`, "contact-takeover bypass"); `EnsureSpaceMember` does not. **When it was found, Go and the model agreed, so the differential could not see it.** The model followed the Feature's text, which then said only that a self-join "MUST NOT grant `owner`" (a model gap). Only the no-self-elevation property caught it. The Feature (`64b56ba`, check 5a, AC `self-join-acquires-no-authority`) and the model (`7d6682e`) now refuse it, so it is a listed divergence. **Reachability through a real extension's join policy is not verified.** | Executed (AC `self-join-acquires-no-authority`, pinned on both sides): B `createContact(roles [contributor], id cm)`; D `ensureMember(cm, user D, by self_join)`. Model: Forbidden `ensureMember.5a`, nothing changes. Go: allowed; D's brief `cm` has `contributor` and `member`, so D is a manager; D's user record names `member` only. The property test also finds self-joins onto contacts carrying `owner`, `admin` and `creator` (seeds 3, 12, 13, 22). | **production bug** (authorization at the facade boundary; security); also a model gap | high (if reachable) |
| F14 | differential (hand case) | Operations table, `setStatus` check 1 | An unknown status is not refused at the request. `SetContactsStatusRequest.Validate` checks only that it is non-blank. Go refuses it only when the contact record is validated on write, after check 0, as Other: an outsider gets Unauthorized and a member gets Other, whose error text is a record-validation failure. The model refuses it as BadRequest at the request (`setStatus.1`). When found, the Feature did not say where an unknown status is refused; `552bfbc` added it to `setStatus` check 1. No write commits. | Executed (finding case `finding:F14`, pinned on both sides): D `setStatus([cC], bogus)`: model BadRequest, Go Unauthorized. B `setStatus([cC], bogus)`: model BadRequest, Go Other. State unchanged on both sides. Listed since `552bfbc`, but no random-run rule tolerates it (the generator only sends known statuses). | was a spec ambiguity; resolved in the Feature (`552bfbc`), now a listed divergence: production answers a client error as Other | low |
| M3 (confirmed) | property | REQ `projections-consistent` item 3 | Model finding M3 happens in production too, and Go agrees with the model. After `archiveContact` removes `member`, an ordinary member may delete or archive the contact, and its user stays a Space user with no brief. | Executed (finding case `finding:M3`): A `archiveContact(cA)`; C `deleteContact(cA)`. Both allowed; A stays in `spaceUsers`, no brief binds A. | spec ambiguity (the Feature's own text) | medium |
| F3/F11 (consequence) | property | REQ `authority-roles-need-a-grantor` | F4 and F11 combine into a self-restoration. A holder whose own contact is archived keeps access (F4). They can then restore their own authority brief by editing their own contact (F11: `update_contact` re-creates the brief for an archived document) or by `setStatus(active)` on it (F3). The model allows the edit but creates no brief for a non-active document, and refuses the status restore (M4's no-self rule). | Executed (finding case `finding:F4+F11`, pinned on both sides; first seen by the property test on seed 7): A2 `setStatus([cA], archived)` (Go: A keeps access, F4); A `setRoles(cA, add [adult])`. Go re-creates A's brief `cA` with `adult`, `contributor`, `creator`, `member`, `owner`; the model changes the document's roles only. | production bug (F3, F11) | medium |

### Spec hygiene found by CI

`specscore spec lint` (the repository's SpecScore lint job) failed on `7388b3b`: `spec/features/space-membership/README.md` line 8 had the Studio toolbar spelled `SpecsCore` instead of `SpecScore` (rule `studio-toolbar#req:toolbar-line-shape`). The harness author may not edit the Feature, so it was recorded here. The coordinator fixed it in `26bb2d5`, and lint passed on that head.

### Model gaps found in review round 1

Both gaps are now closed in the Feature (`64b56ba`) and the model (`7d6682e`). The harness covers both.

- **The membership-ending role edit (B2).** When a brief that binds a user has `member` and its document does not (drift), a role edit copies the document's roles onto the brief, which drops `member`.
  - Go (since #204) runs the membership-ending gate on such an edit and emits a departure notice when it commits. See `update_contact.go:171-198`, and the existing test `member_removal_hook_test.go:707` for both the refusal and the notice.
  - The model copies the roles onto the brief without the gate and without the notice (`Model.lean` `setRoles`), although the Feature's REQ `member-role-not-removed-by-role-edit` requires both.
  - The random fixtures never seed this drift, so the differential has not exercised it.
  - The pre-#204 notice claim above ("agrees on every step compared") holds for the remove, archive, status and delete notices that were exercised, not for this path.
  - Now modelled as check 6a, and covered by AC `role-edit-ending-membership-gated`: refusal with no notice, and two allowed edits with a notice. All three agree with Go.
- **F13** (above): the model shared production's self-join behaviour. Now modelled as check 5a, so it is a listed divergence.

### Review round 1 (Codex Sol on `26bb2d5`: 3 blockers, 4 majors, 2 minors)

| item | change |
|---|---|
| B1 F13 | Reclassified as a production authorization finding. Once the Feature and model added check 5a it became a listed divergence: a random-run rule, the AC pinned on both sides, and a narrow property attribution |
| B2 | Recorded as a model gap; the model now has check 6a, and the AC's three cases must agree (they do) |
| B3 | CI builds both Lean targets: `lake build` (library with every `#guard`) and `lake build membership-oracle` |
| M1 | Duplicate binding excludes single steps whose outcome can depend on the ambiguous lookup, not whole sequences; properties that need no lookup are checked on every step |
| M2 | The repeated removal gets the committed-write, raw-record and notice checks |
| M3 | Ops go through the route's own body decoder; new case where invalid input and missing membership compete. It found F14 |
| M4 | `result` is pass only when all three suites are recorded and passed |
| minors | `LookupEnv` (set but empty fails); quickstart in `formal/README.md`; toolbar note updated |
| tips | CI caches only `~/.elan`, keyed on runner OS and arch, elan version and digest, and `lean-toolchain`; the project is rebuilt from source |

## Fixes (production, PR #213, first round `d6faaaa`)

Branch `membership-fixes`. Each fix turned its finding's pinned acceptance
cases into must-agree expectations, removed its random-run divergence rule and
its property attribution, and added focused unit tests
(`backend/facade4contactus/membership_fixes_test.go`, plus the request
validators' and routes' own tests). Backend statement coverage stays at 100%.

| id | status | fix |
|---|---|---|
| F13, F13-order | fixed | `ensureMember` check 5a: a self-join is refused (Forbidden) when the contact's document or brief roles, or the caller's user-record roles, confer authority. The check runs before the binding checks. A Space user re-joining their own contact is exempt, which keeps the sneat-go SSO sign-in flow working (characterization test) |
| F3, F11 | fixed | a re-created brief takes the grantor rule for its roles (`authorizeBriefRecreation`); `update_contact` re-creates a brief only for an `active` document |
| F4 | fixed | `deleteContact` and `setStatus` archived/deleted end the access of each user a removed brief binds, as `removeMember` does (`membership_ending.go`). The call is refused if it would leave the Space empty, and the departures are notified. This picks `endingByStatusOrDelete = revokeAccess` (Open Question 4), the model's default (M2 resolved) |
| M3 | fixed (Feature) | the gate and the revocation also cover a contact whose brief binds a Space user without `member`. The model gained `revokedBy` and `endsAccess`. A user bound only by a document (a stale duplicate) is not revoked, which narrows M5's "revokes a holder bound only through its document" |
| F9 | fixed for clients | the `create_contact` and `create_member` routes refuse a request that names a user (BadRequest at request validation). Internal callers (sneat-go SSO, sportius) may still pre-bind, but never to a user another brief binds. Closing internal pre-binding too would need a sneat-go change |
| F10 | fixed | `ensureMember` also refuses a user bound by another contact's document, using the existing `userID` query (no new index). As a result, a removed user cannot be bound to a new contact while their old document still binds them (Open Question 6) |
| F14 | fixed | `SetContactsStatusRequest.Validate` accepts only `active`, `archived` and `deleted` |
| D-delete-missing-doc | fixed | `deleteContact` refuses a missing cascade document up front (Other), before the gate |
| F8 | fixed 2026-12-26 | every writer of a brief's roles mirrors them to `spaces[S].roles` of the user record that core-modules reads (REQ `user-record-mirrors-roles`; see "Founder rulings on owners") |

Results after the fixes, CI seed 20261211, 1500 sequences:

- **Acceptance:** 52 cases, 99 steps; all 99 agree, with no pinned divergences.
- **Random:** 8346 compared steps, all agree. There are no divergence rules, and no sequence ended at an uncompared step.
- **Properties:** 9633 steps, 1373 repeated removes. Every property, including every item of projections-consistent, was checked and held, with no attribution.
- **Other seeds:** 1, 2, 3, 7, 13 and 22 (2000 sequences each) gave 0 mismatches and 0 violations.

### Founder rulings (2026-12-12)

- Open Question 4, ending rule: "Revoke access (Recommended)". `endingByStatusOrDelete = revokeAccess` stands.
- F10 binding lookup: "Add userContacts record (Recommended)". A per-Space record `spaces/{spaceID}/ext/contactus/userContacts/{userID}` naming the user's contact, read by ID in the transaction and written on bind and unbind, comes in a follow-up PR with a backfill. PR #213 keeps the `userID` query meanwhile.

### Fix round 1 (Codex Sol review r1 on `264d8d1`)

| item | change |
|---|---|
| blocker | a role edit copies the document's whole role set onto the brief; the brief's effective change now takes the grantor and no-self-elevation rules (`setRoles` check 7b; Feature, model, Go). It predates the PR |
| major 1 | an ending revokes a Space user through the contact their record names when that contact binds them, and through no other; when the record names no such contact, through a contact whose brief binds them while no brief outside the cascade does (Feature vocabulary "ends access"; `namedContact`/`revokedIn` in the model, `namedContact`/`revokedBy` in Go) |
| major 2 | `ensureMember` check 7: a re-join whose contact already binds the user establishes no binding and skips the competition check (SSO re-sign-in); every other brief binding the user, and every other `active` document, competes; archived and deleted documents bind nobody. Because an ended contact's user can now be bound again, re-creating its brief (status restore, contact edit) is refused when another brief binds that user, or when two contacts restored in one call bind the same user (`setStatus` 3b, `setRoles`/`editContact` 8b). A consequence: any edit of a stale active duplicate with no brief, whose user another brief binds, is refused until the duplicate is archived |
| major 3 | `dal4contactus.FreshModulePerAttempt` re-reads the module record into a new object on each retried attempt (in `RunContactusSpaceWorker` and `CreateContact`), pinned by a test that aborts the first attempt and decodes with Firestore's map-merge behaviour. The object reuse itself is in sneat-core-modules (`RunModuleSpaceWorkerWithUserCtx` takes one data object for every attempt) |
| minors | bulk `setStatus` runs every authorization check before it validates or queues a write, and reads the listed contacts once with one visited set for the descendants; the Feature no longer says the fixes are on `origin/main` |
| tips | the divergence-rule, pin and shadow-oracle machinery is removed from the harness |

After the round, CI seed: acceptance 67 cases, 132 of 132 steps agree (15 new cases for the review's scenarios); random 8346 of 8346; properties 0 violations. Seeds 1, 2, 3, 7, 13 and 22 (2000 each): 0 mismatches, 0 violations. The random counts did not change with the round's rules, so the random sequences do not reach them; the hand cases and focused tests carry the round, and as with M3 the model and the Go fix share an author.

### Fix round 2 (Codex Sol review r2 on `41f12d6`)

| item | change |
|---|---|
| major 1 | `setStatus` check 3b checks every binding a restore activates: each cascade document that becomes active and binds a user (descendants included) and each re-created brief, against other contacts' briefs and active documents (the existing `userID` query) and against each other, before any write. The model's 3b does the same; the Go properties gained `one-binding-per-user`, counting briefs and active documents |
| major 2 | an internal `createContact` that pre-binds a user checks competing briefs and active documents in its own transaction; `ensureMember` skips the competition check only when the user is already a Space user (the canonical re-sign-in) |
| minor 1 | `namedContact` reads the named contact's document when its brief cannot confirm the binding and it is outside the cascade; an active document binding the user confirms it, so the user keeps access. The departure notice half is not changed: the member-removal hook still notifies when no brief holds the user's membership any more (the model agrees); changing it means the hook's own-contact check and the model's notice rule |
| edit path | for one rule everywhere, a contact edit's check 8b now also refuses a re-created brief whose user another contact's active document binds (`briefFree` and Go's `userBoundElsewhere`, the same as check 3b) |
| minor 2 | the role gate decides whether the target is the caller's own from the target's brief and document, not from a first-match lookup of the caller's brief. The SSO half (resolving the caller's contact through the user record when two legacy briefs bind them) is a sneat-go change, reported, not made |

After the round, CI seed: acceptance 72 cases, 141 of 141 steps agree; random 8346 of 8346; properties 0 violations (now including `one-binding-per-user`). Seeds 1, 2, 3, 7, 13 and 22: 0 mismatches, 0 violations. Disabling the restore check fails the differential (its acceptance cases) and 2 focused tests, but no random step or property: the random sequences still do not reach it.

### Founder ruling (2026-12-26)

- Archiving a contact always ends its user's access, whichever way it is done; restoring the contact does not give the access back. AC `archive-keeps-access` became `archive-ends-access`, and REQ `archive-drops-member-label` became `archive-ends-membership`. The model's `archiveContact` now takes `endingChecks`, `revokeUser` and `revokeChecks` like `setStatus` and `deleteContact` with a cascade of one contact, and Go's `ArchiveContact` goes through `membershipEnding`. The cases that used `archiveContact` to reach a contact without `member` that binds a Space user (finding M3, AC `brief-without-member-cannot-create`, AC `non-default-policy-branches`) now start from that state.
- After the change, seeds 20261211, 7 and 99 (1500 sequences each): acceptance 76 cases, 151 of 151 steps agree; random sequences 0 mismatches; properties 0 violations.

### Founder rulings on owners (2026-12-26)

- Contributors are blocked from archiving or removing owners and admins: new parameter `contributorEndsGrantors = false` (REQ `grantors-ended-by-grantors`; `creator` is included as the Feature's reading).
- The last owner cannot leave or be removed until someone else is made an owner: `lastOwnerMayStepDown = false` (REQ `last-owner-stays`).
- Model changes: the last-owner check of an ending no longer depends on somebody losing access, because an ending can also remove the brief that makes a user an owner (a drifted duplicate); `owners` counts a Space user whom any brief with `owner` binds (finding M1's lookup of the caller's brief is not used for it); `setRoles` check 6 became 7c, judged on the change to the brief, after the Forbidden checks.
- F8 is fixed with them, as core-modules lets an owner archive the Space by the user record's roles: `mirrorRoles` in the model, `user_space_roles.go` in Go. `ensureMember` now sets the record to the brief's roles instead of adding to the old ones.
- After the change, seeds 20261211, 7 and 99 (1500 sequences each): acceptance 83 cases, 181 of 181 steps agree; random sequences 0 mismatches; properties 0 violations, with the new properties `keeps-an-owner` and `record-mirrors-roles`. The random role vocabulary gained a product string.

## Estimate

**What a Go-native reference model of the same rules would cost, compared with the Lean model.**

- **Size.** The Lean model is 701 lines of rules, 462 lines of AC examples and 275 lines of oracle protocol. A Go model of the same rules would be about the same size as the rules plus examples (about 1,100 lines). Lean's `Except` monad and pattern matching map onto the Feature's "checks in order, first failure decides" as directly as Go's early returns, so neither is shorter. The oracle (275 lines) would disappear. In the harness, the JSON and process plumbing (about 250 of the roughly 2,700 test lines) would become direct calls, and the per-step shadow questions would be function calls.
- **Agent time.** Writing the model is about the same either way (23 minutes here). The Go version would save the protocol design and its README section, perhaps 5 minutes. The harness took about 35 minutes including CI, plus about 40 for review round 1 (much of it re-basing on the updated model). A Go model would save perhaps 5-10 of those minutes (no subprocess, no protocol errors to handle, one fewer re-base). Total: about 15 minutes less, out of about 100.
- **CI and contributors.** Go needs no toolchain. Lean adds a pinned elan, a Lean toolchain download (cached on `lean-toolchain` plus `lake-manifest.json`), and about 1-2 minutes per cold run. Every reader who wants to run it needs elan.
- **What Lean buys.**
  1. *Independence.* A Go model in the same module could import `facade4invitus`'s role tables or the DTO validators, and then the differential would compare production with itself on exactly the questions that matter (who is a grantor, what a request may carry). Lean cannot import them, so every rule is restated from the Feature.
  2. *A path to proofs.* Part 2 can state never-empty-space, projections-consistent and no-self-elevation as theorems over the same definitions. A Go model can only be tested.
  3. *Examples that fail the build.* A Go model would get the same from tests, so this one is a wash.
- **Verdict.**
  - For part 1 alone (testing, no proofs), a Go-native model would have found the same mismatches: F3, F4, F9, F10 and F11 diverge, and F13 comes from a property on production, not from the model. It would have cost about 15-20% less agent time and no CI toolchain. The condition is a rule that the model package imports nothing from production.
  - The Lean model is worth its overhead only if part 2's proofs happen. Its independence advantage is real, but a strict import ban (enforced by a lint rule) gets most of it in Go.

The figures are estimates from this lane's wall-clock and line counts. No Go model was written.
