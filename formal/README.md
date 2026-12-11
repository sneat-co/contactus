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
"Known divergences on origin/main"; those are the expected mismatches below.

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
| `lastOwnerMayStepDown` | `true`, `false` | `true` |
| `contributorManages` | `true`, `false` | `true` |
| `ownerFlagBy` | `"manager"`, `"grantorNotSelf"` | `"manager"` |
| `actOnHigherRank` | `true`, `false` | `true` |
| `endingByStatusOrDelete` | `"refuse"`, `"revokeAccess"` | `"revokeAccess"` (see finding M2: the Feature gives no intended today value) |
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
  the `endingByStatusOrDelete` / never-empty / last-owner checks, and for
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

The model is the Feature's intended semantics. On these cases the differential
test is expected to differ from `origin/main` (`8048b08`, which includes #204);
mark them by key. This list follows the Feature's "Known divergences on
origin/main" table.

| key | where the model and origin/main differ | AC |
|---|---|---|
| F13 | a self-join (by a user who is not yet a Space user) onto a contact whose document or brief carries an authority-conferring role, or by a user whose `spaces[S].roles` carries one: the model refuses (Forbidden, `ensureMember.5a`); main binds the user, keeps the contact's roles and adds `member`, so the user gains them (with `contributor`, a membership manager) | `self-join-acquires-no-authority` |
| F13-order | the check-order consequence of F13: a self-join that F13's check 5a covers and that main refuses anyway at its own binding check (for example a contact already bound to another user). The model refuses first (Forbidden, `ensureMember.5a`); main has no check 5a and refuses at check 7 (BadRequest), changing nothing. Counted apart from F13, which counts only the joins main allows | — (random runs; harness case `finding:F13-order`) |
| F14 | `setStatus` with an unknown status: the model refuses at the request (BadRequest, `setStatus.1`); main's request validation checks only that the status is non-blank, so main answers Unauthorized for an outsider (check 0) and Other for a Space user (record validation on write), changing nothing | — (harness case `finding:F14`; the random generator sends known statuses only) |
| F3 | `setStatus(active)` re-creating a brief with authority roles for a caller without a grantor role: the model refuses (`setStatus.3`); main re-creates it | `contact-edit-cannot-restore-briefs` |
| F4 | `deleteContact` / `setStatus` archived/deleted of a membership holder: the model refuses (`refuse`) or ends the user's access (`revokeAccess`); main removes the brief and keeps the access, so it mismatches under **both** values | `membership-ending-keeps-projections` |
| F9 | `createMember` / `createContact` naming a `user`: the model refuses (BadRequest, `.0a`); main binds that user | `created-contact-binds-no-user` |
| F10 | `ensureMember` binding a user whose old document still binds them: the model refuses (`ensureMember.7`); main looks only at briefs and binds a second contact | `binding-is-unique` (c) |
| F11 | `setRoles` / `editContact` re-creating an absent brief: the model applies the grantor check (`.8`) and creates no brief for a non-`active` document; main re-creates it without the check, whatever the status | `contact-edit-cannot-restore-briefs` |
| D-delete-missing-doc | `deleteContact` with a missing cascade document: both answer `Other`; main fails at the write, the model up front. No mismatch in class or state | — |

No longer expected to mismatch, because #204 (`4171d88`) fixed them on main: F2
(the own-contact rule for a drifted contact), F5 (the membership gate on
`deleteContact` and `setStatus`), F6 (descendant briefs) and departure notices
(formerly key `D-notices`), including those of the role edit gated by
`setRoles` check 6a (AC `role-edit-ending-membership-gated`, implemented on
main). A mismatch on any of these is a regression or a model error, not an
expected divergence.

Not expected to mismatch under `Policy.today`: F1 (a contributor minting owners
is today's `ownerFlagBy = manager`), F8 (core-modules' records, outside this
model), F12 (any Space user adding `member` is today's `memberLabelBy`). Under a
non-default policy every scenario that reaches that branch is expected to differ
from main, which implements today's values only.

Model findings M3 (a non-holder contact's ending leaves its user a Space user
with no brief) is the Feature's own text, so main may agree with the model there;
where it does, both break REQ `projections-consistent`.
