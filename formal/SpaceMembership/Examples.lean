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

/-- The non-default values of AC `non-default-policy-branches`. -/
def nonDefault : Policy :=
  { ownerFlagBy := .grantorNotSelf, actOnHigherRank := false, memberLabelBy := .managerOrSelf }

/-- The rules before the founder's decisions of 2026-12-26. -/
def unprotected : Policy := { lastOwnerMayStepDown := true, contributorEndsGrantors := true }

/-- Contact `c` without `member`, still binding `u`, who has access.
`archiveContact` made this state until 2026-12-26; no operation makes it now. -/
def withoutMember (s : State) (c : ContactID) (u : UserID) (roles : List Role) : State :=
  { s with docs := put s.docs c { user := some u, roles := roles }
           briefs := put s.briefs c { user := some u, roles := roles } }

def fxWithoutMemberA : State := withoutMember fixture "cA" "A" ["contributor", "creator", "owner"]

/-- That AC's starting state: A2 stepped down, `cC` without `member`. -/
def fxNonDefault : State :=
  withoutMember (exec nonDefault fixture "A2" (.setRoles "cA2" [] ["owner"])) "cC" "C" []

/-! ## The fixture itself satisfies REQ `projections-consistent` -/

#guard consistent fixture
#guard consistent fxC && consistent fxSeat && consistent fxParent && consistent fxExt && consistent lonely
#guard consistent fxWithoutMemberA && consistent fxNonDefault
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

#guard fxWithoutMemberA.isSpaceUser "A"
#guard refusal today fxWithoutMemberA "A" (.createMember ["child"] none none) ==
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
#guard allowed today fixture "A" (.setRoles "cA" [] ["owner"])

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
#guard refusal today lonely "A" (.archiveContact "cA") == some (.badRequest, "archiveContact.2")

/-! ## AC archive-ends-access -/

-- the state after `removeMember(cC)`: access gone, brief gone, document `active`
#guard exec today fixture "C" (.archiveContact "cC") == exec today fixture "C" (.removeMember "cC")
#guard exec today fixture "B" (.archiveContact "cC") == exec today fixture "B" (.removeMember "cC")
#guard !(exec today fixture "B" (.archiveContact "cC")).isSpaceUser "C"
#guard consistent (exec today fixture "B" (.archiveContact "cC"))
#guard refusal today fixture "C" (.archiveContact "cB") == some (.forbidden, "archiveContact.1")
#guard refusal refuseEnding fixture "B" (.archiveContact "cC") == some (.badRequest, "archiveContact.2")
-- restoring the contact gives no access; adding the person again does
#guard [Op.archiveContact "cC", .setStatus ["cC"] "archived"].all fun ending =>
  let s := execAll today fixture [("B", ending), ("B", .setStatus ["cC"] "active")]
  (briefOf s "cC").isSome && !s.isSpaceUser "C" &&
    (exec today s "B" (.ensureMember "cC" (some "C") false "manager")).isSpaceUser "C"
-- a contact of no user loses only `member`
#guard
  let s := exec today fixture "B" (.archiveContact "cK")
  briefOf s "cK" == some {} && docRoles s "cK" == [] && s.spaceUsers == fixture.spaceUsers &&
    s.moduleUsers == fixture.moduleUsers && s.userRecords == fixture.userRecords
-- a contact without `member` that binds a Space user: archiving ends the access
#guard !(exec today fxWithoutMemberA "B" (.archiveContact "cA")).isSpaceUser "A"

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
-- the user already left with the first ending, so the second adds nothing
#guard (execAll today fxExt [("C", .archiveContact "cC"), ("B", .removeMember "cC")]).notices == [noticeC]
-- a contact without `member` that still binds a Space user: C leaves `spaceUsers`
#guard (exec today (withoutMember fxExt "cC" "C" []) "B" (.removeMember "cC")).notices == [noticeC]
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
#guard refusal nonDefault fxNonDefault "A" (.setRoles "cA" [] ["owner"]) == some (.badRequest, "setRoles.7c")

-- The same calls under today's values, for contrast (each branch is live).
#guard refusal today fxNonDefault "B" (.setRoles "cA" [] ["owner"]) == some (.badRequest, "setRoles.7c")
#guard allowed today fxNonDefault "E" (.ensureMember "cK" (some "D") true "manager")
#guard allowed today fxNonDefault "A" (.ensureMember "cA" (some "A") true "manager")
#guard allowed today fxNonDefault "C" (.setRoles "cB" ["member"] [])
-- contributorManages = false: E is no longer a manager
#guard refusal { contributorManages := false } fixture "E" (.removeMember "cC") == some (.forbidden, "removeMember.1")
#guard allowed today fixture "E" (.removeMember "cC")
-- actOnHigherRank = false: contributor E may not remove an owner
#guard refusal { unprotected with actOnHigherRank := false } fixture "E" (.removeMember "cA") == some (.forbidden, "removeMember.1")

/-! ## AC contributor-cannot-end-grantors -/

def endings (c : ContactID) : List Op :=
  [.removeMember c, .archiveContact c, .setStatus [c] "archived", .setStatus [c] "deleted", .deleteContact c]

#guard ["cA", "cA2", "cB"].all fun c => (endings c).all fun op =>
  ((refusal today fixture "E" op).map (·.1)) == some .forbidden && allowed unprotected fixture "E" op
-- grantors keep their authority over each other; E still ends ordinary members and leaves
#guard (endings "cA").all (allowed today fixture "B")
#guard (endings "cC").all (allowed today fixture "E")
#guard (endings "cE").all (allowed today fixture "E")
-- the role counts on the document or the brief alone, and without a bound user
def fxGrantorContact (doc brief : List Role) : State :=
  { fixture with docs := fixture.docs ++ [("cG", { roles := doc })]
                 briefs := fixture.briefs ++ [("cG", { roles := brief })] }
#guard [(["creator"], []), ([], ["admin"]), (["owner"], ["owner"])].all fun (d, b) =>
  (endings "cG").all fun op =>
    ["E", "C"].all (fun u => ((refusal today (fxGrantorContact d b) u op).map (·.1)) == some .forbidden) &&
      allowed today (fxGrantorContact d b) "B" op

/-! ## AC last-owner-stays -/

/-- A2 stepped down: A is the only owner. -/
def fxOneOwner : State := exec today fixture "A2" (.setRoles "cA2" [] ["owner"])

#guard owners fxOneOwner == ["A"]
#guard (endings "cA" ++ [Op.setRoles "cA" [] ["owner"]]).all fun op => ["A", "B"].all fun u =>
  ((refusal today fxOneOwner u op).map (·.1)) == some .badRequest && allowed unprotected fxOneOwner u op
-- after someone else is made an owner, A may leave
#guard allowed today (exec today fxOneOwner "A" (.setRoles "cC" ["owner"] [])) "A" (.removeMember "cA")
-- both owners in one call, or in one cascade
#guard refusal today fixture "B" (.setStatus ["cA", "cA2"] "archived") == some (.badRequest, "setStatus.5")
#guard refusal today { fixture with docs := fixture.docs ++ [("cP", { children := ["cA", "cA2"] })] }
  "B" (.deleteContact "cP") == some (.badRequest, "deleteContact.3b")
-- a copy of the document's roles that would strip `owner` from the last owner's brief
#guard refusal today { fxOneOwner with docs := put fxOneOwner.docs "cA" { user := some "A", roles := ["creator", "member"] } }
  "A2" (.setRoles "cA" ["adult"] []) == some (.forbidden, "setRoles.7b")
#guard refusal today { fxOneOwner with docs := put fxOneOwner.docs "cA" { user := some "A", roles := ["creator", "contributor", "member"] } }
  "B" (.setRoles "cA" ["adult"] []) == some (.badRequest, "setRoles.7c")
-- a duplicate brief that alone carries A's `owner`: ending it ends no access
#guard
  let s := { fxOneOwner with
    briefs := put fxOneOwner.briefs "cA" { user := some "A", roles := ["member"] } ++
      [("cDup", { user := some "A", roles := ["owner"] })]
    docs := fxOneOwner.docs ++ [("cDup", { user := some "A", roles := ["owner"] })] }
  refusal today s "B" (.deleteContact "cDup") == some (.badRequest, "deleteContact.3b")

/-! ## Model findings, as executable witnesses (see formal/PILOT.md)

M3 (resolved): `setStatus` and `deleteContact` used to gate and revoke only for
membership holders. Once a contact had lost `member` (archiveContact, before
2026-12-26), any Space
user could delete it: its brief went, its user kept access, and REQ
`projections-consistent` item 3 failed; it also bypassed the last-owner rule.
The Feature now gates and revokes for a contact whose brief binds a Space user
too (`endsAccess`, `revokedIn`). -/

#guard refusal today fxWithoutMemberA "C" (.deleteContact "cA") ==
  some (.forbidden, "deleteContact.3a")
#guard refusal today fxWithoutMemberA "C" (.setStatus ["cA"] "archived") ==
  some (.forbidden, "setStatus.4")
#guard
  let s := exec today fxWithoutMemberA "B" (.deleteContact "cA")
  allowed today fxWithoutMemberA "B" (.deleteContact "cA") &&
    !s.isSpaceUser "A" && briefOf s "cA" == none && consistent s
#guard
  let p := today
  let s0 := withoutMember (exec p fixture "A2" (.setRoles "cA2" [] ["owner"])) "cA" "A" ["contributor", "creator", "owner"]
  owners s0 == ["A"] && refusal p s0 "B" (.deleteContact "cA") == some (.badRequest, "deleteContact.3b") &&
    refusal p s0 "B" (.archiveContact "cA") == some (.badRequest, "archiveContact.2")
-- A stale duplicate (only its document binds the user) ends no access.
def fxDuplicateDoc : State :=
  { fixture with docs := fixture.docs ++ [("cDup", { user := some "C", roles := ["member"] })]
                 briefs := fixture.briefs ++ [("cDup", { roles := ["member"] })] }
#guard
  let s := exec today fxDuplicateDoc "B" (.deleteContact "cDup")
  allowed today fxDuplicateDoc "B" (.deleteContact "cDup") && s.isSpaceUser "C" && consistent s
#guard refusal today fxDuplicateDoc "E" (.deleteContact "cDup") == none
#guard refusal today fxDuplicateDoc "A2" (.setStatus ["cDup"] "deleted") == none

/-! Review r1 of PR #213 -/

-- setRoles 7b: the brief gets the document's whole role set; on a drifted
-- contact the effective change to the brief takes check 4's rules.
def fxDocAdminC : State :=
  { fixture with docs := put fixture.docs "cC" { user := some "C", roles := ["admin", "member"] } }
#guard refusal today fxDocAdminC "C" (.setRoles "cC" ["adult"] []) == some (.forbidden, "setRoles.7b")
#guard refusal today fxDocAdminC "E" (.setRoles "cC" ["adult"] []) == some (.forbidden, "setRoles.7b")
#guard briefRoles (exec today fxDocAdminC "B" (.setRoles "cC" ["adult"] [])) "cC" == ["admin", "adult", "member"]
-- Ending ownership: a stale duplicate whose brief binds C, while C's record
-- names cC, revokes nobody; a document-only binding the record names does.
def fxDupBoundC : State :=
  { fixture with docs := fixture.docs ++ [("cDup", { user := some "C", roles := ["member"] })]
                 briefs := fixture.briefs ++ [("cDup", { user := some "C", roles := ["member"] })] }
#guard
  let s := exec today fxDupBoundC "B" (.deleteContact "cDup")
  s.isSpaceUser "C" && s.notices.isEmpty && consistent s
#guard !(exec today fxDupBoundC "B" (.setStatus ["cC", "cDup"] "archived")).isSpaceUser "C"
def fxNoBriefC : State := { fixture with briefs := del fixture.briefs "cC" }
#guard !(exec today fxNoBriefC "E" (.setStatus ["cC"] "archived")).isSpaceUser "C"
-- Ending the contact C's record names revokes C even while a duplicate's
-- brief survives.
#guard
  let s := exec today fxDupBoundC "B" (.setStatus ["cC"] "archived")
  !s.isSpaceUser "C" && consistent s
-- Restoring an ended contact whose user was bound to another contact since is
-- refused (one binding per user).
#guard
  let s := execAll today fixture [("B", .setStatus ["cC"] "archived"),
                                  ("B", .ensureMember "cK" (some "C") false "manager")]
  s.isSpaceUser "C" && refusal today s "B" (.setStatus ["cC"] "active") == some (.badRequest, "setStatus.3b")
#guard
  let s := execAll today fixture [("B", .setStatus ["cC"] "archived"),
                                  ("B", .ensureMember "cK" (some "C") false "manager")]
  refusal today s "B" (.editContact "cC") == none
-- Restoring two brief-less contacts that bind one user in one call is refused.
#guard
  let s := execAll today fixture [("B", .setStatus ["cC"] "archived"),
                                  ("B", .ensureMember "cK" (some "C") false "manager"),
                                  ("B", .setStatus ["cK"] "archived")]
  consistent s && refusal today s "B" (.setStatus ["cC", "cK"] "active") == some (.badRequest, "setStatus.3b")
-- Review r2: a restore checks every binding it activates, descendants too.
def fxParentOfC : State :=
  { fixture with docs := fixture.docs ++ [("cP", { roles := ["member"], children := ["cC"] })]
                 briefs := fixture.briefs ++ [("cP", { roles := ["member"] })] }
#guard
  let s := execAll today fxParentOfC [("B", .setStatus ["cP"] "archived"),
                                      ("B", .ensureMember "cK" (some "C") false "manager")]
  refusal today s "B" (.setStatus ["cP"] "active") == some (.badRequest, "setStatus.3b")
-- Review r2: only a Space user's re-join skips the competition check.
def fxPreBoundD : State :=
  { fixture with docs := fixture.docs ++ [("cPre", { user := some "D", roles := ["member"] }),
                                          ("cOldD", { user := some "D", roles := ["member"] })]
                 briefs := fixture.briefs ++ [("cPre", { user := some "D", roles := ["member"] })] }
#guard refusal today fxPreBoundD "B" (.ensureMember "cPre" (some "D") false "manager") == some (.badRequest, "ensureMember.7")
-- Binding competition: an idempotent re-join ignores a stale duplicate; an
-- archived stale document binds nobody; an active one competes.
def fxDupDocC : State :=
  { fixture with docs := fixture.docs ++ [("cDupC", { user := some "C", roles := ["member"] })] }
#guard allowed today fxDupDocC "C" (.ensureMember "cC" (some "C") false "self_join")
def fxOldDocD (st : Status) : State :=
  { fixture with docs := fixture.docs ++ [("cOldD", { user := some "D", status := st })] }
#guard allowed today (fxOldDocD .archived) "B" (.ensureMember "cK" (some "D") false "manager")
#guard refusal today (fxOldDocD .active) "B" (.ensureMember "cK" (some "D") false "manager") == some (.badRequest, "ensureMember.7")

-- M5: revokeAccess ends access only; the archived document keeps `member`.
#guard docRoles (exec revokeEnding fixture "B" (.setStatus ["cC"] "archived")) "cC" == ["member"]
-- M7: in a Space that already has no owner, lastOwnerMayStepDown = false blocks nothing.
#guard
  let s0 := execAll unprotected fixture [("A2", .setRoles "cA" [] ["owner"]), ("A", .setRoles "cA2" [] ["owner"])]
  owners s0 == [] && allowed today s0 "B" (.removeMember "cC")
-- M9: removeUnbindsDocument applies only when the brief binds a user.
#guard docRoles (execAll { removeUnbindsDocument := true } fixture
  [("B", .setRoles "cK" ["adult"] []), ("B", .removeMember "cK")]) "cK" == ["adult"]

-- M1: the caller's brief. Via the record entry; else the smallest binding contact ID.
#guard callerBriefID? fxDrift "B" == some "cB"
def fxNoEntryB : State :=
  { fixture with briefs := ("cX", { user := some "B", roles := ["member"] }) :: fixture.briefs
                 userRecords := put fixture.userRecords "B" {} }
#guard callerBriefID? fxNoEntryB "B" == some "cB" && isGrantor fxNoEntryB "B"
-- M4: re-creating a brief with an authority role on the caller's own contact is
-- refused even for a grantor who passes the rank rule.
def fxOwnDoc : State := { fixture with docs := fixture.docs ++ [("cY", { user := some "A2", roles := ["owner"] })] }
#guard refusal today fxOwnDoc "A2" (.setRoles "cY" ["adult"] []) == some (.forbidden, "setRoles.8")
#guard refusal today fxOwnDoc "A2" (.setStatus ["cY"] "active") == some (.forbidden, "setStatus.3")
#guard refusal today fxOwnDoc "A2" (.editContact "cY") == some (.forbidden, "editContact.8")
-- A passes the grantor rule, but A2's brief cA2 already binds A2, so the
-- re-created brief is refused (one binding per user; review r1 of PR #213).
#guard refusal today fxOwnDoc "A" (.editContact "cY") == some (.badRequest, "editContact.8b")
def fxDocD : State := { fixture with docs := fixture.docs ++ [("cY", { user := some "D", roles := ["owner"] })] }
#guard allowed today fxDocD "A" (.editContact "cY")
-- M6: a contact's rank counts document and brief roles.
def fxRankDrift : State :=
  { fixture with docs := fixture.docs ++ [("cW", { roles := ["owner"] })]
                 briefs := fixture.briefs ++ [("cW", { roles := ["member"] })] }
#guard refusal { actOnHigherRank := false } fxRankDrift "B" (.removeMember "cW") == some (.forbidden, "removeMember.1")
-- M10: a descendant without a document: setStatus skips it, deleteContact refuses it.
def fxDangling : State :=
  { fixture with docs := fixture.docs ++ [("cP", { roles := [], children := ["cGhost"] })] }
#guard docStatus (exec today fxDangling "B" (.setStatus ["cP"] "archived")) "cP" == some .archived
#guard refusal today fxDangling "B" (.deleteContact "cP") == some (.other, "deleteContact.2")

/-! ## Remaining checks and post-states, one witness each -/

-- revokeAccess: never empty the Space; last owner
#guard refusal revokeEnding lonely "A" (.deleteContact "cA") == some (.badRequest, "deleteContact.3b")
#guard refusal revokeEnding lonely "A" (.setStatus ["cA"] "archived") == some (.badRequest, "setStatus.5")
#guard
  let p := revokeEnding
  let s0 := exec p fixture "A2" (.setRoles "cA2" [] ["owner"])
  refusal p s0 "B" (.setStatus ["cA"] "archived") == some (.badRequest, "setStatus.5") &&
    refusal p s0 "B" (.deleteContact "cA") == some (.badRequest, "deleteContact.3b")
-- ensureMember: missing document; server-assigned role on an unbound contact
#guard refusal today fixture "B" (.ensureMember "cNone" (some "D") false "manager") == some (.badRequest, "ensureMember.3")
def fxSeatK : State :=
  { fixture with serverAssigned := ["seat"]
                 docs := put fixture.docs "cK" { roles := ["member", "seat"] }
                 briefs := put fixture.briefs "cK" { roles := ["member", "seat"] } }
#guard refusal today fxSeatK "B" (.ensureMember "cK" (some "D") false "manager") == some (.forbidden, "ensureMember.6")
-- ensureMember owner: owner and contributor on document, brief and record
#guard
  let s := exec today fixture "A" (.ensureMember "cK" (some "D") true "manager")
  docRoles s "cK" == ["contributor", "member", "owner"] && briefRoles s "cK" == ["contributor", "member", "owner"] &&
    (s.entry? "D").map (·.roles) == some ["contributor", "member", "owner"] && consistent s
-- setRoles: missing document; brief's server-assigned roles must be kept
#guard refusal today fixture "B" (.setRoles "cNone" ["adult"] []) == some (.other, "setRoles.2")
def fxSeatBrief : State :=
  { fixture with serverAssigned := ["seat"]
                 briefs := put fixture.briefs "cC" { user := some "C", roles := ["member", "seat"] } }
#guard refusal today fxSeatBrief "B" (.setRoles "cC" ["adult"] []) == some (.forbidden, "setRoles.7")
-- a role edit that changes nothing writes nothing
#guard exec today fixture "B" (.setRoles "cC" ["member"] []) == fixture
-- setStatus request and existence; deleteContact of the Space's own ID or a missing contact
#guard refusal today fixture "B" (.setStatus [] "archived") == some (.badRequest, "setStatus.1")
#guard refusal today fixture "B" (.setStatus ["cC", ""] "archived") == some (.badRequest, "setStatus.1")
#guard refusal today fixture "B" (.setStatus ["cC"] "gone") == some (.badRequest, "setStatus.1")
#guard refusal today fixture "B" (.setStatus ["cNone"] "archived") == some (.other, "setStatus.2")
#guard refusal today fixture "B" (.deleteContact "S") == some (.badRequest, "deleteContact.1")
#guard refusal today fixture "B" (.deleteContact "cNone") == some (.other, "deleteContact.2")
-- createMember: server-assigned role
#guard refusal today fxSeat "A" (.createMember ["seat"] none none) == some (.forbidden, "createMember.2")
-- editContact: re-creates an absent brief for a grantor; nothing for an archived document or an existing brief
#guard briefOf (exec today fxRestore "A2" (.editContact "cA")) "cA" ==
  some { user := some "A", roles := ["contributor", "creator", "owner"] }
#guard exec today fxRestore "C" (.editContact "cZ") == fxRestore
#guard exec today fixture "C" (.editContact "cC") == fixture
-- ensureMember by: an unknown mode is a request error
#guard refusal today fixture "B" (.ensureMember "cK" (some "D") false "sideways") == some (.badRequest, "ensureMember.1")

/-! ## AC self-join-acquires-no-authority (round 2: ensureMember check 5a) -/

/-- After B called `createContact([contributor])`, which created `cM`. -/
def fxSelfJoin : State := exec today fixture "B" (.createContact ["contributor"] none (some "cM"))

#guard docOf fxSelfJoin "cM" == some { user := none, roles := ["contributor"], status := .active, children := [] }
#guard briefOf fxSelfJoin "cM" == some { user := none, roles := ["contributor"] }
#guard refusal today fxSelfJoin "D" (.ensureMember "cM" (some "D") false "self_join") == some (.forbidden, "ensureMember.5a")
#guard
  let s := exec today fxSelfJoin "D" (.ensureMember "cM" (some "D") false "self_join")
  s == fxSelfJoin && docUser s "cM" == none && !s.isSpaceUser "D" && !s.moduleUsers.contains "D" &&
    (s.record? "D").map (·.spaceIDs) == some []
-- A re-joins the contact that already binds A: allowed, confers nothing new
#guard allowed today fxSelfJoin "A" (.ensureMember "cA" (some "A") false "self_join")
#guard exec today fxSelfJoin "A" (.ensureMember "cA" (some "A") false "self_join") == fxSelfJoin
-- the manager channel may bind D to cM
#guard allowed today fxSelfJoin "B" (.ensureMember "cM" (some "D") false "manager")
-- an authority role on the joiner's own spaces[S].roles also refuses
def fxStaleRecord : State :=
  { fixture with userRecords := put fixture.userRecords "D"
                   { spaceIDs := [], spaces := [("S", { contactID := "cK", roles := ["admin"] })] } }
#guard refusal today fxStaleRecord "D" (.ensureMember "cK" (some "D") false "self_join") == some (.forbidden, "ensureMember.5a")
-- the exemption needs a Space user: A, removed, then A's owner brief restored by A2 (Open Question 6)
#guard
  let s := exec today fxRestore "A2" (.setStatus ["cA"] "active")
  refusal today s "A" (.ensureMember "cA" (some "A") false "self_join") == some (.forbidden, "ensureMember.5a") &&
    allowed today s "A2" (.ensureMember "cA" (some "A") false "manager")
-- an unprivileged contact is still open to a self-join (AC self-join-binds-only-the-caller)
#guard allowed today fixture "D" (.ensureMember "cK" (some "D") false "self_join")

/-! ## AC role-edit-ending-membership-gated (round 2: setRoles check 6a) -/

/-- Extension `x`; `cB`'s and `cC`'s documents lost `member`, their briefs keep it. -/
def fxRoleDrift : State :=
  { fxExt with docs := put (put fxExt.docs "cB" { user := some "B", roles := ["admin"] })
                         "cC" { user := some "C", roles := [] } }

#guard briefRoles fxRoleDrift "cB" == ["admin", "member"] && briefRoles fxRoleDrift "cC" == ["member"]
#guard refusal today fxRoleDrift "C" (.setRoles "cB" ["adult"] []) == some (.forbidden, "setRoles.6a")
#guard (exec today fxRoleDrift "C" (.setRoles "cB" ["adult"] [])).notices == []
def roleEditEnded (s : State) : Bool :=
  docRoles s "cC" == ["adult"] && briefRoles s "cC" == ["adult"] &&
    docUser s "cC" == some "C" && (briefOf s "cC").bind (·.user) == some "C" &&
    s.spaceUsers == fxRoleDrift.spaceUsers && s.moduleUsers == fxRoleDrift.moduleUsers &&
    s.entry? "C" == some { contactID := "cC", roles := ["adult"] } && s.notices == [noticeC]
#guard allowed today fxRoleDrift "B" (.setRoles "cC" ["adult"] [])
#guard roleEditEnded (exec today fxRoleDrift "B" (.setRoles "cC" ["adult"] []))
#guard allowed today fxRoleDrift "C" (.setRoles "cC" ["adult"] [])
#guard roleEditEnded (exec today fxRoleDrift "C" (.setRoles "cC" ["adult"] []))
-- actOnHigherRank = false: contributor E (a manager) is out-ranked by admin B's contact
#guard allowed unprotected fxRoleDrift "E" (.setRoles "cB" ["adult"] [])
#guard refusal today fxRoleDrift "E" (.setRoles "cB" ["adult"] []) == some (.forbidden, "setRoles.6a")
#guard refusal { actOnHigherRank := false } fxRoleDrift "E" (.setRoles "cB" ["adult"] []) == some (.forbidden, "setRoles.6a")
-- an edit that keeps member on the brief is not gated (fixture: documents carry member)
#guard (exec today fxExt "C" (.setRoles "cB" ["adult"] [])).notices == []
#guard allowed today fxExt "C" (.setRoles "cB" ["adult"] [])

/-! ## AC user-record-mirrors-roles -/

def recRoles (s : State) (u : UserID) : List Role := ((s.entry? u).map (·.roles)).getD []

#guard recRoles (exec today fixture "A" (.setRoles "cC" ["owner", "group:x"] [])) "C" == ["group:x", "member", "owner"]
#guard recRoles (exec today fixture "A2" (.setRoles "cA" [] ["owner"])) "A" == ["contributor", "creator", "member"]
-- the copy from a drifted document; a list that would be empty becomes `member`
#guard recRoles (exec today fxRoleDrift "B" (.setRoles "cC" ["adult"] [])) "C" == ["adult"]
#guard recRoles (exec today { fixture with docs := put fixture.docs "cC" { user := some "C", roles := ["adult"] } }
  "C" (.setRoles "cC" [] ["adult"])) "C" == ["member"]
-- a brief re-created for a user who still has access, by a restore or an edit
#guard [Op.setStatus ["cC"] "active", .editContact "cC"].all fun op =>
  recRoles (exec today { fixture with briefs := del fixture.briefs "cC"
                                      docs := put fixture.docs "cC" { user := some "C", roles := ["child", "member"] } }
    "B" op) "C" == ["child", "member"]
-- no access, no record entry; and a stale duplicate is not the record's contact
#guard recRoles (exec today fxRestore "A2" (.setStatus ["cA"] "active")) "A" == []
#guard recRoles (exec today { fixture with briefs := fixture.briefs ++ [("cDup", { user := some "C", roles := [] })]
                                           docs := fixture.docs ++ [("cDup", { user := some "C", roles := [] })] }
  "A" (.setRoles "cDup" ["admin"] [])) "C" == ["member"]

end SpaceMembership
