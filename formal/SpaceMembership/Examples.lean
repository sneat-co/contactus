import SpaceMembership.Fixture

/-!
# Space membership: acceptance criteria as executable checks

Every AC of `spec/features/space-membership/README.md` with concrete users and
numbers, evaluated by `#guard` when this file compiles: under `Policy.today`,
and under each non-default policy value the AC names. A false `#guard` fails the
build. There are no theorems here (pilot part 1).

`refusal p s u op` is `some (class, check)` for a refused operation, `none` when
allowed; a refused operation changes nothing by construction (`exec`).
-/

namespace SpaceMembership

/-! ## Helpers and AC-specific fixtures -/

def today : Policy := Policy.today
def refuseEnding : Policy := { endingByStatusOrDelete := .refuse }
def revokeEnding : Policy := { endingByStatusOrDelete := .revokeAccess }

def docOf (s : State) (c : ContactID) : Option Doc := s.doc? c
def briefOf (s : State) (c : ContactID) : Option Brief := s.brief? c
def docRoles (s : State) (c : ContactID) : List Role := ((s.doc? c).map (·.roles)).getD []
def briefRoles (s : State) (c : ContactID) : List Role := ((s.brief? c).map (·.roles)).getD []
def docUser (s : State) (c : ContactID) : Option UserID := (s.doc? c).bind (·.user)
def docStatus (s : State) (c : ContactID) : Option Status := (s.doc? c).map (·.status)

def allowed (p : Policy) (s : State) (u : UserID) (op : Op) : Bool := (refusal p s u op).isNone

/-- Fixture with C's `defaultSpace = S`. -/
def fxC : State :=
  { fixture with userRecords := put fixture.userRecords "C" { fixtureRecord "C" with defaultSpace := some "S" } }

/-- The state of AC `manager-removes-member`, written out. -/
def removedC : State :=
  { fxC with
    spaceUsers := ["A", "A2", "B", "E"]
    moduleUsers := ["A", "A2", "B", "E"]
    briefs := del fxC.briefs "cC"
    docs := put fxC.docs "cC" { user := some "C", roles := [] }
    userRecords := put fxC.userRecords "C" {} }

/-- The state of AC `manager-grants-access`, written out. -/
def grantedD : State :=
  { fixture with
    spaceUsers := ["A", "A2", "B", "E", "C", "D"]
    moduleUsers := ["A", "A2", "B", "E", "C", "D"]
    briefs := put fixture.briefs "cK" { user := some "D", roles := ["member"] }
    docs := put fixture.docs "cK" { user := some "D", roles := ["member"] }
    userRecords := put fixture.userRecords "D"
      { spaceIDs := ["S"], spaces := [("S", { contactID := "cK", roles := ["member"] })] } }

/-- `serverAssigned = {seat}` and `cS`: `active` document carrying `seat`, no brief. -/
def fxSeat : State :=
  { fixture with serverAssigned := ["seat"]
                 docs := fixture.docs ++ [("cS", { roles := ["seat"] })] }

/-- `cX`: document binds C, brief binds B (drifted), roles `[member]`. -/
def fxDrift : State :=
  { fixture with docs := fixture.docs ++ [("cX", { user := some "C", roles := ["member"] })]
                 briefs := fixture.briefs ++ [("cX", { user := some "B", roles := ["member"] })] }

/-- A Space whose only user is A, bound by `cA`. -/
def lonely : State :=
  { space := "S", spaceUsers := ["A"], moduleUsers := ["A"]
    briefs := [("cA", { user := some "A", roles := ["member", "owner"] })]
    docs := [("cA", { user := some "A", roles := ["member", "owner"] })]
    userRecords := [("A", { spaceIDs := ["S"], spaces := [("S", { contactID := "cA", roles := ["member", "owner"] })] })] }

/-- `cP` (bound to no user, `[member]`) whose child is `cK`. -/
def fxParent : State :=
  { fixture with docs := fixture.docs ++ [("cP", { roles := ["member"], children := ["cK"] })]
                 briefs := fixture.briefs ++ [("cP", { roles := ["member"] })] }

/-- After A2 removed `cA`, plus `cZ`: unbound, `[member]`, `archived`, no brief. -/
def fxRestore : State :=
  let s := exec today fixture "A2" (.removeMember "cA")
  { s with docs := s.docs ++ [("cZ", { roles := ["member"], status := .archived })] }

/-- One registered extension `x`. -/
def fxExt : State := { fixture with extensions := ["x"] }
def noticeC : Notice := { extension := "x", space := "S", contact := "cC", user := "C" }

/-- The four non-default values of AC `non-default-policy-branches`. -/
def nonDefault : Policy :=
  { lastOwnerMayStepDown := false, ownerFlagBy := .grantorNotSelf
    actOnHigherRank := false, memberLabelBy := .managerOrSelf }

/-- That AC's starting state: A2 stepped down, C archived `cC`. -/
def fxNonDefault : State :=
  execAll nonDefault fixture [("A2", .setRoles "cA2" [] ["owner"]), ("C", .archiveContact "cC")]

/-! ## The fixture itself satisfies REQ `projections-consistent` -/

#guard consistent fixture
#guard consistent fxC && consistent fxSeat && consistent fxParent && consistent fxExt && consistent lonely
#guard !consistent fxDrift   -- drifted by construction (item 4)

/-! ## AC outsider-refused -/

#guard refusal today fixture "D" (.createMember [] none none) == some (.unauthorized, "createMember.0")
#guard refusal today fixture "D" (.ensureMember "cK" (some "D") false "manager") == some (.unauthorized, "ensureMember.0")
#guard refusal today fixture "D" (.setRoles "cC" ["adult"] []) == some (.unauthorized, "setRoles.0")
#guard refusal today fixture "D" (.removeMember "cC") == some (.unauthorized, "removeMember.0")
#guard refusal today fixture "D" (.archiveContact "cC") == some (.unauthorized, "archiveContact.0")
#guard refusal today fixture "D" (.setStatus ["cC"] "archived") == some (.unauthorized, "setStatus.0")
#guard refusal today fixture "D" (.deleteContact "cC") == some (.unauthorized, "deleteContact.0")
-- request checks run before check 0
#guard refusal today fixture "D" (.setRoles "cC" [] []) == some (.badRequest, "setRoles.1")

/-! ## AC manager-table -/

#guard ["A", "A2", "B"].all (isManager today fixture)
#guard !isManager today fixture "C"
#guard isManager today fixture "E"
#guard !isManager { contributorManages := false } fixture "E"
#guard !isManager today fixture "D"

/-! ## AC member-creates-unbound-member -/

#guard (step today fixture "C" (.createMember ["child"] none none)).toOption.map (·.newContact) == some (some "cN")
#guard docOf (exec today fixture "C" (.createMember ["child"] none none)) "cN" ==
  some { user := none, roles := ["child", "member"], status := .active, children := [] }
#guard briefOf (exec today fixture "C" (.createMember ["child"] none none)) "cN" ==
  some { user := none, roles := ["child", "member"] }
#guard (exec today fixture "C" (.createMember ["child"] none none)).spaceUsers == fixture.spaceUsers
#guard (exec today fixture "C" (.createMember ["child"] none none)).moduleUsers == fixture.moduleUsers
#guard (exec today fixture "C" (.createMember ["child"] none none)).userRecords == fixture.userRecords
#guard consistent (exec today fixture "C" (.createMember ["child"] none none))

/-! ## AC brief-without-member-cannot-create -/

#guard docRoles (exec today fixture "A" (.archiveContact "cA")) "cA" == ["contributor", "creator", "owner"]
#guard (exec today fixture "A" (.archiveContact "cA")).isSpaceUser "A"
#guard refusal today (exec today fixture "A" (.archiveContact "cA")) "A" (.createMember ["child"] none none) ==
  some (.other, "createMember.1")

/-! ## AC created-contact-binds-no-user -/

#guard refusal today fixture "C" (.createMember [] (some "A") none) == some (.badRequest, "createMember.0a")
#guard refusal today fixture "C" (.createMember [] (some "D") none) == some (.badRequest, "createMember.0a")

/-! ## AC member-cannot-create-authority-contact -/

#guard refusal today fixture "C" (.createMember ["owner"] none none) == some (.forbidden, "createMember.3")
#guard refusal today fixture "E" (.createMember ["contributor"] none none) == some (.forbidden, "createMember.3")
-- a grantor may; under actOnHigherRank = false only up to the grantor's rank
#guard allowed today fixture "B" (.createContact ["owner"] none none)
#guard refusal { actOnHigherRank := false } fixture "B" (.createContact ["owner"] none none) == some (.forbidden, "createContact.3")
#guard allowed { actOnHigherRank := false } fixture "B" (.createContact ["admin"] none none)

/-! ## AC manager-grants-access -/

#guard exec today fixture "B" (.ensureMember "cK" (some "D") false "manager") == grantedD
#guard exec today grantedD "B" (.ensureMember "cK" (some "D") false "manager") == grantedD
#guard allowed today grantedD "B" (.ensureMember "cK" (some "D") false "manager")
#guard consistent grantedD

/-! ## AC non-manager-cannot-grant-access -/

#guard refusal today fixture "C" (.ensureMember "cK" (some "D") false "manager") == some (.forbidden, "ensureMember.4")

/-! ## AC self-join-binds-only-the-caller -/

#guard exec today fixture "D" (.ensureMember "cK" (some "D") false "self_join") == grantedD
#guard refusal today fixture "D" (.ensureMember "cK" (some "C") false "self_join") == some (.forbidden, "ensureMember.2")
#guard refusal today fixture "D" (.ensureMember "cK" (some "D") true "self_join") == some (.badRequest, "ensureMember.1")

/-! ## AC binding-is-unique -/

#guard refusal today fixture "B" (.ensureMember "cK" (some "C") false "manager") == some (.badRequest, "ensureMember.7")
#guard refusal today fixture "B" (.ensureMember "cC" (some "D") false "manager") == some (.badRequest, "ensureMember.7")
#guard docUser (exec today fixture "A2" (.removeMember "cA")) "cA" == some "A"
#guard refusal today (exec today fixture "A2" (.removeMember "cA")) "A2" (.ensureMember "cK" (some "A") false "manager") ==
  some (.badRequest, "ensureMember.7")

/-! ## AC grantor-grants-authority-roles -/

#guard docRoles (exec today fixture "A" (.setRoles "cC" ["owner"] [])) "cC" == ["member", "owner"]
#guard briefRoles (exec today fixture "A" (.setRoles "cC" ["owner"] [])) "cC" == ["member", "owner"]
#guard docRoles (exec today fixture "B" (.setRoles "cC" ["admin"] [])) "cC" == ["admin", "member"]
#guard briefRoles (exec today fixture "B" (.setRoles "cC" ["admin"] [])) "cC" == ["admin", "member"]
#guard refusal today fixture "E" (.setRoles "cC" ["owner"] []) == some (.forbidden, "setRoles.4")
#guard refusal today fixture "C" (.setRoles "cK" ["contributor"] []) == some (.forbidden, "setRoles.4")
-- actOnHigherRank = false: admin B may not grant owner
#guard refusal { actOnHigherRank := false } fixture "B" (.setRoles "cC" ["owner"] []) == some (.forbidden, "setRoles.4")

/-! ## AC no-self-elevation -/

#guard refusal today fixture "A" (.setRoles "cA" ["admin"] []) == some (.forbidden, "setRoles.4")
#guard refusal today fixture "B" (.setRoles "cB" ["owner"] []) == some (.forbidden, "setRoles.4")
#guard refusal today fixture "A" (.setRoles "cA" ["owner"] []) == some (.forbidden, "setRoles.4")

/-! ## AC grantor-revokes-authority-roles -/

#guard docRoles (exec today fixture "A2" (.setRoles "cA" [] ["owner"])) "cA" == ["contributor", "creator", "member"]
#guard briefRoles (exec today fixture "A2" (.setRoles "cA" [] ["owner"])) "cA" == ["contributor", "creator", "member"]
#guard docRoles (exec today fixture "A" (.setRoles "cA" [] ["owner"])) "cA" == ["contributor", "creator", "member"]
#guard briefRoles (exec today fixture "A" (.setRoles "cA" [] ["owner"])) "cA" == ["contributor", "creator", "member"]
#guard refusal today fixture "C" (.setRoles "cE" [] ["contributor"]) == some (.forbidden, "setRoles.4")
-- lastOwnerMayStepDown = false: A may step down while A2 remains an owner
#guard allowed { lastOwnerMayStepDown := false } fixture "A" (.setRoles "cA" [] ["owner"])

/-! ## AC role-edit-request-validated -/

#guard refusal today fixture "B" (.setRoles "cC" [] ["member"]) == some (.badRequest, "setRoles.1")
#guard refusal today fixture "B" (.setRoles "cC" [] []) == some (.badRequest, "setRoles.1")
#guard refusal today fixture "B" (.setRoles "cC" ["adult"] ["adult"]) == some (.badRequest, "setRoles.1")

/-! ## AC server-assigned-roles-refused -/

#guard refusal today fxSeat "A" (.setRoles "cC" ["seat"] []) == some (.forbidden, "setRoles.3")
#guard refusal today fxSeat "A" (.setRoles "cS" [] ["seat"]) == some (.forbidden, "setRoles.3")
#guard refusal today fxSeat "A" (.setRoles "cS" ["adult"] []) == some (.forbidden, "setRoles.8")
#guard refusal today fxSeat "A" (.setStatus ["cS"] "active") == some (.forbidden, "setStatus.3")

/-! ## AC manager-removes-member -/

#guard exec today fxC "B" (.removeMember "cC") == removedC
#guard consistent removedC
-- removeUnbindsDocument = true: the document also loses its user and other roles
#guard docOf (exec { removeUnbindsDocument := true } fxC "B" (.removeMember "cC")) "cC" ==
  some { user := none, roles := [], status := .active, children := [] }
#guard docUser (exec { removeUnbindsDocument := true } fixture "A2" (.removeMember "cA")) "cA" == none
#guard docRoles (exec { removeUnbindsDocument := true } fixture "A2" (.removeMember "cA")) "cA" == []

/-! ## AC ordinary-member-cannot-remove-others -/

#guard refusal today fixture "C" (.removeMember "cB") == some (.forbidden, "removeMember.1")
#guard refusal today fixture "C" (.removeMember "cK") == some (.forbidden, "removeMember.1")

/-! ## AC member-leaves -/

#guard exec today fxC "C" (.removeMember "cC") == removedC
#guard refusal today removedC "C" (.removeMember "cC") == some (.unauthorized, "removeMember.0")
#guard allowed today removedC "B" (.removeMember "cC")
#guard exec today removedC "B" (.removeMember "cC") == removedC

/-! ## AC drifted-contact-is-not-self -/

#guard refusal today fxDrift "C" (.removeMember "cX") == some (.forbidden, "removeMember.1")
#guard refusal today fxDrift "C" (.archiveContact "cX") == some (.forbidden, "archiveContact.1")

/-! ## AC last-user-cannot-leave -/

#guard refusal today lonely "A" (.removeMember "cA") == some (.badRequest, "removeMember.2")

/-! ## AC archive-keeps-access -/

def archivedC : State :=
  { fixture with docs := put fixture.docs "cC" { user := some "C", roles := [] }
                 briefs := put fixture.briefs "cC" { user := some "C", roles := [] } }

#guard exec today fixture "C" (.archiveContact "cC") == archivedC
#guard exec today fixture "B" (.archiveContact "cC") == archivedC
#guard refusal today fixture "C" (.archiveContact "cB") == some (.forbidden, "archiveContact.1")
#guard consistent archivedC

/-! ## AC membership-ending-delete-and-status-gated (both endings) -/

#guard [refuseEnding, revokeEnding].all fun p =>
  refusal p fixture "C" (.deleteContact "cB") == some (.forbidden, "deleteContact.3a") &&
  refusal p fixture "C" (.setStatus ["cB"] "archived") == some (.forbidden, "setStatus.4")
-- the other three pass the gate: allowed under revokeAccess, refused after the gate under refuse
#guard allowed revokeEnding fixture "B" (.deleteContact "cC")
#guard allowed revokeEnding fixture "C" (.deleteContact "cC")
#guard refusal refuseEnding fixture "B" (.deleteContact "cC") == some (.badRequest, "deleteContact.3b")
#guard refusal refuseEnding fixture "C" (.deleteContact "cC") == some (.badRequest, "deleteContact.3b")
#guard [refuseEnding, revokeEnding].all fun p =>
  let s := exec p fixture "C" (.deleteContact "cK")
  allowed p fixture "C" (.deleteContact "cK") && docStatus s "cK" == some .deleted &&
    briefOf s "cK" == none && consistent s

/-! ## AC membership-ending-keeps-projections -/

#guard refusal refuseEnding fixture "B" (.deleteContact "cC") == some (.badRequest, "deleteContact.3b")
#guard refusal refuseEnding fixture "B" (.setStatus ["cC"] "archived") == some (.badRequest, "setStatus.5")
#guard
  let s := exec revokeEnding fixture "B" (.deleteContact "cC")
  docStatus s "cC" == some .deleted && briefOf s "cC" == none &&
    s.spaceUsers == ["A", "A2", "B", "E"] && s.moduleUsers == ["A", "A2", "B", "E"] &&
    s.record? "C" == some {} && consistent s
#guard
  let s := exec revokeEnding fixture "B" (.setStatus ["cC"] "archived")
  docStatus s "cC" == some .archived && briefOf s "cC" == none &&
    s.spaceUsers == ["A", "A2", "B", "E"] && s.moduleUsers == ["A", "A2", "B", "E"] &&
    s.record? "C" == some {} && consistent s

/-! ## AC delete-removes-descendant-briefs (both endings) -/

#guard [refuseEnding, revokeEnding].all fun p =>
  let s := exec p fxParent "B" (.deleteContact "cP")
  docStatus s "cP" == some .deleted && docStatus s "cK" == some .deleted &&
    briefOf s "cP" == none && briefOf s "cK" == none && consistent s

/-! ## AC contact-edit-cannot-restore-briefs -/

#guard docOf fxRestore "cA" == some { user := some "A", roles := ["contributor", "creator", "owner"] }
#guard briefOf fxRestore "cA" == none && !fxRestore.isSpaceUser "A"
#guard refusal today fxRestore "C" (.setStatus ["cA"] "active") == some (.forbidden, "setStatus.3")
#guard refusal today fxRestore "C" (.setRoles "cA" ["adult"] []) == some (.forbidden, "setRoles.8")
#guard refusal today fxRestore "C" (.editContact "cA") == some (.forbidden, "editContact.8")
#guard
  let s := exec today fxRestore "B" (.setRoles "cZ" ["adult"] [])
  docRoles s "cZ" == ["adult", "member"] && briefOf s "cZ" == none
-- a grantor may restore it (Open Question 6): the brief binds A, who is not a Space user
#guard briefOf (exec today fxRestore "A2" (.setStatus ["cA"] "active")) "cA" ==
  some { user := some "A", roles := ["contributor", "creator", "owner"] }

/-! ## AC departure-notified-once-committed -/

#guard (exec today fxExt "B" (.removeMember "cC")).notices == [noticeC]
-- a write that does not commit (here: refused) adds nothing
#guard (exec today fxExt "C" (.removeMember "cB")).notices == []
#guard (exec today fxExt "C" (.archiveContact "cC")).notices == [noticeC]
#guard (execAll today fxExt [("C", .archiveContact "cC"), ("B", .removeMember "cC")]).notices == [noticeC, noticeC]
-- setStatus / deleteContact endings notify too (revokeAccess)
#guard (exec revokeEnding fxExt "B" (.deleteContact "cC")).notices == [noticeC]
#guard (exec revokeEnding fxExt "B" (.setStatus ["cC"] "archived")).notices == [noticeC]
-- no extension registered: no notices
#guard (exec today fixture "B" (.removeMember "cC")).notices == []

/-! ## AC non-default-policy-branches -/

#guard docRoles fxNonDefault "cA2" == ["member"] && docRoles fxNonDefault "cC" == []
#guard owners fxNonDefault == ["A"]
-- (a) last owner
#guard refusal nonDefault fxNonDefault "A" (.removeMember "cA") == some (.badRequest, "removeMember.3")
-- (b) rank check before last-owner check
#guard refusal nonDefault fxNonDefault "B" (.setRoles "cA" [] ["owner"]) == some (.forbidden, "setRoles.4")
-- (c) E holds no grantor role
#guard refusal nonDefault fxNonDefault "E" (.ensureMember "cK" (some "D") true "manager") == some (.forbidden, "ensureMember.5")
-- (d) bound to the caller
#guard refusal nonDefault fxNonDefault "A" (.ensureMember "cA" (some "A") true "manager") == some (.forbidden, "ensureMember.5")
-- (e) cA2 ranks below admin
#guard allowed nonDefault fxNonDefault "B" (.removeMember "cA2")
#guard !(exec nonDefault fxNonDefault "B" (.removeMember "cA2")).isSpaceUser "A2"
-- (f) C's own contact
#guard docRoles (exec nonDefault fxNonDefault "C" (.setRoles "cC" ["member"] [])) "cC" == ["member"]
#guard briefRoles (exec nonDefault fxNonDefault "C" (.setRoles "cC" ["member"] [])) "cC" == ["member"]
-- (g) E is a manager
#guard allowed nonDefault fxNonDefault "E" (.setRoles "cC" ["member"] [])
-- (h) the check reads the request
#guard refusal nonDefault fxNonDefault "C" (.setRoles "cB" ["member"] []) == some (.forbidden, "setRoles.5")
-- the last owner may not step down by role edit either
#guard refusal nonDefault fxNonDefault "A" (.setRoles "cA" [] ["owner"]) == some (.badRequest, "setRoles.6")

-- The same calls under today's values, for contrast (each branch is live).
#guard allowed today fxNonDefault "A" (.removeMember "cA")
#guard allowed today fxNonDefault "B" (.setRoles "cA" [] ["owner"])
#guard allowed today fxNonDefault "E" (.ensureMember "cK" (some "D") true "manager")
#guard allowed today fxNonDefault "A" (.ensureMember "cA" (some "A") true "manager")
#guard allowed today fxNonDefault "C" (.setRoles "cB" ["member"] [])
#guard allowed today fxNonDefault "A" (.setRoles "cA" [] ["owner"])
-- contributorManages = false: E is no longer a manager
#guard refusal { contributorManages := false } fixture "E" (.removeMember "cC") == some (.forbidden, "removeMember.1")
#guard allowed today fixture "E" (.removeMember "cC")
-- actOnHigherRank = false: contributor E may not remove an owner
#guard refusal { actOnHigherRank := false } fixture "E" (.removeMember "cA") == some (.forbidden, "removeMember.1")
#guard allowed today fixture "E" (.removeMember "cA")

/-! ## Model findings, as executable witnesses (see formal/PILOT.md)

M3: under the Feature's text, `setStatus` and `deleteContact` gate and revoke
only for membership holders. Once a contact has lost `member` (archiveContact),
any Space user can delete it: its brief goes, its user keeps access, and REQ
`projections-consistent` item 3 fails. It also bypasses the last-owner rule. -/

#guard
  let s := execAll today fixture [("A", .archiveContact "cA"), ("C", .deleteContact "cA")]
  allowed today (exec today fixture "A" (.archiveContact "cA")) "C" (.deleteContact "cA") &&
    s.isSpaceUser "A" && briefOf s "cA" == none && !consistent s
#guard
  let p : Policy := { lastOwnerMayStepDown := false }
  let s0 := execAll p fixture [("A2", .setRoles "cA2" [] ["owner"]), ("A", .archiveContact "cA")]
  let s := exec p s0 "C" (.deleteContact "cA")
  owners s0 == ["A"] && allowed p s0 "C" (.deleteContact "cA") && owners s == [] && !s.spaceUsers.isEmpty

-- M5: revokeAccess ends access only; the archived document keeps `member`.
#guard docRoles (exec revokeEnding fixture "B" (.setStatus ["cC"] "archived")) "cC" == ["member"]
-- M7: in a Space that already has no owner, lastOwnerMayStepDown = false blocks nothing.
#guard
  let s0 := execAll today fixture [("A2", .setRoles "cA" [] ["owner"]), ("A", .setRoles "cA2" [] ["owner"])]
  owners s0 == [] && allowed { lastOwnerMayStepDown := false } s0 "B" (.removeMember "cC")
-- M9: removeUnbindsDocument applies only when the brief binds a user.
#guard docRoles (execAll { removeUnbindsDocument := true } fixture
  [("B", .setRoles "cK" ["adult"] []), ("B", .removeMember "cK")]) "cK" == ["adult"]

end SpaceMembership
