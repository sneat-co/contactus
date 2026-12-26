---
format: https://specscore.org/feature-specification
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

This Feature states the rules as intent, so that an executable model (SpecScore formal-specifications pilot, plan `formal-specifications-mvp` task 8) can be written from this text alone and the Go code tested against it. Each AC says whether `origin/main` implements it today. Where the founder has not decided a rule, the Feature names a **policy parameter** with today's value instead of deciding it, so the model can run under every answer.

## Behavior

The statuses under each AC and the divergences below are judged against `sneat-co/contactus` `origin/main` at `8048b08`, which includes #204 (`4171d88`, the member-removal hook) and predates PR #213, and `sneat-co/sneat-core-modules` `v0.142.2`, the version contactus then pinned (it now pins `v0.142.3`; the cited files are unchanged). PR #213 fixes the divergences listed below. Line citations in the rows, REQs and ACs that #204 touched (the `ensureMember` and `setRoles` rows, the ending ACs, the divergences) are against `8048b08`; the others were read at `2e2c862`, before #204, and their line numbers in `update_contact.go`, `delete_contact.go`, `set_contact_status.go`, `remove_member.go`, `archive_contact.go` and `ensure_space_member.go` may have moved. The cited core-modules files (`spaceus/dal4spaceus/`, `invitus/facade4invitus/grantable_member_role.go`, `server_assigned_space_role.go`, `claim_personal_invite.go`) are identical on core-modules `origin/main` (`8415392`). The statuses under each AC were judged by reading the code, not by running tests.

### State

One Space `S` holds:

- `spaceUsers`: the Space's user list (`spaces/{S}.userIDs`). Being in it is **access**: every write to the Space requires it (core-modules `spaceus/dal4spaceus/space_worker.go:126-137`).
- `moduleUsers`: the Contactus module record's own user list (`spaces/{S}/ext/contactus.userIDs`), a second read gate.
- `briefs`: contact ID → brief: an optional bound `user` and a set of `roles`. Every Contactus role gate reads the caller's roles from the caller's brief.
- `docs`: contact ID → contact document: an optional bound `user`, a set of `roles`, a `status` (`active`, `archived` or `deleted`) and a set of `children` (contacts related to it as child). A contact's **descendants** are its children, transitively.
- `userRecords`: user → `spaceIDs`, one entry `spaces[S]` per Space (`contactID` and `roles`), and an optional `defaultSpace`. `spaces[S].roles` is written when a user joins (`ensureMember`, invite claim) and mirrors the roles of the brief of the named contact after that (REQ `user-record-mirrors-roles`). Core-modules' owner and admin checks (Space delete, root Space archive, invite revoke) read `spaces[S].roles`, not the brief (`space_owner_authority.go:83-92`).
- `serverAssigned`: the roles the host reserved for `S` (`server_assigned_space_role.go:24-37`).
- `extensions`: the extensions registered for departure notices, and `notices`: the list of departure notices emitted, each (extension, `S`, contact, user).

A missing contact document or brief is "absent". Users outside `S` exist in `userRecords`.

### Vocabulary

- A **member contact** is a contact whose roles include `member`. It may have no bound user, for example a child added by a parent.
- A **Space user** is a user in `spaceUsers`.
- A contact or brief **binds** user `U` when its `user` is `U`.
- **Grantor roles:** `owner`, `admin`, `creator`.
- **Authority-conferring roles:** the grantor roles plus `contributor` (`grantable_member_role.go:52-57`).
- A **membership manager** is a Space user whose brief holds a grantor role, or `contributor` when policy `contributorManages` is true (`grantable_member_role.go:69-76`).
- **Ordinary roles:** every other role string: `member`, `customer`, `adult`, `child`, `excluded`, `ex-member`, `group:<id>`, ….
- A **membership holder** is a contact whose document is `active` and binds a user and has `member`, or whose brief binds a user and has `member`.
- An ending (`setStatus` archived/deleted, `deleteContact`, or `archiveContact`, whose `K` is the one contact) of a cascade `K` **ends access** through contact `c` for a Space user `U` that `c` binds (by document or brief) as follows. If `U`'s `spaces[S].contactID` names a contact that binds `U` (by its brief; by its document when it is in `K`; outside `K`, by its `active` document), the ending ends `U`'s access exactly when that named contact is `c`. Otherwise it does when `c`'s brief binds `U` and no brief of a contact outside `K` binds `U`. So the canonical contact of a user ends their access even when it lacks `member` (finding M3); a stale duplicate ends nobody's access while the contact the user's record names survives (finding M5); the named contact ends access even while a duplicate's brief survives, and even when its own brief is already missing (legacy drift; review r1 of PR #213).

### Policy parameters

Each **policy parameter** is a founder decision. Today's value is what `origin/main` does; where the founder has decided it, the row says so with the date. The model takes them as inputs; the REQs and the operations below say what each value means.

| Parameter | Question | Values | Today |
|---|---|---|---|
| `lastOwnerMayStepDown` | May the last owner leave or lose `owner`, leaving `S` with Space users but no owner? (Open Question 1) | `true`, `false` | `false` (founder ruling 2026-12-26) |
| `contributorManages` | Does `contributor` make its holder a membership manager? (Open Question 2) | `true`, `false` | `true` |
| `contributorEndsGrantors` | May a manager whose only manager role is `contributor` end the membership of, archive or delete a contact that holds a grantor role? (Open Question 3) | `true`, `false` | `false` (founder ruling 2026-12-26) |
| `ownerFlagBy` | Who may use `ensureMember`'s `owner`? (Open Question 2) | `manager`, `grantorNotSelf` | `manager` |
| `actOnHigherRank` | May a manager remove, demote or out-grant a member of higher rank? (Open Question 3) | `true`, `false` | `true` |
| `endingByStatusOrDelete` | What do `deleteContact`, `setStatus` archived/deleted and `archiveContact` do to the user whose access they end? (Open Question 4) | `refuse`, `revokeAccess` | `revokeAccess` (founder ruling 2026-12-12; `membership_ending.go` in PR #213, finding F4; before it, access was kept); for `archiveContact`, founder ruling 2026-12-26 |
| `memberLabelBy` | Who may add `member` to an existing contact by a role edit? (Open Question 8) | `anySpaceUser`, `managerOrSelf` | `anySpaceUser` |
| `removeUnbindsDocument` | Does `removeMember` clear the document's user and other roles? (Open Question 6) | `true`, `false` | `false` |

What the values mean, where the question does not say:

- `lastOwnerMayStepDown = false`: REQ `last-owner-stays`. An **owner of `S`** is a Space user whom a brief with `owner` binds.
- `contributorEndsGrantors = false`: REQ `grantors-ended-by-grantors`. It is narrower than `actOnHigherRank = false`: it orders only `contributor` below the grantor roles, and says nothing about owners, admins and creators among themselves.
- `ownerFlagBy = grantorNotSelf`: `ensureMember` with `owner` needs a caller with a grantor role, a `user` other than the caller, and a contact that is not bound to the caller; otherwise Forbidden.
- `actOnHigherRank = false`: **rank order** `owner` > `admin` > `creator` > `contributor` > every other role. A contact's rank is the highest of its roles before the operation; a caller's is the highest of their brief's. One **rank rule**, otherwise Forbidden: a write that adds or removes an authority-conferring role needs the caller's rank to be at least every such role's rank and at least the target contact's rank; `removeMember` (and the membership-ending gate) needs it to be at least the contact's rank. `ensureMember`'s `owner` is the exception: it follows `ownerFlagBy`, not the rank rule. No code or spec states an order. This one is the coordinator's proposed default (2026-12-11), in the order the shared role table lists the grantor roles (`grantable_member_role.go:21-25`), and stays to be confirmed with Open Question 3.
- `memberLabelBy = managerOrSelf`: a role edit that adds `member` needs a membership manager, or a contact bound to the caller only (the own-contact rule of REQ `remove-member-authority`); otherwise Forbidden. Contact creation is not affected.

### Operations

These state the **intended** semantics, under the policy parameters. Where today's code differs, the difference is listed once under "Known divergences on origin/main" below, not here.

Every operation has an authenticated caller. Checks run in the order listed; the first that fails decides the error, and a refused operation changes nothing (each is one transaction). Error classes: **Unauthorized** (not a Space user: `ErrNotSpaceMember`), **Forbidden**, **BadRequest**, **Other** (an unclassified error). The operations are the HTTP routes: checks labelled *request* run when the route decodes the body (sneat-go-core `apicore/request_validation.go:172`), before check 0. Check 0, for every operation except a self-join, is: caller in `spaceUsers`, else Unauthorized (core-modules `module_space_worker.go:308`). (A test that calls `facade4contactus.UpdateContact` directly sees `setRoles`'s *request* check after check 0, `update_contact.go:32`, `61-63`.)

A contact is **bound only to the caller** when at least one of its document and brief binds a user and every user they bind is the caller. A contact is **bound to the caller** when its document or its brief binds the caller.

| Operation (route) | Checks after check 0, in order → error | Post-state |
|---|---|---|
| `createMember(roles, user?)` (`POST create_member`); `createContact(roles, user?)` (`POST create_contact`) | 0a. *request*: `user?` is absent → BadRequest. 1. caller's brief exists and has `member` → Other (`create_contact.go:96-100`). 2. no role in `serverAssigned` → Forbidden (`124`). 3. an authority-conferring role needs a caller with a grantor role (and, when `actOnHigherRank` is false, the rank rule) → Forbidden (`127-128`) | a new contact (ID chosen by the server): document `active` and brief, bound to no user, with roles `roles ∪ {member}` (`createMember`) or `roles` (`createContact`) |
| `ensureMember(contact, user?, owner, by)` (internal facade) | 1. *request*: `by` is `manager` or `self_join`; `self_join` needs `user` and not `owner`; `owner` needs `user` → BadRequest (`dto4contactus/ensure_space_member.go:50-65`). 2. `self_join`: `user` = caller → Forbidden (`facade4contactus/ensure_space_member.go:38-41`); check 0 is skipped. 3. document exists → BadRequest; brief exists → BadRequest (`85-91`). 4. `manager`: caller is a membership manager → Forbidden (`92-97`). 5. `owner`: `ownerFlagBy` → Forbidden. 5a. `self_join`, unless the caller is already a Space user and both the document and the brief bind the caller (a re-join of their own contact, which confers nothing new): no authority-conferring role on the document, the brief or `user`'s `spaces[S].roles` → Forbidden (REQ `access-grant-channels`). 6. if the document, the brief or `user`'s `spaces[S].roles` holds a `serverAssigned` role: `user` is set and both document and brief bind it → Forbidden (`107-119`; the product's own currency check is out of scope). 7. with `user`: `user`'s record exists → BadRequest; document and brief bind nobody or `user` → BadRequest; unless `user` is already a Space user and the document and the brief both already bind them (a re-join, which establishes no binding and stays idempotent), no other contact's brief and no other contact's `active` document binds `user` (every one is checked; an archived or deleted document binds nobody) → BadRequest; `user`'s `spaces[S].contactID` is absent or this contact → BadRequest (`134-146`, `164-166`). This contact's document status is not checked | `R = {member}`, plus `owner`, `contributor` when `owner`. Document and brief roles `∪= R`. With `user`: document and brief bind `user`; `user` added to `moduleUsers` and `spaceUsers`; `user`'s `spaceIDs ∪= {S}`, `spaces[S] = {contactID: contact, roles: the brief's}`. Without `user`: REQ `user-record-mirrors-roles` for the user the brief binds |
| `setRoles(contact, add, remove)` (`POST update_contact` with `roles`) | 1. *request*: `add` or `remove` non-empty; disjoint; `member ∉ remove` → BadRequest (`set_contact_roles_request.go:15-32`). 2. document exists → Other (`update_contact.go:89-93`). 3. no role of `add ∪ remove` in `serverAssigned` → Forbidden (`update_contact_roles.go:38-43`). 4. if `add ∪ remove` holds an authority-conferring role: not (`add` holds one and the contact is bound to the caller) → Forbidden; caller holds a grantor role (and, when `actOnHigherRank` is false, passes the rank rule: at least each such role's rank and the contact's rank) → Forbidden (`44-52`, `grantable_member_role.go:190-209`). Checked on the request, not on what changes. 5. `member ∈ add`: `memberLabelBy` → Forbidden. 6a. if the edit changes the document's roles, and the brief binds a user and has `member` while the resulting document roles lack it (the brief would lose `member`, a membership-ending change, REQ `membership-ending-gate`): as `removeMember` check 1 → Forbidden (`update_contact.go:171-195`). 7. if the edit changes the document's roles and the brief exists: the change keeps the brief's `serverAssigned` roles exactly → Forbidden (`update_contact.go:202-204`, `server_assigned_space_role.go:52-66`). 7b. if the edit changes the document's roles and the brief exists: the brief's effective change (the roles it gains and loses when set to the resulting document roles, which on a drifted contact can differ from the request) takes check 4's rules → Forbidden. 7c. when `lastOwnerMayStepDown` is false: the change to the brief does not take `S` from having an owner to having none, whether the request or the copy removes `owner` → BadRequest. 8. if the edit changes the document's roles, the brief is absent and the document is `active`: the resulting document roles hold no `serverAssigned` role → Forbidden (`212-216`); every authority-conferring role in the resulting document roles needs a caller with a grantor role, as in check 4 → Forbidden; 8b. the brief to be re-created binds no user another contact's brief or `active` document binds → BadRequest | document roles `= (roles \ remove) ∪ add`. If that changes them: an existing brief's roles are set to the document's. When that drops `member` from a brief that binds a user (check 6a), access and bindings are unchanged, and notices follow REQ `departure-notified`. An absent brief is created from an `active` document, with its user and roles; a non-`active` document gets no brief. An edit that changes nothing writes nothing and creates no brief (`update_contact_roles.go:93-95`, `update_contact.go:178`, `211`). A changed or created brief's roles go to the user record per REQ `user-record-mirrors-roles`. Any other contact edit (names, gender, …) that changes the document applies checks 2, 8 and the brief re-creation the same way |
| `removeMember(contact)` (`POST remove_space_member`) | 1. contact is bound only to the caller, or caller is a membership manager who, when `contributorEndsGrantors` is false, holds a grantor role if the contact's document or brief does (and, when `actOnHigherRank` is false, passes the rank rule) → Forbidden (`remove_member.go:56`). 2. if the brief binds `U` and `spaceUsers = [U]` → BadRequest (`61`, `133-154`). 3. when `lastOwnerMayStepDown` is false: `S` does not go from having an owner to having none → BadRequest | as REQ `remove-member-effects`: document (if present) loses `member`; brief (if present) removed; if it bound `U`: `U` leaves `moduleUsers` and `spaceUsers`, and `U`'s record loses `S` from `spaceIDs` and `spaces`, and `defaultSpace` if it was `S`. With `removeUnbindsDocument`, the document also loses its user and other roles. Notices per REQ `departure-notified` |
| `archiveContact(contact)` (`POST archive_contact`) | 1. as `removeMember` check 1. 2. the contact is a membership holder or its ending ends access: as `setStatus` check 5 | document (if present) loses `member` and keeps its status and binding. For a membership holder, or a contact whose ending ends access: the brief (if present) is removed, and with `revokeAccess` each user whose access ends loses it as in `removeMember`. Otherwise the brief (if present) stays and loses `member`, and `spaceUsers`, `moduleUsers` and user records are unchanged. Descendants are not affected. Notices per REQ `departure-notified` |
| `setStatus(contacts, status)` (`POST set_contacts_status`) | 1. *request*: `contacts` non-empty, no blank ID; `status` is one of `active`, `archived`, `deleted` → BadRequest (`dto4contactus/contact_request.go:39-46`, `set_contact_status_request.go:14-21`). Like any other malformed input, an unknown or blank `status` is refused here, before check 0 and every membership check, so an outsider and a member both get BadRequest. 2. every listed document exists → Other (`set_contact_status.go:82-84`). The cascade is the listed contacts and their descendants. 3. `status = active`: for each cascade contact whose document is not `active` or has no brief, no `serverAssigned` role on the document → Forbidden (`121-128`); for each brief to be re-created, every authority-conferring role on the document needs a caller with a grantor role, as in `setRoles` check 4 → Forbidden; 3b. every binding the restore activates (each cascade document that becomes `active` and binds a user, and each re-created brief) leaves its user bound by one contact only: no other contact's brief or `active` document binds the user, and no two activated contacts bind the same user (REQ `one-binding-per-user`: the user may have been bound to another contact since the ending) → BadRequest. 4. `status ≠ active`: for each cascade contact that is a membership holder, whose ending ends access or (when `contributorEndsGrantors` is false) whose document or brief holds a grantor role, `removeMember` check 1 → Forbidden. 5. `status ≠ active`: with a membership holder or an ending of access in the cascade, `endingByStatusOrDelete = refuse` → BadRequest; `removeMember` checks 2-3 for the whole cascade together → BadRequest | each cascade document gets `status`. `archived`/`deleted`: every cascade brief is removed, and with `revokeAccess` each user `U` whose access a removed brief ends loses access as in `removeMember`. `active`: each listed (not descendant) contact with no brief gets one created from its document, with its user and roles, which also go to the user record per REQ `user-record-mirrors-roles`. Notices per REQ `departure-notified` |
| `deleteContact(contact)` (`DELETE delete_contact`) | 1. contact ID ≠ the Space's ID → BadRequest (`delete_contact.go:36-38`). 2. every cascade document exists → Other (`delete_contact.go:43-58`). 3. as `setStatus` checks 4-5 | every cascade brief is removed; every cascade document not already `deleted` becomes `deleted`; with `revokeAccess` each user whose access a removed brief ends loses access as in `removeMember`. Notices per REQ `departure-notified` |

Joining through an invite (Invitus claim) also binds a user and grants access; its rules are Invitus's (Out of scope). `EnsureNonMemberUserContact` creates a brief that binds a user with no roles and no access (`ensure_nonmember_user_contact.go:62`); it is not modelled. `RefuseToJoinSpace` is an unrouted stub that returns "not implemented" (`join_refuse.go:28-33`, `api4contactus/routes.go:26`) and is not modelled.

### Known divergences on origin/main

Where `origin/main` before PR #213 differed from the operations above, by finding id (`formal/PILOT.md`). The differential test now fails on any mismatch.

Every row below is fixed in PR #213 (first round `d6faaaa`, second round after review r1); with it, none is open:

| Former divergence | REQ / AC | Finding | Fix |
|---|---|---|---|
| A self-join by a user who is not yet a Space user acquired the contact's authority-conferring roles | `access-grant-channels`, `authority-roles-need-a-grantor` / `self-join-acquires-no-authority` | F13, F13-order | `ensure_space_member.go` check 5a, before the binding checks; a Space user's re-join of their own contact is exempt |
| `deleteContact` and `setStatus` archived/deleted removed a holder's brief but kept the user's access | `membership-ending-effects`, `projections-consistent` / `membership-ending-keeps-projections` | F4 | `membership_ending.go` (`revokeAccess`) |
| The same writers did not gate or revoke a contact whose brief binds a Space user without `member` | `membership-ending-gate`, `membership-ending-effects`, `projections-consistent` item 3 | M3 (a Feature fix) | `membership_ending.go` |
| `setStatus` `active` re-created a brief with its authority roles for any caller | `authority-roles-need-a-grantor` / `contact-edit-cannot-restore-briefs` | F3 | `set_contact_status.go`, `authorizeBriefRecreation` |
| `update_contact` re-created a missing brief without the grantor check, whatever the document's status | `authority-roles-need-a-grantor`, `projections-consistent` item 5 / `contact-edit-cannot-restore-briefs` | F11 | `update_contact.go` |
| `createMember` and `createContact` bound the user named in the request | `unbound-member-by-any-user`, `one-binding-per-user` / `created-contact-binds-no-user` | F9 | request validation of both routes (`dto4contactus.ClientCreateContactRequest`, `CreateMemberRequest`) |
| `ensureMember` looked only at briefs for another binding | `one-binding-per-user` / `binding-is-unique` (c) | F10 | `ensure_space_member.go`, the existing `userID` query |
| `deleteContact` failed a missing cascade document at the write | — (same error class, Other) | — | `delete_contact.go`, up front |
| `setStatus` request validation rejected only a blank `status` | `setStatus` check 1 | F14 | `set_contact_status_request.go` |
| A role edit copied the document's whole role set onto an existing brief without gating the brief's effective change, so a drifted contact's brief could gain or lose an authority-conferring role the request never named (predates #213) | `authority-roles-need-a-grantor` / `setRoles` check 7b | R1-blocker | `update_contact.go`, `authorizeBriefRoleChange` |
| An ending revoked any Space user a removed brief bound, including the user of a stale duplicate whose canonical brief survives; and missed the contact a user's record names when its brief is gone | Vocabulary "ends access", `membership-ending-effects` | R1-major-1 | `membership_ending.go` (`revokedBy`, `namedContact`, `boundOutsideCascade`) |
| `ensureMember` refused an idempotent re-join (the SSO re-sign-in) over a stale duplicate document, counted archived and deleted documents as bindings, and saw only the first brief that binds the user | `one-binding-per-user` / `ensureMember` check 7 | R1-major-2 | `ensure_space_member.go`, `activeContactIDsByUserID` |
| Restoring an ended contact (status restore or contact edit) re-created its brief even when its user had been bound to another contact since, so two briefs bound one user | `one-binding-per-user` / `setStatus` check 3b, `setRoles` check 8b | R1-major-2, R2 | `update_contact.go` and `set_contact_status.go` (`userBoundElsewhere`) |
| A restore reactivated descendant documents, and restored documents, without checking their bindings, so a user could be bound by two active contacts | `one-binding-per-user` / `setStatus` check 3b | R2-major-1 | `refuseRestoredDuplicateBindings` (the existing `userID` query) |
| An internal caller's pre-bound contact was checked against briefs only, and the following `ensureMember` skipped the competition check because the new contact already bound the user | `one-binding-per-user` / `ensureMember` check 7 | R2-major-2 | `create_contact.go` (`userBoundElsewhere`), `ensure_space_member.go` (the skip needs a Space user) |
| A retried transaction attempt could keep a brief an aborted attempt merged into the reused module object, and commit an active document without its re-created brief | `projections-consistent` item 5 | R1-major-3 | `dal4contactus.FreshModulePerAttempt` (the reuse itself is in core-modules) |

Internal Go callers (sneat-go's SSO and sportius flows) may still create a contact pre-bound to a user, as long as no other contact's brief or `active` document binds that user: F9 is closed for clients, at the routes.

Fixed by #204 (`4171d88`, merged to `origin/main`), and no longer divergences: F2 (the own-contact rule, now `ensure_space_member.go:269-290`), F5 (the `deleteContact` and `setStatus` membership gate, now `membership_ending.go`), F6 (descendant briefs, `delete_contact.go:92-96`) and departure notices (`dal4contactus/member_departure.go`, `memberremoval4contactus/`), including the role edit of `setRoles` check 6a (`update_contact.go:171-198`).

### Fixture

Every AC starts from this Space `S` (a group Space) unless it says otherwise.

| User | Contact | Brief, document and `spaces[S].roles` | In `spaceUsers` |
|---|---|---|---|
| owner **A** | `cA` | `member`, `creator`, `owner`, `contributor` | yes |
| owner **A2** | `cA2` | `member`, `owner` | yes |
| admin **B** | `cB` | `member`, `admin` | yes |
| contributor **E** | `cE` | `member`, `contributor` | yes |
| member **C** | `cC` | `member` | yes |
| outsider **D** | — | — (D's record does not list `S`) | no |
| — | `cK`, bound to no user | `member` | — |

So: `spaceUsers = moduleUsers = [A, A2, B, E, C]`; briefs `cA`, `cA2`, `cB`, `cE`, `cC`, `cK`; every document is `active`, matches its brief and has no children; each of A, A2, B, E and C lists `S` in `spaceIDs` with `spaces[S].contactID` = their own contact; nobody has a `defaultSpace`; `serverAssigned` and `extensions` are empty; policy parameters have today's values.

### Requirements

#### REQ: space-users-only

Every operation MUST be refused as Unauthorized unless the caller is a Space user of `S`. The one exception is a self-join (REQ `access-grant-channels`), which is admitted whether or not the caller is already a Space user.

#### REQ: one-manager-table

Whether a caller is a membership manager MUST be decided by one shared table, read from the caller's own brief in `S`: the grantor roles, plus `contributor` when `contributorManages`. A caller with no brief in `S` MUST NOT be a manager.

#### REQ: unbound-member-by-any-user

A Space user whose own brief has `member` MUST be able to create a member contact with ordinary roles; any other caller MUST be refused. The new contact MUST bind no user, and creating it MUST NOT change `spaceUsers`, `moduleUsers` or any user record.

#### REQ: access-grant-channels

A user MUST be bound to a contact of `S` and added to `spaceUsers` only by:

1. a membership manager (`ensureMember` with `by = manager`);
2. the user themself, through `ensureMember` with `by = self_join`, after the calling extension has applied its own join policy. A self-join MUST bind only the authenticated caller and MUST NOT give the caller an authority-conferring role they do not already hold, whether asked for (`owner`, BadRequest) or already on the contact: a self-join onto a contact whose document or brief carries an authority-conferring role, or by a user whose own `spaces[S].roles` carries one, MUST be refused as Forbidden. The exception is a caller who is already a Space user re-joining the contact whose document and brief already bind them; it confers nothing new, and the SSO sign-in flow repeats it on every sign-in (sneat-go `pkg/modules/sso/membership.go:63-72`). An extension's join policy decides who may become a member; it does not decide who may manage. Only the manager channel or an invite may bind a user to a contact that confers authority;
3. claiming an invite, under Invitus's rules, which include a Space's invite gate (core-modules `invite-product-gate` Feature).

#### REQ: one-binding-per-user

In `S`, a user MUST be bound by at most one contact (document or brief), and a contact MUST be bound to at most one user. Binding a contact to a user MUST be refused when the contact's document or brief binds another user, when any other contact's brief or `active` document binds the user, or when the user's own record names another contact for `S`. An archived or deleted document binds nobody for this rule. A Space user's call that establishes no binding (the contact's document and brief already bind them) is not refused by it. Every write that establishes a binding is checked, including an internal caller's contact created pre-bound to a user.

#### REQ: authority-roles-need-a-grantor

Adding or removing an authority-conferring role on a contact's brief by any client path (role edit, including the effective change when a role edit copies the document's roles onto the brief; contact creation; a brief re-created from a document by a status restore or a contact edit; invite) MUST require a caller with a grantor role in `S` who, when `actOnHigherRank` is false, also passes the rank rule (Policy parameters). No caller, not even an owner, may add an authority-conferring role to a contact bound to them (through its document or its brief) through these paths. `ensureMember`'s `owner` is governed by `ownerFlagBy` instead, and a self-join never confers one (REQ `access-grant-channels`).

#### REQ: authority-roles-revoked-by-a-grantor

Removing an authority-conferring role from a contact MUST require a caller with a grantor role in `S` who, when `actOnHigherRank` is false, also passes the rank rule (Policy parameters). A grantor MAY remove their own authority-conferring roles (step down), subject to REQ `last-owner-stays`.

#### REQ: member-role-not-removed-by-role-edit

A role edit MUST NOT remove the `member` role from a document. Ending a membership MUST go through `removeMember`, `archiveContact`, `setStatus` or `deleteContact`, which carry the membership gates. One role edit also ends one: when a brief that binds a user has `member` and its document does not (drift), a role edit that changes the document's roles copies them onto the brief and so drops `member` from it. That edit MUST pass the gate of REQ `membership-ending-gate` and notify per REQ `departure-notified`; it MUST NOT change access or bindings, nor any user record beyond REQ `user-record-mirrors-roles`. Adding `member` by a role edit MUST follow `memberLabelBy`.

#### REQ: user-record-mirrors-roles

An operation that changes the roles of a brief, or re-creates one, MUST in the same transaction set `spaces[S].roles` of the user the brief binds to the brief's roles, when the user is in `spaceUsers` and their record's `spaces[S].contactID` names that contact. The role strings are copied as they are, product strings included. A brief left with no roles gives `[member]`, because a user record may not hold an empty list: the user has access and no authority. It MUST NOT write a record whose roles already match, one that names another contact, or one without `spaces[S]`, and MUST NOT create an entry there.

The brief stays what Contactus reads as authority. The mirror is what core-modules reads, so an owner made by a role edit can archive or delete the Space, and one who stepped down cannot.

#### REQ: server-assigned-roles-trusted-only

No client operation in this Feature, by any caller, MUST be allowed to add or remove a role in `serverAssigned`, or to re-create a brief for a contact that carries one.

#### REQ: remove-member-authority

`removeMember(contact)` MUST be allowed only when the contact is the caller's own ("leave the Space"), or the caller is a membership manager who, when `actOnHigherRank` is false, also passes the rank rule (Policy parameters). A contact is the caller's own only when it is bound only to the caller: every user it binds, through its document and through its brief, is the caller. Otherwise it MUST be refused as Forbidden. REQ `grantors-ended-by-grantors` narrows what a manager may do, and REQ `last-owner-stays` applies to every caller.

#### REQ: grantors-ended-by-grantors

A caller who holds no grantor role MUST NOT remove, archive or delete a contact whose document or brief holds one (`owner`, `admin` or `creator`), by any of `removeMember`, `archiveContact`, `setStatus` and `deleteContact`, alone or in a cascade, nor drop `member` from its brief by a role edit. It MUST be refused as Forbidden, unless the contact is the caller's own (REQ `remove-member-authority`): leaving stays allowed. The rule holds whether or not the contact binds a user, and so also for an ordinary member, who could otherwise archive a contact that a contributor may not. Owners, admins and creators keep their authority over each other.

Founder, 2026-12-26: contributors are blocked from archiving or removing owners and admins. `creator` is included as this Feature's reading of that ruling: it is a grantor role, held by the founder of the Space.

#### REQ: last-owner-stays

No operation, by any caller, MUST take `S` from having an owner to having Space users but no owner. It MUST be refused as BadRequest, with a message that says to make someone else an owner first or to archive the Space. It covers `removeMember`, `archiveContact`, `setStatus` and `deleteContact`, judged for the whole call and its cascade together (two owners ended at once count), an ending that removes the brief that makes a user an owner without ending their access, and a role edit, whether it asks to remove `owner` or strips it from the brief by copying the document's roles. A Space that already has no owner MUST NOT be blocked by this rule.

Founder, 2026-12-26: a Space's last owner cannot leave or be removed until someone else is made an owner; the last owner can archive the Space instead (core-modules, out of scope here).

#### REQ: remove-member-effects

An allowed `removeMember(contact)` whose brief binds user `U` MUST, atomically: remove the brief; remove `U` from `moduleUsers` and `spaceUsers`; remove `S` from `U`'s `spaceIDs` and `spaces`, and clear `U`'s `defaultSpace` when it was `S`; remove `member` from the document. When `removeUnbindsDocument`, it MUST also clear the document's user and its other roles. For a contact whose brief binds no user or is absent, it MUST only remove the brief (if any) and the document's `member` role.

#### REQ: never-empty-space

An operation MUST NOT leave `spaceUsers` empty. Removing the last Space user MUST be refused as BadRequest; the way to end such a Space is deleting it (core-modules `space-delete-and-invite-revoke` Feature).

#### REQ: projections-consistent

After every allowed operation, for every user `U`:

1. `U` is in `spaceUsers` if and only if `U` is in `moduleUsers`;
2. `U` is in `spaceUsers` if and only if `U`'s record lists `S` in `spaceIDs` and has `spaces[S]`;
3. if `U` is in `spaceUsers`, exactly one brief binds `U`, and `U`'s `spaces[S].contactID` is its contact;
4. a contact's document and brief, when both exist, bind the same user or both bind nobody;
5. a brief exists only for a contact whose document is `active`;
6. `U`'s `defaultSpace`, when set, is one of `U`'s `spaceIDs`.

A brief that binds a user who is not a Space user is allowed: an invite that grants only `customer` creates one by design.

#### REQ: archive-ends-membership

`archiveContact(contact)` MUST pass the gate of REQ `remove-member-authority`, whatever the contact. When the contact is a membership holder, or its ending ends access (Vocabulary), it MUST remove the contact's brief and end the access as REQ `membership-ending-effects` says, and MUST remove `member` from the document. Any other contact MUST only lose `member` from its document and brief, with `spaceUsers`, `moduleUsers` and every user record unchanged. It MUST NOT change the document's status or binding, or any other contact.

Restoring an archived contact (`setStatus` active, or an edit that re-creates its brief) MUST NOT add anyone to `spaceUsers`. The person gets access back only through REQ `access-grant-channels`.

Until 2026-12-26 this requirement was `archive-drops-member-label`: archiving removed the `member` role and kept access. **Reason for the change** (founder, 2026-12-26): asked "Should archiving a contact always remove their access to the Space, whichever way it's done?", with restoring not giving access back by itself, the founder said "ok". `setStatus` archived already ended access (founder, 2026-12-12); now both do the same.

#### REQ: membership-ending-gate

`deleteContact` and `setStatus` to `archived` or `deleted` MUST pass the gate of REQ `remove-member-authority` for every cascade contact that is a membership holder or whose ending ends access (Vocabulary), checked before any brief is removed. So MUST a role edit that would drop `member` from a brief that binds a user (REQ `member-role-not-removed-by-role-edit`), checked before anything is written. A contact that holds a grantor role takes the gate too (REQ `grantors-ended-by-grantors`). Other contacts MUST NOT be affected by this gate.

#### REQ: membership-ending-effects

When `deleteContact`, `archiveContact` or `setStatus` to `archived` or `deleted` passes its gate and its cascade holds a contact whose ending ends access for user `U`, it MUST, by `endingByStatusOrDelete`: be refused as BadRequest (`refuse`), or end `U`'s access exactly as REQ `remove-member-effects` does (`revokeAccess`), refused as a whole if that would empty `spaceUsers` or break REQ `last-owner-stays`. Either way REQ `projections-consistent` MUST hold afterwards.

#### REQ: departure-notified

Every committed write that ends a user's membership through a contact (`removeMember`, `archiveContact`, a role edit dropping `member` from a brief, `setStatus` to `archived` or `deleted`, `deleteContact`) MUST add one notice per registered extension (`S`, contact, user) to `notices`, at least once after commit, and none for a write that did not commit. A user removed from `spaceUsers` always departs. A user who only loses a document or brief binding, or `member` on one, has not departed when their own record names another contact whose brief still binds them with `member`.

### Out of scope

- **System Spaces.** Any signed-in user may act on a system Space and per-record authorization belongs to its extension (`space_worker.go:126-131`).
- **Invite lifecycle:** creating, sending, revoking, claiming and declining invites (Invitus), including claim drift (`2ebe1cb`, now on `origin/main`).
- **Space creation and deletion**, except that deletion is the way out of REQ `never-empty-space`.
- **Notice delivery mechanics:** Cloud Tasks, retries and the commit proof behind REQ `departure-notified`.
- **Transactions and concurrency:** each operation is one atomic step here.
- **Contact fields** other than binding, roles, status and children; `excluded`, `ex-member` and product roles are treated as ordinary strings.

## Acceptance Criteria

### AC: outsider-refused

**Requirements:** space-membership#req:space-users-only

**Given** the fixture
**When** outsider D calls `createMember`, `ensureMember(cK, user D, by manager)`, `setRoles(cC, add [adult])`, `removeMember(cC)`, `archiveContact(cC)`, `setStatus([cC], archived)` or `deleteContact(cC)`
**Then** each is refused as Unauthorized, and nothing changes.

**Implemented on origin/main:** yes. Every route reaches `RunModuleSpaceWorkerWithUserCtx`: `RunContactWorker` and `RunContactusSpaceWorker` through `backend/dal4contactus/contact_worker.go:63` and `contactus_space_worker.go:39`; `createMember` through `CreateSpaceItem` (`create_contact.go:62`, core-modules `space_worker.go:400`). It refuses before the transaction (core-modules `module_space_worker.go:308`, `space_worker.go:126-137`).

### AC: manager-table

**Requirements:** space-membership#req:one-manager-table

**Given** the fixture
**When** membership management is decided for each caller
**Then** A, A2 and B are managers; C is not; E is a manager if and only if `contributorManages` (today: yes); a caller with no brief in `S` is not.

**Implemented on origin/main:** yes, for `contributorManages = true`. `backend/facade4contactus/ensure_space_member.go:200-202` delegates to core-modules `grantable_member_role.go:69-76`.

### AC: member-creates-unbound-member

**Requirements:** space-membership#req:unbound-member-by-any-user

**Given** the fixture
**When** C calls `createMember(roles [child])`
**Then** a new contact `cN` exists with roles `child` and `member` on its document and brief, bound to no user; `spaceUsers` and `moduleUsers` are unchanged; no user record changes.

**Implemented on origin/main:** yes. `backend/facade4contactus/create_member.go:34-36`, `create_contact.go:96-100`, `120-128`.

### AC: brief-without-member-cannot-create

**Requirements:** space-membership#req:unbound-member-by-any-user

**Given** the fixture, with `member` missing from `cA`'s document and brief (A has access; `cA`'s roles are `creator`, `owner`, `contributor`)
**When** A calls `createMember(roles [child])`
**Then** it is refused (Other, "user is not a member of the space") and nothing is created.

**Implemented on origin/main:** yes. `backend/facade4contactus/create_contact.go:96-100`.

### AC: created-contact-binds-no-user

**Requirements:** space-membership#req:unbound-member-by-any-user, space-membership#req:one-binding-per-user

**Given** the fixture
**When** C calls `createMember(roles [], user A)`, or `createMember(roles [], user D)`
**Then** both are refused as BadRequest and nothing is created.

**Implemented on origin/main:** fixed in PR #213: both routes refuse a client-supplied binding at request validation (`backend/dto4contactus/create_contact.go`, `ClientCreateContactRequest`; `backend/dal4contactus/create_member.go`). Finding F9, fixed in PR #213.

### AC: member-cannot-create-authority-contact

**Requirements:** space-membership#req:authority-roles-need-a-grantor

**Given** the fixture
**When** C calls `createMember(roles [owner])`, or E calls `createMember(roles [contributor])`
**Then** both are refused as Forbidden and nothing is created.

**Implemented on origin/main:** yes. `backend/facade4contactus/create_contact.go:127-128`, core-modules `grantable_member_role.go:190-209`.

### AC: manager-grants-access

**Requirements:** space-membership#req:access-grant-channels, space-membership#req:projections-consistent

**Given** the fixture
**When** B calls `ensureMember(cK, user D, by manager)`
**Then** `cK`'s document and brief bind D with roles `[member]`; `spaceUsers = moduleUsers = [A, A2, B, E, C, D]`; D's record lists `S` with `spaces[S] = {contactID: cK, roles: [member]}`. Calling it again changes nothing.

**Implemented on origin/main:** yes. `backend/facade4contactus/ensure_space_member.go:92-97`, `148-183`.

### AC: non-manager-cannot-grant-access

**Requirements:** space-membership#req:access-grant-channels

**Given** the fixture
**When** C calls `ensureMember(cK, user D, by manager)`
**Then** it is refused as Forbidden and nothing changes.

**Implemented on origin/main:** yes. `backend/facade4contactus/ensure_space_member.go:92-97`.

### AC: self-join-binds-only-the-caller

**Requirements:** space-membership#req:access-grant-channels

**Given** the fixture, and an extension whose join policy admits D
**When** D calls `ensureMember(cK, user D, by self_join)`; separately, D calls `ensureMember(cK, user C, by self_join)`, and `ensureMember(cK, user D, owner, by self_join)`
**Then** the first succeeds with the end state of AC `manager-grants-access`; the second is refused as Forbidden; the third is refused as BadRequest; the refused calls change nothing.

**Implemented on origin/main:** yes. `backend/facade4contactus/ensure_space_member.go:38-47`; `backend/dto4contactus/ensure_space_member.go:53-59`.

### AC: self-join-acquires-no-authority

**Requirements:** space-membership#req:access-grant-channels, space-membership#req:authority-roles-need-a-grantor

**Given** the fixture, and an extension whose join policy admits D, after B has called `createContact([contributor])`, which created contact `cM`: document `active` and brief, bound to no user, roles `[contributor]`
**When** D calls `ensureMember(cM, user D, by self_join)`; separately, A calls `ensureMember(cA, user A, by self_join)`
**Then** D's call is refused as Forbidden and changes nothing: `cM` stays unbound with roles `[contributor]`, D is not in `spaceUsers` or `moduleUsers`, and D's record does not list `S`. A's call is allowed and changes nothing: A is already a Space user and `cA` already binds A, so it confers nothing new.

**Implemented on origin/main:** fixed in PR #213: `backend/facade4contactus/ensure_space_member.go` check 5a. Finding F13, fixed in PR #213.

### AC: binding-is-unique

**Requirements:** space-membership#req:one-binding-per-user

**Given** the fixture
**When** (a) B calls `ensureMember(cK, user C, by manager)`; (b) B calls `ensureMember(cC, user D, by manager)`; (c) after A2 has called `removeMember(cA)` (A's brief is gone, `cA`'s `active` document still binds A), A2 calls `ensureMember(cK, user A, by manager)`
**Then** each is refused as BadRequest and changes nothing.

**Implemented on origin/main:** (a) and (b) in `backend/facade4contactus/ensure_space_member.go`; (c) fixed in PR #213, which also searches active contact documents for another binding. Finding F10, fixed in PR #213.

### AC: grantor-grants-authority-roles

**Requirements:** space-membership#req:authority-roles-need-a-grantor

**Given** the fixture
**When** A calls `setRoles(cC, add [owner])`; separately, B calls `setRoles(cC, add [admin])`, E calls `setRoles(cC, add [owner])`, and C calls `setRoles(cK, add [contributor])`
**Then** A's call leaves `cC`'s document and brief roles `[member, owner]`; B's leaves them `[member, admin]`; E's and C's are refused as Forbidden and change nothing.

**Implemented on origin/main:** yes. `backend/facade4contactus/update_contact_roles.go:34-53`, core-modules `grantable_member_role.go:190-209`.

### AC: no-self-elevation

**Requirements:** space-membership#req:authority-roles-need-a-grantor

**Given** the fixture
**When** A calls `setRoles(cA, add [admin])`, B calls `setRoles(cB, add [owner])`, or A calls `setRoles(cA, add [owner])` (which A already holds)
**Then** each is refused as Forbidden ("may not write an elevated space member role onto their own contact") and nothing changes.

**Implemented on origin/main:** yes. Core-modules `grantable_member_role.go:200-202`, via `backend/facade4contactus/update_contact_roles.go:44-52`. The gate reads the request, so the third call is refused although it would change nothing.

### AC: grantor-revokes-authority-roles

**Requirements:** space-membership#req:authority-roles-revoked-by-a-grantor

**Given** the fixture
**When** A2 calls `setRoles(cA, remove [owner])`; separately, A calls `setRoles(cA, remove [owner])` (A2 remains an owner), and C calls `setRoles(cE, remove [contributor])`
**Then** A2's and A's calls each leave `cA`'s roles `[member, creator, contributor]`; C's is refused as Forbidden and changes nothing.

**Implemented on origin/main:** yes. Core-modules `grantable_member_role.go:190-209`.

### AC: role-edit-request-validated

**Requirements:** space-membership#req:member-role-not-removed-by-role-edit

**Given** the fixture
**When** B calls `setRoles(cC, remove [member])`, `setRoles(cC)` with nothing to add or remove, or `setRoles(cC, add [adult], remove [adult])`
**Then** each is refused as BadRequest and nothing changes.

**Implemented on origin/main:** yes. `backend/dto4contactus/set_contact_roles_request.go:15-32`.

### AC: role-edit-ending-membership-gated

**Requirements:** space-membership#req:member-role-not-removed-by-role-edit, space-membership#req:membership-ending-gate, space-membership#req:departure-notified

**Given** the fixture, with one registered extension `x`, where `cB`'s and `cC`'s documents have lost `member` (roles `[admin]` and `[]`) while their briefs keep it (`[member, admin]` and `[member]`)
**When** C calls `setRoles(cB, add [adult])`; separately, B calls `setRoles(cC, add [adult])`, and C calls `setRoles(cC, add [adult])`
**Then** C's call on `cB` is refused as Forbidden: it would drop `member` from a brief that binds B, C is not a membership manager and `cB` is not C's own. It changes nothing and adds no notice. B's call and C's call on `cC` are each allowed: `cC`'s document and brief roles become `[adult]`, both still bind C, `spaceUsers` and `moduleUsers` are unchanged, C's record has `spaces[S].roles = [adult]` and is otherwise unchanged, and the committed write adds (`x`, `S`, `cC`, C) to `notices`.

**Implemented on origin/main:** yes. `backend/facade4contactus/update_contact.go:171-198` (#204); Go test `TestMemberRemovalHook_RoleEditThatEndsAMembership` (`member_removal_hook_test.go:707-790`) covers the refusal and the notice.

### AC: server-assigned-roles-refused

**Requirements:** space-membership#req:server-assigned-roles-trusted-only

**Given** the fixture, with `serverAssigned = {seat}`, and contact `cS` whose document is `active`, carries `seat` and has no brief
**When** A calls `setRoles(cC, add [seat])`, `setRoles(cS, remove [seat])`, `setRoles(cS, add [adult])`, or `setStatus([cS], active)`
**Then** each is refused as Forbidden and nothing changes.

**Implemented on origin/main:** yes. `backend/facade4contactus/update_contact_roles.go:38-43`, `update_contact.go:186-191`, `set_contact_status.go:124-128`.

### AC: manager-removes-member

**Requirements:** space-membership#req:remove-member-authority, space-membership#req:remove-member-effects, space-membership#req:projections-consistent

**Given** the fixture, with C's `defaultSpace = S`
**When** B calls `removeMember(cC)`
**Then** the brief `cC` is gone; `spaceUsers = moduleUsers = [A, A2, B, E]`; C's record lists neither `S` nor `spaces[S]`, and C's `defaultSpace` is unset; `cC`'s document still exists, `active`, with roles `[]` and, while `removeUnbindsDocument` is false, still bound to C.

**Implemented on origin/main:** yes, for `removeUnbindsDocument = false`. `backend/facade4contactus/remove_member.go:56-86`, `181-256`.

### AC: ordinary-member-cannot-remove-others

**Requirements:** space-membership#req:remove-member-authority

**Given** the fixture
**When** C calls `removeMember(cB)`, or `removeMember(cK)`
**Then** both are refused as Forbidden and nothing changes.

**Implemented on origin/main:** yes. `backend/facade4contactus/remove_member.go:56`, `ensure_space_member.go:235-241`.

### AC: member-leaves

**Requirements:** space-membership#req:remove-member-authority, space-membership#req:remove-member-effects, space-membership#req:space-users-only

**Given** the fixture, with C's `defaultSpace = S`
**When** C calls `removeMember(cC)`; then C calls `removeMember(cC)` again; then B calls `removeMember(cC)`
**Then** after the first call the state is that of AC `manager-removes-member`. C's second call is refused as Unauthorized, because C is no longer a Space user. B's call is allowed (the brief is absent) and changes nothing.

**Implemented on origin/main:** yes. `backend/facade4contactus/remove_member.go:53-86`; core-modules `module_space_worker.go:308`.

### AC: drifted-contact-is-not-self

**Requirements:** space-membership#req:remove-member-authority, space-membership#req:archive-ends-membership

**Given** the fixture, plus contact `cX` whose document binds C while its brief binds B (drifted), with roles `[member]`
**When** C calls `removeMember(cX)` or `archiveContact(cX)`
**Then** both are refused as Forbidden, because `cX` also binds B; nothing changes.

**Implemented on origin/main:** yes, since #204 (`4171d88`): `backend/facade4contactus/ensure_space_member.go:237-243`, `269-290`. Finding F2, now fixed.

### AC: last-user-cannot-leave

**Requirements:** space-membership#req:never-empty-space

**Given** a Space whose `spaceUsers` is `[A]`, with A bound by `cA`
**When** A calls `removeMember(cA)` or `archiveContact(cA)`
**Then** it is refused as BadRequest ("the last member cannot leave the space; delete the space instead") and nothing changes.

**Implemented on origin/main:** yes. `backend/facade4contactus/remove_member.go:61`, `133-154`.

### AC: archive-ends-access

**Requirements:** space-membership#req:archive-ends-membership, space-membership#req:membership-ending-effects, space-membership#req:projections-consistent

**Given** the fixture, with C's `defaultSpace = S`
**When** C calls `archiveContact(cC)`; separately, B calls `archiveContact(cC)`, C calls `archiveContact(cB)`, and B calls `archiveContact(cK)`
**Then** C's and B's calls on `cC` each give the state of AC `manager-removes-member`: `cC` has no brief, its document is `active`, still bound to C, with roles `[]`, and C has no access. C's call on `cB` is refused as Forbidden and changes nothing. `archiveContact(cK)` (no user) removes `member` from `cK`'s document and brief and changes nothing else.
**And when**, after B's call on `cC`, B calls `setStatus([cC], active)`
**Then** `cC` has a brief again and C still has no access: every call by C is refused as Unauthorized. After B calls `ensureMember(cC, user C, by manager)`, C is a Space user again.

Replaces AC `archive-keeps-access` (founder, 2026-12-26; the reason is in REQ `archive-ends-membership`).

**Implemented:** `backend/facade4contactus/archive_contact.go`, through `membership_ending.go`, with the change that introduced this AC.

### AC: membership-ending-delete-and-status-gated

**Requirements:** space-membership#req:membership-ending-gate

**Given** the fixture
**When** C calls `deleteContact(cB)` or `setStatus([cB], archived)`; separately, B calls `deleteContact(cC)`, C calls `deleteContact(cC)`, and C calls `deleteContact(cK)`
**Then** C's calls on `cB` are refused as Forbidden and change nothing. The other three pass the gate; what they then do to C's access is AC `membership-ending-keeps-projections`, and `deleteContact(cK)` (no user) proceeds as in the operations table.

**Implemented on origin/main:** yes, since #204 (`4171d88`); PR #213 moves the gate to `membershipEnding.gate` (`backend/facade4contactus/membership_ending.go`), called from `delete_contact.go` and `set_contact_status.go`. Finding F5, now fixed.

### AC: membership-ending-keeps-projections

**Requirements:** space-membership#req:membership-ending-effects, space-membership#req:projections-consistent

**Given** the fixture
**When** B calls `deleteContact(cC)`, or `setStatus([cC], archived)`
**Then** with `endingByStatusOrDelete = refuse`, the call is refused as BadRequest and nothing changes. With `revokeAccess`, `cC` gets the new status and loses its brief, and C's access ends as in AC `manager-removes-member` (`spaceUsers = moduleUsers = [A, A2, B, E]`, C's record without `S`). Either way no Space user is left without a brief.

**Implemented on origin/main:** fixed for `revokeAccess` in PR #213 (`backend/facade4contactus/membership_ending.go`). Finding F4, fixed in PR #213.

### AC: delete-removes-descendant-briefs

**Requirements:** space-membership#req:projections-consistent

**Given** the fixture, plus contact `cP` (bound to no user) whose child is `cK`
**When** B calls `deleteContact(cP)`
**Then** `cP` and `cK` are both `deleted` and neither has a brief.

**Implemented on origin/main:** yes, since #204 (`4171d88`): `backend/facade4contactus/delete_contact.go:91-96`. Finding F6, now fixed.

### AC: contact-edit-cannot-restore-briefs

**Requirements:** space-membership#req:authority-roles-need-a-grantor, space-membership#req:projections-consistent

**Given** the fixture, after A2 has called `removeMember(cA)`: `cA`'s document is `active`, still binds A, and has roles `[creator, owner, contributor]`; `cA` has no brief; A is not a Space user. Plus contact `cZ`, bound to no user, roles `[member]`, document `archived`, no brief
**When** C calls `setStatus([cA], active)`; separately, C calls `setRoles(cA, add [adult])`; separately, B calls `setRoles(cZ, add [adult])`
**Then** C's two calls are refused as Forbidden and change nothing, because re-creating `cA`'s brief would write `creator`, `owner` and `contributor` for a caller with no grantor role. B's call sets `cZ`'s document roles to `[member, adult]` and creates no brief, because `cZ` is not `active`.

**Implemented on origin/main:** fixed in PR #213: re-creating a brief takes the grantor check (`authorizeBriefRecreation`, from `set_contact_status.go` and `update_contact.go`), and `update_contact` re-creates one only for an `active` document. Findings F3 and F11, fixed in PR #213.

### AC: departure-notified-once-committed

**Requirements:** space-membership#req:departure-notified

**Given** the fixture, with one registered extension `x`
**When** B calls `removeMember(cC)` and it commits; separately, the same call is aborted before commit; separately, C calls `archiveContact(cC)` and then B calls `removeMember(cC)`; separately, with `member` missing from `cC`'s document and brief, B calls `removeMember(cC)`
**Then** the first adds (`x`, `S`, `cC`, C) to `notices`; the aborted call adds nothing; in the third, `archiveContact` adds (`x`, `S`, `cC`, C) and `removeMember` adds nothing, because C had already left; the fourth adds (`x`, `S`, `cC`, C) although `member` was already gone, because C left `spaceUsers`.

**Implemented on origin/main:** yes, since #204 (`4171d88`): `backend/dal4contactus/member_departure.go:113-224`, `backend/memberremoval4contactus/member_removal.go`.

### AC: contributor-cannot-end-grantors

**Requirements:** space-membership#req:grantors-ended-by-grantors, space-membership#req:remove-member-authority, space-membership#req:membership-ending-gate

**Given** the fixture, plus contact `cG`, bound to no user, whose document or brief holds `owner`, `admin` or `creator`
**When** contributor E calls `removeMember`, `archiveContact`, `setStatus` archived or deleted, or `deleteContact` on `cA`, `cA2`, `cB` or `cG`, or `setStatus([cC, cB], archived)`; separately, C makes the same calls on `cG`
**Then** each is refused as Forbidden and changes nothing. The same calls by E on `cC` and on E's own `cE`, by B on `cA` and `cG`, and by A2 on `cB` are allowed.

**Implemented:** `backend/facade4contactus/owner_protection.go`, `authorizeActingOnMembers` (`ensure_space_member.go`) and `membershipEnding.gate` (`membership_ending.go`), with the change that introduced this AC.

### AC: last-owner-stays

**Requirements:** space-membership#req:last-owner-stays, space-membership#req:never-empty-space

**Given** the fixture, after A2 has called `setRoles(cA2, remove [owner])` (A is the only owner left)
**When** A or B calls `removeMember(cA)`, `archiveContact(cA)`, `setStatus([cA], archived)`, `setStatus([cA], deleted)`, `deleteContact(cA)` or `setRoles(cA, remove [owner])`; separately, from the unchanged fixture, B calls `setStatus([cA, cA2], archived)`, or `deleteContact` on a contact whose children are `cA` and `cA2`
**Then** each is refused as BadRequest ("a space must have an owner: make someone else an owner first, or archive the space") and changes nothing.
**And when** A calls `setRoles(cC, add [owner])` and then `removeMember(cA)`
**Then** both are allowed. In a Space that has no owner, `removeMember(cC)` by B is allowed.

**Implemented:** `backend/facade4contactus/owner_protection.go` (`refuseLosingLastOwner`), called from every ending and from `update_contact.go`, with the change that introduced this AC.

### AC: user-record-mirrors-roles

**Requirements:** space-membership#req:user-record-mirrors-roles

**Given** the fixture
**When** A calls `setRoles(cC, add [owner])`, and then C calls `setRoles(cA, remove [owner])`
**Then** C's `spaces[S].roles` is `[member, owner]` and core-modules' owner check (`ReadSpaceOwnerInSession`) accepts C; A's is `[contributor, creator, member]` and the check refuses A.
**And when**, separately, `cC`'s brief is missing while C still has access, and B calls `setStatus([cC], active)` or edits `cC`
**Then** the brief is re-created and C's `spaces[S].roles` equals its roles.
**And when**, separately, a second contact that binds C gets a role by `setRoles`, or `cC` gets one that C's record already has
**Then** C's record is not written.

**Implemented:** `backend/facade4contactus/user_space_roles.go`, with the change that introduced this AC.

### AC: non-default-policy-branches

**Requirements:** space-membership#req:authority-roles-revoked-by-a-grantor, space-membership#req:remove-member-authority, space-membership#req:access-grant-channels, space-membership#req:member-role-not-removed-by-role-edit

**Given** the fixture, after A2 has called `setRoles(cA2, remove [owner])` (A is the only owner left), with `ownerFlagBy = grantorNotSelf`, `actOnHigherRank = false` and `memberLabelBy = managerOrSelf`, and with `member` missing from `cC`'s document and brief
**When**, each from that state, (a) A calls `removeMember(cA)`; (b) B calls `setRoles(cA, remove [owner])`; (c) E calls `ensureMember(cK, user D, owner, by manager)`; (d) A calls `ensureMember(cA, user A, owner, by manager)`; (e) B calls `removeMember(cA2)`; (f) C calls `setRoles(cC, add [member])`; (g) E calls `setRoles(cC, add [member])`; (h) C calls `setRoles(cB, add [member])`
**Then** (a) is refused as BadRequest (last owner); (b) is refused as Forbidden (B, an admin, out-ranked by owner A; the rank check comes before the last-owner check); (c) is refused as Forbidden (E holds no grantor role); (d) is refused as Forbidden (the contact is bound to the caller); (e) is allowed, since `cA2` (roles `[member]`) ranks below admin; (f) is allowed (C's own contact); (g) is allowed (E is a manager); (h) is refused as Forbidden (the check reads the request, although `cB` already has `member`). Each refusal changes nothing.

**Implemented on origin/main:** (a) yes, by today's values (AC `last-owner-stays`). The rest is not applicable: `origin/main` implements today's values of these parameters.

## Open Questions

Each is a policy parameter above unless it says otherwise.

1. **May the last owner leave, or step down, while other users remain?** (`lastOwnerMayStepDown`.) **Answered** (founder, 2026-12-26): no. The last owner cannot leave or be removed until someone else is made an owner; they can archive the Space instead. `lastOwnerMayStepDown = false`, REQ `last-owner-stays`. Since a Space with an owner always has a membership manager, the same question about the last manager falls away for it.
2. **Which tier is `contributor`, and who may use `ensureMember`'s `owner`?** (`contributorManages`, `ownerFlagBy`.) A contributor counts as a membership manager (`ensure_space_member.go:200-202`), so it may add any member, and remove any but owners, admins and creators (REQ `grantors-ended-by-grantors`); `grantable_member_role.go:117-121` says the founder has not ratified its tier for invites. `ensureMember` with `owner` checks only that the actor is a manager (`ensure_space_member.go:92-97`, `121-129`), so today a contributor may make another user, or themself, an owner. Two stated intents conflict: `ensure_space_member.go:187-189` and `grantable_member_role.go:41-48` say a manager may mint owners; `grantable_member_role.go:171-181` says only a grantor may write an elevated role and nobody may elevate their own contact. A production flow relies on the self case (sneat-go `pkg/modules/sportius/core_port.go:91`). A manager can also give a user `owner` without the flag, by binding them to a contact that already carries it; `ownerFlagBy = grantorNotSelf` does not yet say whether that path follows the same rule. See finding F1.
3. **May a manager remove, demote or out-grant a member of higher rank?** (`actOnHigherRank`, `contributorEndsGrantors`.) **Answered for contributors** (founder, 2026-12-26): they are blocked from archiving or removing owners and admins. `contributorEndsGrantors = false`, REQ `grantors-ended-by-grantors`. Owners, admins and creators keep today's authority over each other: B (admin) may remove `cA` while another owner remains, remove `owner` from A or grant `owner` to C. No code or spec states a rank order; the Feature uses a proposed one for `false` (Policy parameters), which the founder should confirm with this answer.
4. **What should `deleteContact`, `setStatus` archived/deleted and `archiveContact` do to a membership holder's user?** (`endingByStatusOrDelete`.) Refuse in favour of `removeMember`, or revoke access as `removeMember` does. **Answered** (founder, 2026-12-12): "Revoke access (Recommended)". `endingByStatusOrDelete = revokeAccess` stands, implemented in PR #213 (finding F4). For `archiveContact` **answered** (founder, 2026-12-26): the same (REQ `archive-ends-membership`).
5. **Should a brief that binds a user and carries `member` always imply that the user is a Space user?** Not a parameter yet: every binding path in scope grants access with `member`, `customer` is the documented exception, and `setRoles(add [member])` on a `customer` brief breaks it today (see Open Question 8).
6. **Should `removeMember` unbind the contact's document and drop its other roles?** (`removeUnbindsDocument`.) Today it drops only `member` (`remove_member.go:65-67`), which is what let findings F3, F10 and F11 work (all three now fixed). Since the F10 fix, a removed user whose old `active` document still binds them cannot be bound to a new contact (an archived or deleted one binds nobody, and once a new brief binds the user the old contact's brief cannot be re-created); the way back is the old contact (its brief re-created, then `ensureMember`). With `false`, may a grantor restore a removed owner's brief (A2 calling `setStatus([cA], active)` re-creates a brief binding A with `owner`; a later self-join by A is then refused, REQ `access-grant-channels`, but a manager's `ensureMember(cA, user A, by manager)` would reactivate it)? Related ruling (founder, 2026-12-12), on how F10 finds a binding: "Add userContacts record (Recommended)". A per-Space record `spaces/{spaceID}/ext/contactus/userContacts/{userID}` naming the user's contact, read by ID in the transaction and written on every bind and unbind, replaces the `userID` query `ensureMember` runs today. It comes in a follow-up PR with a backfill; PR #213 keeps the query meanwhile.
7. **Must a user's `spaces[S].roles` mirror the roles of the brief that binds them, and which is authoritative?** **Answered** (2026-12-26): yes, the brief is authoritative and `spaces[S].roles` mirrors it (REQ `user-record-mirrors-roles`). It follows from the founder's ruling that the last owner can archive the Space: core-modules' owner/admin checks read `spaces[S].roles` (`space_owner_authority.go:83-92`). Finding F8, now fixed. Not a policy parameter.
8. **Who may add `member` to an existing contact?** (`memberLabelBy`.) Today any Space user may (`grantable_member_role.go:195-199`), so any Space user can put the label back on an archived contact; since 2026-12-26 that gives no access, which only `ensureMember` or an invite does. `grantable_member_role.go:78-85` lets any contact grant `member` by invite. See finding F12.

---
*This document follows the https://specscore.org/feature-specification*
