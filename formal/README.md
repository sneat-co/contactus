# Space membership: executable Lean model

An executable reference model of the Feature
[`spec/features/space-membership`](../spec/features/space-membership/README.md),
written from that Feature's text alone (no Go source was read). It is part 1 of
the SpecScore "Lean as specification" pilot; the record, cost log and findings
are in [`PILOT.md`](PILOT.md).

- `SpaceMembership/Model.lean`: state, policy parameters, the nine operations
  (checks in the order of the Feature's Operations table), and `consistent`, a
  computable check of REQ `projections-consistent`.
- `SpaceMembership/Fixture.lean`: the Feature's fixture.
- `SpaceMembership/Examples.lean`: every acceptance criterion as `#guard`
  checks, under today's policy and under the non-default values each AC names.
  A false `#guard` fails the build. There are no theorems or propositions.
- `Oracle.lean`: the `membership-oracle` executable (JSON lines in and out).
- `oracle-smoke.jsonl`: sample scenarios.

The model states the **intended** semantics. It does not model the Feature's
"Known divergences on origin/main"; those would be the expected mismatches
below, and today there are none.

## Build

Core Lean only (no Mathlib), toolchain `leanprover/lean4:v4.36.0`.

```sh
cd formal
lake build                     # library + all #guard examples
lake build membership-oracle   # .lake/build/bin/membership-oracle
```

## Quickstart: run the model and the differential test

You need [elan](https://github.com/leanprover/elan) (it installs the toolchain
in `lean-toolchain` on first use) and Go 1.27 (`backend/go.mod`: `go 1.27.0`,
`toolchain go1.27.4`). From the repository root:

```sh
# 1. Build both Lean targets: the library (a false #guard fails the build) and the oracle.
(cd formal && lake build && lake build membership-oracle)

# 2. Ask the model directly: one scenario per line, one answer per line.
formal/.lake/build/bin/membership-oracle formal/oracle-smoke.jsonl
echo '{"ops":[{"op":"removeMember","caller":"C","contact":"cC"}]}' | formal/.lake/build/bin/membership-oracle

# 3. Run the differential and property tests against the Go facades, writing conformance JSON.
cd backend
CONTACTUS_MEMBERSHIP_ORACLE=$PWD/../formal/.lake/build/bin/membership-oracle \
MEMBERSHIP_SEED=20261211 MEMBERSHIP_CASES=1500 \
MEMBERSHIP_EVIDENCE=/tmp/membership-conformance.json \
  go test ./facade4contactus -run 'TestMembershipDifferential|TestMembershipProperty' -count=1 -v
```

- If `CONTACTUS_MEMBERSHIP_ORACLE` is unset, both tests skip. If it is set but empty, or names a missing or non-executable file, both fail.
- `MEMBERSHIP_SEED` defaults to the clock and `MEMBERSHIP_CASES` to 200; the CI job (`.github/workflows/formal-membership.yml`) uses the values above.
- The evidence file says `"result": "pass"` only when all three suites (`differential-acceptance`, `differential-random`, `properties`) ran and passed.
- How the harness works and what it found is in [`PILOT.md`](PILOT.md).

## Oracle protocol

```
membership-oracle [FILE]
```

Reads FILE (or stdin) one line at a time; blank lines are skipped. Each line is
one **scenario**; each scenario produces exactly one output line. The exit status
is 0 when every line was a valid scenario and 2 when any line was a protocol
error.

### Scenario (input line)

```json
{"policy": {...}, "fixture": "standard" | {state}, "ops": [op, ...]}
```

| key | required | meaning |
|---|---|---|
| `policy` | no | any subset of the policy parameters below; missing ones take the default |
| `fixture` | no | `"standard"` (default) is the Feature's fixture; an object is an explicit state (schema below) |
| `ops` | yes | operations, run in order; a refused op changes nothing and the next op runs on the unchanged state |

Unknown keys anywhere (scenario, policy, op, state) are protocol errors.

### Policy

| key | values | default (`Policy.today`) |
|---|---|---|
| `lastOwnerMayStepDown` | `true`, `false` | `false`, the founder's ruling of 2026-12-26 |
| `contributorManages` | `true`, `false` | `true` |
| `contributorEndsGrantors` | `true`, `false` | `false`, the founder's ruling of 2026-12-26 |
| `ownerFlagBy` | `"manager"`, `"grantorNotSelf"` | `"manager"` |
| `actOnHigherRank` | `true`, `false` | `true` |
| `endingByStatusOrDelete` | `"refuse"`, `"revokeAccess"` | `"revokeAccess"`, the founder's ruling of 2026-12-12, implemented in PR #213 (finding M2 resolved); it also covers `archiveContact` since the ruling of 2026-12-26 |
| `memberLabelBy` | `"anySpaceUser"`, `"managerOrSelf"` | `"anySpaceUser"` |
| `removeUnbindsDocument` | `true`, `false` | `false` |

### Operations

Every op has `"op"` and `"caller"` (the authenticated user ID).

| `op` | other keys | Feature operation |
|---|---|---|
| `createMember` | `roles` (string[]), `user`? , `id`? | `createMember(roles, user?)` |
| `createContact` | `roles`, `user`?, `id`? | `createContact(roles, user?)` |
| `ensureMember` | `contact`, `user`?, `owner` (bool, default false), `by` (string) | `ensureMember(contact, user?, owner, by)` |
| `setRoles` | `contact`, `add` (string[]), `remove` (string[]) | `setRoles` (`update_contact` with `roles`) |
| `editContact` | `contact` | a contact edit other than roles (names, gender, …) that changes the document |
| `removeMember` | `contact` | `removeMember(contact)` |
| `archiveContact` | `contact` | `archiveContact(contact)` |
| `setStatus` | `contacts` (string[]), `status` (string) | `setStatus(contacts, status)` |
| `deleteContact` | `contact` | `deleteContact(contact)` |

- `user` given to `createMember`/`createContact` is not a protocol error: it
  reaches the model and is refused (`BadRequest`, check `createMember.0a`).
- `id` names the ID the server chose for a created contact, so the model's state
  lines up with the implementation's. Without it the model picks `cN`, then `cN2`,
  `cN3`, …. An `id` that is already a contact is a protocol error.
- `by`, `status`, and empty `add`/`remove`/`contacts` are passed through: values
  the Feature's *request* checks reject come back as model `BadRequest`.
- Request checks run before check 0, as the Feature says, so an outsider sending
  a malformed request gets `BadRequest`, not `Unauthorized`.

### Answer (output line)

A valid scenario:

```json
{"ok": true, "initialState": {state}, "results": [result, ...]}
```

One result per op:

```json
{"ok": true, "state": {state}, "newContact": "cN"}
{"ok": false, "error": "Forbidden", "check": "setRoles.4", "reason": "...", "state": {state}}
```

- `state` is always the full state after the op; on a refusal it is the state
  before it, unchanged. `newContact` appears only on a successful create.
- `error` is the Feature's error class: `Unauthorized`, `Forbidden`,
  `BadRequest` or `Other`.
- `check` names the refusing check as `<op>.<n>`, numbered as in the Feature's
  Operations table: `.0` is check 0 (caller in `spaceUsers`), `createMember.0a`
  the request check on `user`, `setStatus.4`/`.5` the membership-ending gate and
  the `endingByStatusOrDelete` / never-empty / last-owner checks (for
  `archiveContact`, `archiveContact.1` and `.2`), and for
  `deleteContact` `deleteContact.3a` (= setStatus check 4) and `deleteContact.3b`
  (= setStatus check 5). `editContact` uses `editContact.0`, `.2` and `.8`
  (setRoles checks 0, 2 and 8). Lettered checks are the Feature's own
  (`ensureMember.5a`: a self-join that would confer an authority-conferring
  role; `setRoles.6a`: a role edit that would drop `member` from a brief that
  binds a user, gated as `removeMember` check 1). `reason` is informative only.
- The implementation does not report check numbers; compare `ok` and `error`,
  and use `check` to explain a mismatch.

A protocol error (the line is not JSON, has an unknown key or op, a missing
required field, a wrongly typed value, or a colliding `id`):

```json
{"ok": false, "error": "bad-request: <message>"}
```

It has no `results`, and makes the process exit 2. The model's own error class
is spelled `BadRequest`; the protocol error starts with `bad-request:`.

### State (input `fixture` object and every output `state`)

```json
{
  "space": "S",
  "spaceUsers": ["A", "A2"],
  "moduleUsers": ["A", "A2"],
  "briefs": {"cA": {"userID": "A", "roles": ["member", "owner"]}},
  "docs": {"cA": {"userID": "A", "roles": ["member", "owner"], "status": "active", "children": []}},
  "userRecords": {"A": {"spaceIDs": ["S"], "spaces": {"S": {"contactID": "cA", "roles": ["member", "owner"]}}, "defaultSpace": null}},
  "serverAssigned": [],
  "extensions": ["x"],
  "notices": [{"extension": "x", "space": "S", "contact": "cC", "user": "C"}]
}
```

- Output always carries every key; on input every key is optional (`space`
  defaults to `"S"`, lists to `[]`, maps to `{}`, `userID` and `defaultSpace` to
  `null`, `status` to `"active"`).
- Sets: every `roles` array and `serverAssigned` are emitted sorted and
  deduplicated. Compare them as sets.
- Ordered: `spaceUsers`, `moduleUsers` and `spaceIDs` keep insertion order (a
  joining user is appended). The Feature does not require an order: compare them
  as sets unless the implementation guarantees one. `notices` is in emission
  order; `children` as given.
- JSON object keys are emitted sorted.
- A missing brief or document is absent from its map. A user with no record is
  absent from `userRecords`. Outsider D in the standard fixture has a record
  with no Space.
- The emitted state round-trips: feeding an `initialState` back as `fixture`
  gives identical results.

### Notices

`notices` holds every departure notice emitted so far, appended by the committed
write that caused it, one per registered extension, in contact order then
extension order. The model emits each notice exactly once. The Feature requires
"at least once", so a harness should compare notices as a set of distinct
(extension, space, contact, user) tuples. A refused op adds none. The rule (finding
M8): user `U`, bound by a contact of the write's cascade before it, departs when the
write removes `U` from `spaceUsers`, or when the contact stops being a membership
holder for `U` and `U`'s record does not name another contact whose brief still
binds `U` with `member`. A role edit's cascade is its one contact: it departs a
user only through `setRoles` check 6a (the brief loses `member`).

## Expected mismatches against origin/main (for the harness author)

The model is the Feature's intended semantics. This list follows the Feature's
"Known divergences on origin/main" table, and it is **empty**: the
differential test must agree with production on every compared step, and a
mismatch is a regression or a model error.

No longer expected to mismatch, because PR #213 fixed them
fixed them in production:

| key | what was fixed | AC |
|---|---|---|
| F13, F13-order | a self-join onto a contact (or with user-record roles) that confers authority is refused (Forbidden, `ensureMember.5a`), before the binding checks | `self-join-acquires-no-authority`; harness case `finding:F13-order` |
| F14 | an unknown `setStatus` status is BadRequest at the request (`setStatus.1`) | harness case `finding:F14` |
| F3 | `setStatus(active)` re-creating a brief takes the grantor check (`setStatus.3`) | `contact-edit-cannot-restore-briefs` |
| F4 | `deleteContact` / `setStatus` archived/deleted end the user's access (`revokeAccess`) | `membership-ending-keeps-projections` |
| M3 | the same writers gate and revoke a contact whose brief binds a Space user without `member` (`endsAccess`, `revokedBy`; a Feature fix) | harness case `finding:M3` |
| F9 | `createMember` / `createContact` naming a `user` are BadRequest (`.0a`) at the route | `created-contact-binds-no-user` |
| F10 | `ensureMember` sees a binding held by another contact's document (`ensureMember.7`) | `binding-is-unique` (c) |
| F11 | `setRoles` / `editContact` re-creating a brief take the grantor check (`.8`), and only for an `active` document | `contact-edit-cannot-restore-briefs` |
| D-delete-missing-doc | `deleteContact` refuses a missing cascade document up front (Other) | harness case `finding:D-delete-missing-doc` |
| R1 blocker | `setRoles` check 7b: the brief's effective role change takes check 4's rules | harness case `finding:R1-brief-role-delta` |
| R1 major 1 | an ending revokes through the contact the user's record names when it binds them (`namedContact`), otherwise only users no surviving brief binds (`revokedIn`, `boundOutside`) | harness case `finding:R1-ending-ownership` |
| R2 major 1 | `setStatus` check 3b covers every binding a restore activates: reactivated descendant and listed documents, and re-created briefs, against other briefs, other active documents and each other | harness case `finding:R2-restore-activations` |
| R2 major 2 | `ensureMember` check 7 skips the competition check only for a Space user's re-join; an internal pre-bound `createContact` checks briefs and active documents in its own transaction (Go only: the client route refuses a binding) | harness case `finding:R2-binding-boundary`; `TestMembershipFix_F9_InternalCreateBinding` |
| R1 major 2 | `ensureMember` check 7: an idempotent re-join (since review r2, only a Space user's) skips the competition check; only briefs and `active` documents compete (`bindsActively`); a re-created brief binds no user another contact's brief or active document binds (`briefFree`, `setStatus.3b`, `setRoles`/`editContact` `.8b`) | harness case `finding:R1-binding-competition` |

F8 (a role edit left `spaces[S].roles` of the user record behind) is fixed too: the
model and Go mirror the brief's roles there (AC `user-record-mirrors-roles`).

No longer expected to mismatch, because #204 (`4171d88`) fixed them on main: F2
(the own-contact rule for a drifted contact), F5 (the membership gate on
`deleteContact` and `setStatus`), F6 (descendant briefs) and departure notices
(formerly key `D-notices`), including those of the role edit gated by
`setRoles` check 6a (AC `role-edit-ending-membership-gated`, implemented on
main). A mismatch on any of these is a regression or a model error, not an
expected divergence.

Not expected to mismatch under `Policy.today`: F1 (a contributor minting owners
is today's `ownerFlagBy = manager`), F12 (any Space user adding `member` is today's `memberLabelBy`). Under a
non-default policy every scenario that reaches that branch is expected to differ
from main, which implements today's values only.

Model finding M3 (a non-holder contact's ending left its user a Space user with
no brief) was the Feature's own text; the Feature, the model and production now
gate and revoke such a contact, so REQ `projections-consistent` holds.
