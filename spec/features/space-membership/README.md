---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Space Membership

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/contactus/spec/features/space-membership?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/contactus/spec/features/space-membership?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/contactus/spec/features/space-membership?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/contactus/spec/features/space-membership?op=request-change) |

**Status:** Draft
**Source Ideas:** —

## Summary

Who may add, remove and change the roles of a Sneat Space's members, and how the Space's user list, its member briefs and each user's own Space list stay consistent.

## Problem

A Sneat Space's membership is held in four places that different code paths write separately: the Space's user list, the Contactus module record (one brief per contact, plus its own user list), each contact's document, and each user's own record. The rules for who may change it are spread over code comments in `sneat-co/contactus` and `sneat-co/sneat-core-modules`; no spec states them. Several writers grew their gates one bug at a time, and some still end a membership without one.

This Feature states the rules as intent, so that an executable model (SpecScore formal-specifications pilot, plan `formal-specifications-mvp` task 8) can be written from this text alone and the Go code tested against it. Each AC says whether `origin/main` implements it today.

## Behavior

Code citations are against `sneat-co/contactus` `origin/main` at `2e2c862` and `sneat-co/sneat-core-modules` `v0.142.2`, the version contactus pins. The cited core-modules files (`spaceus/dal4spaceus/`, `invitus/facade4invitus/grantable_member_role.go`, `server_assigned_space_role.go`, `claim_personal_invite.go`) are identical on core-modules `origin/main` (`8415392`). The statuses under each AC were judged by reading the code, not by running tests.

### Domain

**Space state.** One Space `S` holds:

- `spaceUsers`: the Space's user list (`spaces/{S}.userIDs`). Being in it is **access**: every write to the Space requires it (core-modules `spaceus/dal4spaceus/space_worker.go:126-137`).
- `moduleUsers`: the Contactus module record's own user list (`spaces/{S}/ext/contactus.userIDs`), a second read gate.
- `briefs`: contact ID → brief. A brief has an optional bound `user` and a set of `roles`. Every Contactus role gate reads the caller's roles from the caller's brief. Core-modules' owner and admin checks (Space delete, invite revoke) read the caller's user record (`spaces[S].roles`) instead (core-modules `spaceus/dal4spaceus/space_owner_authority.go:83-92`); see Open Question 8.
- `docs`: contact ID → contact document, with an optional bound `user`, a set of `roles` and a `status` (`active`, `archived` or `deleted`).
- `userRecords`: user → that user's own list of Spaces (`spaceIDs`), with one entry per Space (`spaces[S]`: the user's contact ID in `S` and roles), and an optional default Space. `spaces[S].roles` is written when a user joins (`ensureMember`, invite claim) and is not touched by `setRoles` or `archiveContact`.

**Vocabulary.**

- A **member contact** is a contact whose roles include `member`. It may have no bound user, for example a child added by a parent.
- A **Space user** is a user in `spaceUsers`. Only Space users may act on the Space.
- A contact or brief **binds** user `U` when its `user` is `U`.
- **Authority-conferring roles:** `owner`, `admin`, `creator`, `contributor`. A **membership manager** is a Space user whose brief holds at least one of them. There is one table for this: core-modules `invitus/facade4invitus/grantable_member_role.go:52-76`.
- **Grantor roles:** `owner`, `admin`, `creator`. Only a holder of one may write an authority-conferring role (`grantable_member_role.go:21-35`).
- **Ordinary roles:** every other role string, for example `member`, `customer`, `adult`, `child`, `group:<id>`.
- **Server-assigned roles:** product roles reserved in one Space by the host. No client role write may set or clear them; only the owning product's trusted operation does (`invitus/facade4invitus/server_assigned_space_role.go:24-48`).

**Operations.** Each operation has an authenticated caller. A refused operation changes nothing.

| Operation | Route or facade | Effect when allowed |
|---|---|---|
| `createMember(contact, roles)` | `POST /v0/contactus/create_member` | new contact, not bound to a user, with `member` added to `roles` |
| `ensureMember(contact, user?, owner?, by)` | `facade4contactus.EnsureSpaceMember` (internal; `by` is `manager` or `self_join`) | contact gets `member` (and `owner`, `contributor` when `owner?`); with `user`, binds it and grants access |
| `setRoles(contact, add, remove)` | `POST /v0/contactus/update_contact` with `roles` | edits the contact's roles on its document and brief |
| `removeMember(contact)` | `POST /v0/contactus/remove_space_member` | ends the membership and the access of the bound user |
| `archiveContact(contact)` | `POST /v0/contactus/archive_contact` | drops the `member` role; access unchanged |
| `setStatus(contacts, status)` | `POST /v0/contactus/set_contacts_status` | sets the status of each contact and its descendants; `archived` and `deleted` remove their briefs, `active` re-creates a missing top-level brief |
| `deleteContact(contact)` | `DELETE /v0/contactus/delete_contact` | marks the contact and its descendants `deleted` and removes the brief |
| `refuseToJoin(space, pin)` | `facade4contactus.RefuseToJoinSpace` (no route registered) | see REQ `refuse-to-join-changes-nothing` |

Joining through an invite (Invitus claim) also binds a user and grants access. Its rules belong to Invitus and are out of scope here, except that the role caps below apply to it too.

### Fixture

Every AC starts from this Space `S` (a group Space) unless it says otherwise.

| User | Contact | Brief and document roles | In `spaceUsers` |
|---|---|---|---|
| owner **A** | `cA` | `member`, `creator`, `owner`, `contributor` | yes |
| admin **B** | `cB` | `member`, `admin` | yes |
| contributor **E** | `cE` | `member`, `contributor` | yes |
| member **C** | `cC` | `member` | yes |
| outsider **D** | — | — | no (D's user record exists and does not list `S`) |
| — | `cK` (a child, bound to no user) | `member` | — |

So: `spaceUsers = moduleUsers = [A, B, E, C]`; briefs `cA`, `cB`, `cE`, `cC`, `cK`; every document is `active` and matches its brief; each of A, B, E and C lists `S` in `spaceIDs` with `spaces[S].contactID` = their own contact.

### Requirements

#### REQ: space-users-only

Every membership operation in `S` MUST be refused unless the caller is a Space user of `S`. The single exception is a self-join (REQ `access-grant-channels`), whose caller is by definition not yet a Space user.

#### REQ: one-manager-table

Whether a caller is a membership manager MUST be decided by the one shared table of authority-conferring roles, read from the caller's own brief in `S`. A caller with no brief in `S` MUST NOT be a manager.

#### REQ: unbound-member-by-any-user

Any Space user whose own brief has the `member` role MUST be able to create a member contact that is bound to no user, with ordinary roles. Doing so MUST NOT change `spaceUsers`, `moduleUsers` or any user record.

#### REQ: access-grant-channels

A user MUST be bound to a contact of `S` and added to `spaceUsers` only by:

1. a membership manager (`ensureMember` with `by = manager`);
2. the user themself, through `ensureMember` with `by = self_join`, after the calling extension has applied its own join policy. A self-join MUST bind only the authenticated caller and MUST NOT grant `owner`;
3. claiming an invite, under Invitus's rules, which include a Space's invite gate (core-modules `invite-product-gate` Feature).

#### REQ: one-binding-per-user

In `S`, a user MUST be bound by at most one contact, and a contact MUST be bound to at most one user. Binding a contact MUST be refused when the contact's document or brief is already bound to another user, when the user is already bound by another contact, or when the user's own record names another contact for `S`.

#### REQ: authority-roles-need-a-grantor

Adding an authority-conferring role to any contact, by any client path (role edit, contact creation, status restore, invite), MUST require a caller who holds a grantor role in `S`. No caller, not even an owner, may add an authority-conferring role to their own contact through these paths. `ensureMember`'s `owner?` is not covered: its rule is Open Question 2.

#### REQ: authority-roles-revoked-by-a-grantor

Removing an authority-conferring role from a contact MUST require a caller who holds a grantor role in `S`. A grantor MAY remove their own authority-conferring roles (step down).

#### REQ: member-role-not-removed-by-role-edit

A role edit MUST NOT remove the `member` role. Ending a membership MUST go through `removeMember`, `archiveContact`, `setStatus` or `deleteContact`, which carry the membership gates.

#### REQ: server-assigned-roles-trusted-only

No client operation in this Feature, by any caller, MUST be allowed to add or remove a server-assigned role, or to restore a contact that carries one.

#### REQ: remove-member-authority

`removeMember(contact)` MUST be allowed only when the caller is a membership manager, or the contact is the caller's own ("leave the Space"). A contact is the caller's own only when every user it binds, through its document and through its brief, is the caller (*pending `cg-team-mvp`*: on `main` a binding through either one is enough). Otherwise it MUST be refused as forbidden.

#### REQ: remove-member-effects

An allowed `removeMember(contact)` whose brief binds user `U` MUST, atomically:

- remove the contact's brief;
- remove `U` from `moduleUsers` and from `spaceUsers`;
- remove `S` from `U`'s own record (`spaceIDs` and `spaces[S]`), and clear `U`'s default Space when it was `S`;
- remove the `member` role from the contact's document.

For a contact that binds no user, it MUST remove the brief and the document's `member` role and change nothing else.

#### REQ: never-empty-space

An operation MUST NOT leave `spaceUsers` empty. Removing the last Space user MUST be refused; the way to end such a Space is deleting it (core-modules `space-delete-and-invite-revoke` Feature).

#### REQ: projections-consistent

After every allowed operation, for every user `U`:

1. `U` is in `spaceUsers` if and only if `U` is in `moduleUsers`;
2. `U` is in `spaceUsers` if and only if `U`'s own record lists `S` in `spaceIDs` and has `spaces[S]`;
3. if `U` is in `spaceUsers`, exactly one brief binds `U`, and `U`'s `spaces[S].contactID` is that brief's contact;
4. a contact's document and its brief, when both exist and both bind a user, bind the same user;
5. a brief exists only for a contact whose document is `active`;
6. `U`'s default Space, when set, is one of `U`'s `spaceIDs`.

A brief that binds a user who is not a Space user is allowed: an invite that grants only `customer` creates one by design.

#### REQ: archive-drops-member-label

`archiveContact(contact)` MUST pass the same gate as `removeMember` (REQ `remove-member-authority`). When allowed, it MUST remove the `member` role from the contact's document and brief, and MUST NOT change any binding, `spaceUsers`, `moduleUsers` or user record. It is not "leave the Space".

#### REQ: membership-ending-gate

*Pending `cg-team-mvp`.* `deleteContact` and `setStatus` to `archived` or `deleted` end a membership when they apply to a contact whose document is `active` and binds a user with the `member` role, or whose brief binds a user and has the `member` role. For each such contact, including descendants in the cascade, the operation MUST pass the gate of REQ `remove-member-authority`, checked before any brief is removed. Other contacts MUST NOT be affected by this gate.

#### REQ: refuse-to-join-changes-nothing

`refuseToJoin` MUST NOT change any part of the Space state or any user record.

#### REQ: departure-notified

*Pending `cg-team-mvp`.* Every committed write that ends a user's membership through a contact (`removeMember`, `archiveContact` dropping `member`, `setStatus` to `archived` or `deleted`, `deleteContact`) MUST notify every registered extension of the departure (Space, contact, user) at least once after commit, and MUST NOT notify for a write that did not commit. A user who is still bound as a member by another contact of `S` (their own record names that contact) has not departed.

### Effect of the pending `cg-team-mvp` change

Branch `cg-team-mvp` (head `b545c5a`, not merged) changes these REQs' implementation:

| Commit | Change | REQs |
|---|---|---|
| `3cee5da`, `390a72f`, `b545c5a` | member-removal hook for extensions | `departure-notified` |
| `b102d3c`, `390a72f` | gate on `deleteContact` and `setStatus` archived/deleted | `membership-ending-gate` |
| `b545c5a` | SELF branch: every user the contact binds (document and brief) must be the caller | `remove-member-authority`, `archive-drops-member-label` |
| `b545c5a` | `deleteContact` removes the brief of every deleted descendant | `projections-consistent` (item 5) |
| `2ebe1cb` | an invite claim is refused when the contact's document binds a user its brief does not | `one-binding-per-user` |

It does not change what `deleteContact` and `setStatus` do to `spaceUsers` (see Open Questions).

### Out of scope

- **System Spaces.** Any signed-in user may act on a system Space and per-record authorization belongs to its extension (`space_worker.go:126-131`).
- **Invite lifecycle:** creating, sending, revoking, claiming and declining invites (Invitus).
- **Space creation and deletion**, except that deletion is the way out of REQ `never-empty-space`.
- **Hook delivery mechanics:** Cloud Tasks, retries and the commit proof behind REQ `departure-notified`.
- **Transactions and concurrency:** each operation is one atomic step here.
- **Contact fields** other than binding, roles and status.

## Acceptance Criteria

### AC: outsider-refused

**Requirements:** space-membership#req:space-users-only

**Given** the fixture
**When** outsider D calls `createMember`, `setRoles(cC, add [adult])`, `removeMember(cC)`, `archiveContact(cC)`, `setStatus([cC], archived)` or `deleteContact(cC)`
**Then** each is refused as "not a member of the space", and the Space state and every user record are unchanged.

**Implemented on origin/main:** yes. Every route reaches `RunModuleSpaceWorkerWithUserCtx`: `RunContactWorker` and `RunContactusSpaceWorker` through `backend/dal4contactus/contact_worker.go:63` and `contactus_space_worker.go:39`; `createMember` through `CreateSpaceItem` (`create_contact.go:62`, core-modules `space_worker.go:400`). It refuses a caller not in `spaceUsers` before the transaction (core-modules `module_space_worker.go:308`, `space_worker.go:126-137`).

### AC: manager-table

**Requirements:** space-membership#req:one-manager-table

**Given** the fixture
**When** membership management is decided for each caller
**Then** A (owner), B (admin) and E (contributor) are managers; C (member only) is not; a caller with no brief in `S` is not.

**Implemented on origin/main:** yes. `backend/facade4contactus/ensure_space_member.go:200-202` delegates to core-modules `grantable_member_role.go:69-76`.

### AC: member-creates-unbound-member

**Requirements:** space-membership#req:unbound-member-by-any-user

**Given** the fixture
**When** C calls `createMember` for a new contact `cN` with roles `[child]`
**Then** `cN` exists with roles `child` and `member` on its document and brief, bound to no user; `spaceUsers` and `moduleUsers` stay `[A, B, E, C]`; no user record changes.

**Implemented on origin/main:** yes. `backend/facade4contactus/create_member.go:34-36`; caller's `member` role `create_contact.go:96-100`; role gate `create_contact.go:120-128`.

### AC: member-cannot-create-authority-contact

**Requirements:** space-membership#req:authority-roles-need-a-grantor

**Given** the fixture
**When** C calls `createMember` for a new contact with roles `[owner]`, or E calls it with roles `[contributor]`
**Then** both are refused as forbidden and nothing is created.

**Implemented on origin/main:** yes. `backend/facade4contactus/create_contact.go:127-128`, core-modules `grantable_member_role.go:190-209`.

### AC: manager-grants-access

**Requirements:** space-membership#req:access-grant-channels, space-membership#req:projections-consistent

**Given** the fixture
**When** B calls `ensureMember(cK, user D, by manager)`
**Then** `cK`'s document and brief bind D with roles `[member]`; `spaceUsers = moduleUsers = [A, B, E, C, D]`; D's record lists `S` with `spaces[S].contactID = cK` and roles `[member]`. Calling it again changes nothing.

**Implemented on origin/main:** yes. `backend/facade4contactus/ensure_space_member.go:92-97`, `148-183`.

### AC: non-manager-cannot-grant-access

**Requirements:** space-membership#req:access-grant-channels

**Given** the fixture
**When** C calls `ensureMember(cK, user D, by manager)`
**Then** it is refused as forbidden ("owner, admin, creator, or contributor role is required") and nothing changes.

**Implemented on origin/main:** yes. `backend/facade4contactus/ensure_space_member.go:92-97`.

### AC: self-join-binds-only-the-caller

**Requirements:** space-membership#req:access-grant-channels

**Given** the fixture, and an extension whose join policy admits D
**When** D calls `ensureMember(cK, user D, by self_join)`; then, separately, D calls `ensureMember(cK, user C, by self_join)`, and `ensureMember(cK, user D, owner, by self_join)`
**Then** the first succeeds with the same end state as AC `manager-grants-access`; the second is refused as forbidden; the third is refused as a bad request; the refused calls change nothing.

**Implemented on origin/main:** yes. `backend/facade4contactus/ensure_space_member.go:38-47`; `backend/dto4contactus/ensure_space_member.go:53-59`.

### AC: binding-is-unique

**Requirements:** space-membership#req:one-binding-per-user

**Given** the fixture
**When** B calls `ensureMember(cK, user C, by manager)` (C is already bound by `cC`), or `ensureMember(cC, user D, by manager)` (`cC` is already bound to C)
**Then** both are refused as bad requests and nothing changes.

**Implemented on origin/main:** yes. `backend/facade4contactus/ensure_space_member.go:137-146`, `164-166`.

### AC: grantor-grants-authority-roles

**Requirements:** space-membership#req:authority-roles-need-a-grantor

**Given** the fixture
**When** B calls `setRoles(cC, add [owner])`; separately, E calls `setRoles(cC, add [owner])`, and C calls `setRoles(cK, add [contributor])`
**Then** B's call succeeds: `cC`'s document and brief roles are `[member, owner]`. E's and C's calls are refused as forbidden and change nothing.

**Implemented on origin/main:** yes. `backend/facade4contactus/update_contact_roles.go:34-53`, core-modules `grantable_member_role.go:190-209`.

### AC: no-self-elevation

**Requirements:** space-membership#req:authority-roles-need-a-grantor

**Given** the fixture
**When** A calls `setRoles(cA, add [admin])`, or B calls `setRoles(cB, add [owner])`
**Then** both are refused as forbidden ("may not write an elevated space member role onto their own contact") and nothing changes.

**Implemented on origin/main:** yes. Core-modules `grantable_member_role.go:200-202`, via `backend/facade4contactus/update_contact_roles.go:44-52`.

### AC: grantor-revokes-authority-roles

**Requirements:** space-membership#req:authority-roles-revoked-by-a-grantor

**Given** the fixture
**When** B calls `setRoles(cA, remove [owner])`; separately, C calls `setRoles(cE, remove [contributor])`, and A calls `setRoles(cA, remove [owner])`
**Then** B's call succeeds: `cA`'s roles are `[member, creator, contributor]`. C's call is refused as forbidden and changes nothing. A's call succeeds (A steps down).

**Implemented on origin/main:** yes. Core-modules `grantable_member_role.go:190-209`. Whether the last owner may step down is Open Question 1.

### AC: role-edit-cannot-remove-member

**Requirements:** space-membership#req:member-role-not-removed-by-role-edit

**Given** the fixture
**When** B calls `setRoles(cC, remove [member])`
**Then** it is refused as a bad request ("use remove_member endpoint") and nothing changes.

**Implemented on origin/main:** yes. `backend/dto4contactus/set_contact_roles_request.go:28-32`.

### AC: server-assigned-roles-refused

**Requirements:** space-membership#req:server-assigned-roles-trusted-only

**Given** the fixture, with role `seat` registered as server-assigned in `S`, and a contact `cS` whose document carries `seat` and which has no brief
**When** A calls `setRoles(cC, add [seat])`, A calls `setRoles(cS, remove [seat])`, or A calls `setStatus([cS], active)`
**Then** each is refused as forbidden ("requires trusted assignment") and nothing changes.

**Implemented on origin/main:** yes. `backend/facade4contactus/update_contact_roles.go:38-43`, `set_contact_status.go:124-128`.

### AC: manager-removes-member

**Requirements:** space-membership#req:remove-member-authority, space-membership#req:remove-member-effects, space-membership#req:projections-consistent

**Given** the fixture, with C's default Space set to `S`
**When** B calls `removeMember(cC)`
**Then** the brief `cC` is gone; `spaceUsers = moduleUsers = [A, B, E]`; C's record no longer lists `S` in `spaceIDs` or `spaces`, and C's default Space is empty; `cC`'s document still exists with roles `[]`.

**Implemented on origin/main:** yes. `backend/facade4contactus/remove_member.go:56-86`, `181-256`. The document keeps its user binding; see Open Question 7 and finding F3.

### AC: ordinary-member-cannot-remove-others

**Requirements:** space-membership#req:remove-member-authority

**Given** the fixture
**When** C calls `removeMember(cB)`, or `removeMember(cK)`
**Then** both are refused as forbidden and nothing changes.

**Implemented on origin/main:** yes. `backend/facade4contactus/remove_member.go:56`, `ensure_space_member.go:235-241`.

### AC: member-leaves

**Requirements:** space-membership#req:remove-member-authority, space-membership#req:remove-member-effects

**Given** the fixture
**When** C calls `removeMember(cC)`
**Then** the end state is the same as in AC `manager-removes-member`.

**Implemented on origin/main:** yes. `backend/facade4contactus/remove_member.go:53-56`.

### AC: drifted-contact-is-not-self

**Requirements:** space-membership#req:remove-member-authority, space-membership#req:archive-drops-member-label

**Given** the fixture, plus contact `cX` whose document binds C while its brief binds B (drifted)
**When** C calls `removeMember(cX)` or `archiveContact(cX)`
**Then** both are refused as forbidden, because `cX` also binds B; nothing changes.

**Implemented on origin/main:** no. `callerAuthorityOverContact` treats `cX` as C's own because its document binds C (`backend/facade4contactus/update_contact_roles.go:73-74`), so `removeMember(cX)` removes B from the Space (`remove_member.go:69-74`). *Pending `cg-team-mvp`* (`b545c5a`). See finding F2.

### AC: last-user-cannot-leave

**Requirements:** space-membership#req:never-empty-space

**Given** a Space whose `spaceUsers` is `[A]`, with A bound by `cA`
**When** A calls `removeMember(cA)`
**Then** it is refused as a bad request ("the last member cannot leave the space; delete the space instead") and nothing changes.

**Implemented on origin/main:** yes. `backend/facade4contactus/remove_member.go:61`, `133-154`.

### AC: archive-keeps-access

**Requirements:** space-membership#req:archive-drops-member-label

**Given** the fixture
**When** C calls `archiveContact(cC)`; separately, B calls `archiveContact(cC)`, and C calls `archiveContact(cB)`
**Then** C's and B's calls each leave `cC`'s document and brief with roles `[]`, still bound to C, with `spaceUsers`, `moduleUsers` and C's record unchanged. C's call on `cB` is refused as forbidden and changes nothing.

**Implemented on origin/main:** yes. `backend/facade4contactus/archive_contact.go:31-43`, `update_contact_roles.go:154-177`.

### AC: membership-ending-delete-and-status-gated

**Requirements:** space-membership#req:membership-ending-gate

**Given** the fixture
**When** C calls `deleteContact(cB)`, or `setStatus([cB], archived)`
**Then** both are refused as forbidden and nothing changes. B calling `deleteContact(cC)`, C calling `deleteContact(cC)`, and C calling `deleteContact(cK)` (bound to no user) all pass this gate.

**Implemented on origin/main:** no. `deleteContact` and `setStatus` have no membership gate (`backend/facade4contactus/delete_contact.go:32-102`, `set_contact_status.go:50-185`): any Space user may delete or archive the owner's contact. *Pending `cg-team-mvp`* (`b102d3c`, `390a72f`, `b545c5a`). See finding F5.

### AC: delete-leaves-no-ghost

**Requirements:** space-membership#req:projections-consistent

**Given** the fixture
**When** B calls `deleteContact(cC)`, or `setStatus([cC], archived)`
**Then** after the call, items 1–6 of REQ `projections-consistent` hold: there is no Space user whom no brief binds. Whether the call achieves this by removing C as `removeMember` does, or by being refused, is Open Question 4.

**Implemented on origin/main:** no. Both remove the brief `cC` (`backend/facade4contactus/delete_contact.go:53`, `set_contact_status.go:164-168`) and leave C in `spaceUsers`, `moduleUsers` and C's own `spaceIDs`, so no brief binds C. `cg-team-mvp` does not change this. See finding F4.

### AC: delete-removes-descendant-briefs

**Requirements:** space-membership#req:projections-consistent

**Given** the fixture, plus contact `cP` whose child is `cK`
**When** B calls `deleteContact(cP)`
**Then** `cP` and `cK` are both `deleted` and neither has a brief.

**Implemented on origin/main:** no. Only `cP`'s brief is removed (`backend/facade4contactus/delete_contact.go:53`); `cK` keeps a brief while its document is `deleted`. *Pending `cg-team-mvp`* (`b545c5a`). See finding F6.

### AC: restore-cannot-rebind-or-elevate

**Requirements:** space-membership#req:authority-roles-need-a-grantor, space-membership#req:projections-consistent

**Given** the fixture, after B has called `removeMember(cA)`: `cA`'s document is `active`, still binds A, and has roles `[creator, owner, contributor]`; `cA` has no brief; A is not a Space user
**When** C calls `setStatus([cA], active)`
**Then** the call is refused as forbidden and nothing changes: restoring the brief would write `creator`, `owner` and `contributor` for a caller who holds no grantor role.

**Implemented on origin/main:** no. The restore branch re-creates the brief from the document, with A's binding and all three roles, with no role or membership gate (`backend/facade4contactus/set_contact_status.go:169-182`). See finding F3.

### AC: refuse-to-join-is-inert

**Requirements:** space-membership#req:refuse-to-join-changes-nothing

**Given** the fixture
**When** D calls `refuseToJoin(S, 1234)`
**Then** the Space state and every user record are unchanged.

**Implemented on origin/main:** yes, trivially. `RefuseToJoinSpace` returns "not implemented" (`backend/facade4contactus/join_refuse.go:28-33`), and no route serves it (`backend/api4contactus/routes.go:26` is commented out). What refusing should do is Open Question 6.

### AC: departure-notified-once-committed

**Requirements:** space-membership#req:departure-notified

**Given** the fixture, with one extension registered for departures
**When** B calls `removeMember(cC)` and it commits; separately, the same call is aborted before commit
**Then** the extension is notified at least once of (S, `cC`, C) after the commit, and is never notified for the aborted call.

**Implemented on origin/main:** no. *Pending `cg-team-mvp`* (`3cee5da`, `390a72f`, `b545c5a`).

## Open Questions

1. **May the last owner leave, or step down, while other users remain?** Today A may `removeMember(cA)` or `setRoles(cA, remove [owner])` when B, E and C remain (`backend/facade4contactus/remove_member.go:114-117` says this is deliberately left to the founder). The Space is then left with no owner. The same question applies to the last membership manager.
2. **Which tier is `contributor`, and who may use `ensureMember`'s `owner?`?** A contributor counts as a membership manager (`backend/facade4contactus/ensure_space_member.go:200-202`), so it may add and remove any member, owners included. `grantable_member_role.go:117-121` says the founder has not ratified its tier for invites, and a contributor may not write an authority-conferring role directly. `ensureMember` with `owner?` checks only that the actor is a manager (`ensure_space_member.go:92-97`, `121-129`), so today a contributor may make another user, or themself, an owner. Two stated intents conflict here: `ensure_space_member.go:187-189` and `grantable_member_role.go:41-48` say a manager may mint owners, while `grantable_member_role.go:171-181` says only a grantor may write an elevated role and nobody may elevate their own contact. A production flow relies on the self case (sneat-go `pkg/modules/sportius/core_port.go:91`: actor equals user with `owner?` goes down the manager path). See finding F1.
3. **May a manager evict, or strip the roles of, a higher-ranked member?** Today E (contributor) may `removeMember(cA)` and evict the owner, and B (admin) may remove `owner` from A, because `removeMember` checks only "is a manager" (`ensure_space_member.go:235-241`) and role removal only "holds a grantor role".
4. **Should `deleteContact` and `setStatus` archived/deleted of a user-bound member contact revoke that user's access, as `removeMember` does, or be refused in favour of `removeMember`?** Either satisfies AC `delete-leaves-no-ghost`; today they do neither.
5. **Should a brief that binds a user and carries `member` always imply that the user is a Space user?** Every binding path in scope grants access with `member`, and `customer` is the documented exception. No REQ states this yet.
6. **What should refusing to join do?** Invitus already records an invite's decline. Retire the `RefuseToJoinSpace` stub, or give it a defined effect?
7. **Should `removeMember` unbind the contact's document (clear its user and `joined`) and drop its other roles?** Today it drops only `member` (`remove_member.go:65-67`), which is what lets finding F3 re-create an owner's brief.
8. **Must a user's own `spaces[S].roles` mirror the roles of the brief that binds them, and which one is authoritative?** `setRoles` and `archiveContact` change only the document and the brief (`update_contact_roles.go:78-117`, `154-177`), while core-modules' owner and admin checks read `spaces[S].roles` (`space_owner_authority.go:83-92`). Today an owner demoted by `setRoles(cA, remove [owner])` can still delete the Space or revoke its invites, and a member promoted to owner by `setRoles` cannot. See finding F8.

---
*This document follows the https://specscore.md/feature-specification*
