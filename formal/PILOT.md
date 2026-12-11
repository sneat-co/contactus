# Lean-as-specification pilot: Space membership

The record of the space-membership half of the SpecScore formal-specifications pilot: plan `formal-specifications-mvp` in `specscore/specscore`, task 8 (part 1: an executable model, a differential test and property tests, with no proofs). Umbrella: `sneat-co/backstage#890`. The work is in this public repository so others can see how it is done.

## Scope

- **Rules:** the membership rules of a Sneat Space, as stated in the Feature [`spec/features/space-membership`](../spec/features/space-membership/README.md): 17 REQs and 26 ACs.
- **Code under test:** `backend/facade4contactus` in this repository (remove, archive, status, delete, role edit, create member, ensure member), and the shared role tables it calls in `sneat-co/sneat-core-modules` `v0.142.2` (`invitus/facade4invitus/grantable_member_role.go`, `server_assigned_space_role.go`, `spaceus/dal4spaceus/space_worker.go`).
- **Baseline:** `origin/main` at `2e2c862`. Three REQs (`membership-ending-gate`, `departure-notified`, and the SELF rule in `remove-member-authority`) describe the end state of the unmerged branch `cg-team-mvp` (head `b545c5a`), and say so.
- **Out of scope:** system Spaces, the invite lifecycle (Invitus), Space creation and deletion, hook delivery mechanics, concurrency.
- **Not decided:** the Feature's seven Open Questions, including whether the last owner may leave while members remain. A model must leave these as parameters or pin today's behaviour as provisional.

## Cost log

| date | part | activity | agent (runtime/model) | wall-clock minutes | review rounds | tokens |
|---|---|---|---|---|---|---|
| 2026-12-11 | 1 | requirements: read code, specs and the pending branch; write the Feature and this record | local Claude Code subagent (claude-opus-5-5) | 10 | 0 | |

## Findings

Every finding below was found by reading code against the intent the Feature states. None was executed: each repro is a scenario on the Feature's fixture, not a run test. None is fixed here.

| id | found by | REQ/AC | description | repro | severity | issue |
|---|---|---|---|---|---|---|
| F1 | spec-reading | REQ `authority-roles-need-a-grantor`, AC `owner-flag-needs-a-grantor` | `EnsureSpaceMember` with `owner: true` checks only that the actor is a membership manager (`ensure_space_member.go:92-97`), then adds `owner` and `contributor` (`121-129`). A contributor, who is not a grantor, can therefore make anyone an owner, including themself, which the shared rule in core-modules `grantable_member_role.go:171-181`, `200-202` forbids for every other path. Only internal callers reach it (sneat-go `sportius/core_port.go`, `sso/membership.go`). | By reading, not executed: E (contributor) calls `EnsureSpaceMember{contactID: cE, userID: E, owner: true, authorisation: manager}`; `cE` gains `owner`. | medium | |
| F2 | spec-reading | REQ `remove-member-authority`, AC `drifted-contact-is-not-self` | On `main`, a contact counts as the caller's own when only its document binds the caller (`update_contact_roles.go:73-74`). With a drifted contact whose brief binds another user, an ordinary member can `remove_space_member` it and evict that other user (`remove_member.go:69-74`). Fixed on the pending `cg-team-mvp` (`b545c5a`). | By reading, not executed: `cX` document binds C, brief binds B; C calls `remove_space_member(cX)`; B leaves `spaces/{S}.userIDs`. | medium (needs drifted data) | |
| F3 | spec-reading | REQ `authority-roles-need-a-grantor`, AC `restore-cannot-rebind-or-elevate` | `remove_space_member` leaves the contact document bound to the removed user, with every role except `member` (`remove_member.go:65-67`). `set_contacts_status` `active` then re-creates a missing brief from that document with no role or membership gate (`set_contact_status.go:169-182`; `ContactBrief` carries `userID` and `roles`). Any Space user can thereby restore an `owner` brief bound to a removed owner. Invitus reads the inviter's current brief when an authority-granting invite is claimed (`grantable_member_role.go:305-315`), and a self-join adds to the existing brief's roles, so the restored brief can confer authority again. | By reading, not executed: B removes `cA`; C calls `set_contacts_status([cA], active)`; brief `cA` = {user A, roles [creator, owner, contributor]}. | medium | |
| F4 | spec-reading | REQ `projections-consistent`, AC `delete-leaves-no-ghost` | `delete_contact` and `set_contacts_status` `archived`/`deleted` remove a member's brief (`delete_contact.go:53`, `set_contact_status.go:164-168`) but leave the user in `spaces/{S}.userIDs`, in the module's `userIDs` and in their own `spaceIDs`. The user keeps access with no brief: the "ghost" that `remove_member.go:124-132` calls pre-existing drift is created by these two routes. `cg-team-mvp` does not change it. | By reading, not executed: B calls `delete_contact(cC)`; `userIDs` still `[A, B, E, C]`, no brief binds C. | medium | |
| F5 | spec-reading | REQ `membership-ending-gate`, AC `membership-ending-delete-and-status-gated` | `delete_contact` and `set_contacts_status` have no membership gate (`delete_contact.go:32-102`, `set_contact_status.go:50-185`): any Space user can delete or archive the owner's contact, while `remove_space_member` and `archive_contact` require a manager or self. Fixed on the pending `cg-team-mvp` (`b102d3c`, `390a72f`, `b545c5a`). | By reading, not executed: C calls `delete_contact(cA)`; it succeeds. | high (pending fix) | |
| F6 | spec-reading | REQ `projections-consistent`, AC `delete-removes-descendant-briefs` | `delete_contact` marks every descendant `deleted` but removes only the top contact's brief (`delete_contact.go:53`, `70-79`), leaving briefs for deleted contacts. `set_contacts_status` removes the briefs of the whole cascade (`set_contact_status.go:166-167`). Fixed on the pending `cg-team-mvp` (`b545c5a`). | By reading, not executed: `cP` with child `cK`; B calls `delete_contact(cP)`; brief `cK` remains. | low | |
| F7 | spec-reading | REQ `remove-member-authority` | The comment at `remove_member.go:100-106` says no frontend caller reaches `remove_space_member` and that "Leave team" posts to an unregistered path. The frontend now posts to `contactus/remove_space_member` (`frontend/libs/extensions/contactus/runtime/src/lib/services/contact-service.ts:212-217`), from the members list and the member page. The stale comment misstates who can trigger the last-user guard. | Read the two files. | low | |

## Estimate

Placeholder for the harness author: the estimate of what the same model would cost in Go, as plan task 8 requires.
