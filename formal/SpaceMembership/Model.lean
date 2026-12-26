/-!
# Space membership: executable reference model

Written from the text of `spec/features/space-membership/README.md` alone (its
State, Vocabulary, Policy parameters, Operations table and Requirements). No Go
source was read. The model states the **intended** semantics; the Feature's
"Known divergences on origin/main" are not modelled (see `formal/README.md`).

Part 1 of the pilot: behaviour only. There are no theorems or propositions here;
the acceptance criteria are executable `#guard` checks in
`SpaceMembership.Examples`.

Conventions:
* Role sets are kept sorted and deduplicated (`norm`), so `==` is set equality.
* `spaceUsers`, `moduleUsers` and `spaceIDs` keep insertion order (append on add).
* Maps are association lists; `put` replaces in place or appends.
* Every operation is one atomic step: a refusal returns the error and the caller
  keeps the old state (`exec`).
-/

namespace SpaceMembership

abbrev UserID := String
abbrev ContactID := String
abbrev Role := String
abbrev SpaceID := String

/-! ## Association lists and role sets -/

def get? {β : Type} (l : List (String × β)) (k : String) : Option β :=
  (l.find? (fun p => p.1 == k)).map (·.2)

def put {β : Type} (l : List (String × β)) (k : String) (v : β) : List (String × β) :=
  if l.any (fun p => p.1 == k) then l.map (fun p => if p.1 == k then (k, v) else p)
  else l ++ [(k, v)]

def del {β : Type} (l : List (String × β)) (k : String) : List (String × β) :=
  l.filter (fun p => p.1 != k)

def insertSorted (x : String) : List String → List String
  | [] => [x]
  | y :: ys => if x == y then y :: ys else if x < y then x :: y :: ys else y :: insertSorted x ys

/-- Canonical form of a role set: sorted, no duplicates. -/
def norm (l : List String) : List String := l.foldl (fun acc x => insertSorted x acc) []

def union (a b : List Role) : List Role := norm (a ++ b)

def without (a b : List Role) : List Role := norm (a.filter (fun r => !b.contains r))

def addUniq (l : List String) (x : String) : List String := if l.contains x then l else l ++ [x]

def dedup (l : List String) : List String := l.foldl addUniq []

/-! ## Roles (Vocabulary) -/

def grantorRoles : List Role := ["owner", "admin", "creator"]
def authorityRoles : List Role := grantorRoles ++ ["contributor"]
def isGrantorRole (r : Role) : Bool := grantorRoles.contains r
def isAuthorityRole (r : Role) : Bool := authorityRoles.contains r

/-- Rank order (Policy parameters, `actOnHigherRank = false`):
`owner` > `admin` > `creator` > `contributor` > every other role. -/
def roleRank : Role → Nat
  | "owner" => 4
  | "admin" => 3
  | "creator" => 2
  | "contributor" => 1
  | _ => 0

def rankOf (rs : List Role) : Nat := rs.foldl (fun m r => max m (roleRank r)) 0

/-! ## Policy parameters -/

inductive OwnerFlagBy where
  | manager
  | grantorNotSelf
  deriving Repr, DecidableEq

/-- `endingByStatusOrDelete`. The Feature lists two values and gives "neither"
as today's (finding M2): the model keeps the two intended values only. -/
inductive Ending where
  | refuse
  | revokeAccess
  deriving Repr, DecidableEq

inductive MemberLabelBy where
  | anySpaceUser
  | managerOrSelf
  deriving Repr, DecidableEq

structure Policy where
  lastOwnerMayStepDown : Bool := false
  contributorManages : Bool := true
  contributorEndsGrantors : Bool := false
  ownerFlagBy : OwnerFlagBy := .manager
  actOnHigherRank : Bool := true
  endingByStatusOrDelete : Ending := .revokeAccess
  memberLabelBy : MemberLabelBy := .anySpaceUser
  removeUnbindsDocument : Bool := false
  deriving Repr, DecidableEq

/-- The "Today" column. `endingByStatusOrDelete` has no intended today value
(the code does neither, finding F4); the model's default is `revokeAccess`
(finding M2). Pass it explicitly when it matters. -/
def Policy.today : Policy := {}

/-! ## State -/

inductive Status where
  | active
  | archived
  | deleted
  deriving Repr, DecidableEq

structure Brief where
  user : Option UserID := none
  roles : List Role := []
  deriving Repr, DecidableEq

structure Doc where
  user : Option UserID := none
  roles : List Role := []
  status : Status := .active
  children : List ContactID := []
  deriving Repr, DecidableEq

structure SpaceEntry where
  contactID : ContactID
  roles : List Role := []
  deriving Repr, DecidableEq

structure UserRecord where
  spaceIDs : List SpaceID := []
  spaces : List (SpaceID × SpaceEntry) := []
  defaultSpace : Option SpaceID := none
  deriving Repr, DecidableEq

structure Notice where
  extension : String
  space : SpaceID
  contact : ContactID
  user : UserID
  deriving Repr, DecidableEq

structure State where
  space : SpaceID := "S"
  spaceUsers : List UserID := []
  moduleUsers : List UserID := []
  briefs : List (ContactID × Brief) := []
  docs : List (ContactID × Doc) := []
  userRecords : List (UserID × UserRecord) := []
  serverAssigned : List Role := []
  extensions : List String := []
  notices : List Notice := []
  deriving Repr, DecidableEq

namespace State
def brief? (s : State) (c : ContactID) : Option Brief := get? s.briefs c
def doc? (s : State) (c : ContactID) : Option Doc := get? s.docs c
def record? (s : State) (u : UserID) : Option UserRecord := get? s.userRecords u
/-- `u`'s `spaces[S]`. -/
def entry? (s : State) (u : UserID) : Option SpaceEntry :=
  (s.record? u).bind (fun r => get? r.spaces s.space)
def isSpaceUser (s : State) (u : UserID) : Bool := s.spaceUsers.contains u
def isServerAssigned (s : State) (r : Role) : Bool := s.serverAssigned.contains r
end State

/-! ## Errors -/

inductive ErrorClass where
  | unauthorized
  | forbidden
  | badRequest
  | other
  deriving Repr, DecidableEq

/-- A refusal: the error class, the check that refused (`<operation>.<check>`,
numbered as in the Feature's Operations table) and a human-readable reason. -/
structure Refusal where
  cls : ErrorClass
  check : String
  reason : String
  deriving Repr, DecidableEq

def require (ok : Bool) (cls : ErrorClass) (check reason : String) : Except Refusal Unit :=
  if ok then pure () else throw { cls, check, reason }

/-! ## Derived notions -/

/-- The caller's brief (finding M1: the Feature does not say how it is found).
The brief named by the caller's `spaces[S].contactID` when that brief binds the
caller; otherwise, of the briefs that bind the caller, the one with the smallest
contact ID (independent of list order, so a JSON state answers the same). -/
def callerBriefID? (s : State) (u : UserID) : Option ContactID :=
  let viaRecord : Option ContactID :=
    match s.entry? u with
    | some e => if (s.brief? e.contactID).any (fun b => b.user == some u) then some e.contactID else none
    | none => none
  match viaRecord with
  | some c => some c
  | none =>
    (s.briefs.filter (fun p => p.2.user == some u)).foldl (fun acc p =>
      match acc with
      | some c => if p.1 < c then some p.1 else some c
      | none => some p.1) none

def callerRoles (s : State) (u : UserID) : List Role :=
  match callerBriefID? s u with
  | some c => ((s.brief? c).map (·.roles)).getD []
  | none => []

def isGrantor (s : State) (u : UserID) : Bool := (callerRoles s u).any isGrantorRole

/-- REQ `one-manager-table`: a Space user whose brief holds a grantor role, or
`contributor` when `contributorManages`. No brief, no manager. -/
def isManager (p : Policy) (s : State) (u : UserID) : Bool :=
  let rs := callerRoles s u
  s.isSpaceUser u && (callerBriefID? s u).isSome &&
    (rs.any isGrantorRole || (p.contributorManages && rs.contains "contributor"))

/-- Users bound by a contact's document or brief. -/
def boundUsers (s : State) (c : ContactID) : List UserID :=
  dedup (((s.doc? c).bind (·.user)).toList ++ ((s.brief? c).bind (·.user)).toList)

/-- Bound only to the caller: at least one binding, and every bound user is the caller. -/
def boundOnlyTo (s : State) (c : ContactID) (u : UserID) : Bool :=
  let bs := boundUsers s c
  !bs.isEmpty && bs.all (· == u)

/-- Bound to the caller: its document or its brief binds the caller. -/
def boundTo (s : State) (c : ContactID) (u : UserID) : Bool := (boundUsers s c).contains u

/-- A binding that competes with a new one: the contact's brief binds `u`, or
its `active` document does. -/
def bindsActively (s : State) (c : ContactID) (u : UserID) : Bool :=
  ((s.brief? c).any (·.user == some u)) ||
    ((s.doc? c).any (fun d => d.status == .active && d.user == some u))

/-- A contact's rank: the highest of its document's and brief's roles (finding M6). -/
def contactRank (s : State) (c : ContactID) : Nat :=
  rankOf ((((s.doc? c).map (·.roles)).getD []) ++ (((s.brief? c).map (·.roles)).getD []))

/-- The rank rule (only when `actOnHigherRank` is false): the caller's rank is at
least every listed role's rank and at least the target's rank. -/
def rankOk (p : Policy) (s : State) (caller : UserID) (roles : List Role) (targetRank : Nat) : Bool :=
  p.actOnHigherRank ||
    (let cr := rankOf (callerRoles s caller)
     roles.all (fun r => decide (roleRank r ≤ cr)) && decide (targetRank ≤ cr))

/-- Space users whom a brief with `owner` binds. Any such brief counts, also when
drift leaves a user with several. -/
def owners (s : State) : List UserID :=
  s.spaceUsers.filter (fun u => s.briefs.any (fun e => e.2.user == some u && e.2.roles.contains "owner"))

/-- The contact's document or brief carries a grantor role. -/
def holdsGrantorRole (s : State) (c : ContactID) : Bool :=
  (((s.doc? c).map (·.roles)).getD [] ++ ((s.brief? c).map (·.roles)).getD []).any isGrantorRole

/-- The operation takes `S` from having an owner to having Space users but no
owner (finding M7: read as a transition, so an already ownerless Space does not
block every removal). -/
def leavesOwnerless (pre post : State) : Bool :=
  !(owners pre).isEmpty && !post.spaceUsers.isEmpty && (owners post).isEmpty

def lastOwnerOk (p : Policy) (pre post : State) : Bool :=
  p.lastOwnerMayStepDown || !leavesOwnerless pre post

/-- Users for whom the contact is a membership holder: its document is `active`,
binds them and has `member`, or its brief binds them and has `member`. -/
def holderUsers (s : State) (c : ContactID) : List UserID :=
  let viaDoc := match s.doc? c with
    | some d => if d.status == .active && d.roles.contains "member" then d.user.toList else []
    | none => []
  let viaBrief := match s.brief? c with
    | some b => if b.roles.contains "member" then b.user.toList else []
    | none => []
  dedup (viaDoc ++ viaBrief)

def isHolder (s : State) (c : ContactID) : Bool := !(holderUsers s c).isEmpty

/-- A brief of a contact outside `k` binds `u`. -/
def boundOutside (s : State) (k : List ContactID) (u : UserID) : Bool :=
  s.briefs.any (fun e => !k.contains e.1 && e.2.user == some u)

/-- The contact `u`'s record names for `S`, when that contact binds `u`: by its
brief; by its document when it is in the cascade `k`; outside `k`, by its
`active` document (review r2 of PR #213). -/
def namedContact (s : State) (k : List ContactID) (u : UserID) : Option ContactID :=
  match s.entry? u with
  | some e =>
    if (s.brief? e.contactID).any (·.user == some u) ||
        (k.contains e.contactID && (s.doc? e.contactID).any (·.user == some u)) ||
        (!k.contains e.contactID && (s.doc? e.contactID).any (fun d => d.status == .active && d.user == some u))
    then some e.contactID else none
  | none => none

/-- The users whose access ends when contact `c` ends with the rest of the
cascade `k` (`setStatus` archived/deleted, `deleteContact`, `archiveContact` with
`k = [c]`; Feature vocabulary "ends access"): a Space user `c` binds, when `u`'s record names `c` and `c`
binds `u`; or, when the record names no contact that binds `u`, when `c`'s
brief binds `u` and no brief outside `k` does. A stale duplicate revokes nobody
while the named contact survives (finding M5); the named contact revokes even
while a duplicate's brief survives, and even when its own brief is already
missing (finding M3; review r1 of PR #213). -/
def revokedIn (s : State) (k : List ContactID) (c : ContactID) : List UserID :=
  (boundUsers s c).filter (fun u => s.isSpaceUser u &&
    match namedContact s k u with
    | some n => n == c
    | none => (s.brief? c).any (·.user == some u) && !boundOutside s k u)

/-- An ending of the contact ends a membership or access: it is a membership
holder, or it revokes someone (finding M3). -/
def endsAccess (s : State) (k : List ContactID) (c : ContactID) : Bool :=
  isHolder s c || !(revokedIn s k c).isEmpty

/-- End `u`'s access (REQ `remove-member-effects`, the user-side part). -/
def revokeUser (s : State) (u : UserID) : State :=
  let recs := match s.record? u with
    | some r => put s.userRecords u
        { r with spaceIDs := r.spaceIDs.filter (· != s.space)
                 spaces := del r.spaces s.space
                 defaultSpace := if r.defaultSpace == some s.space then none else r.defaultSpace }
    | none => s.userRecords
  { s with spaceUsers := s.spaceUsers.filter (· != u)
           moduleUsers := s.moduleUsers.filter (· != u)
           userRecords := recs }

/-- The `spaces[S].roles` of a user record for a brief with these roles: the same
roles, or `member` when there are none, as a user record's list may not be
empty (REQ `user-record-mirrors-roles`). -/
def recordRoles (briefRoles : List Role) : List Role :=
  if briefRoles.isEmpty then ["member"] else norm briefRoles

/-- Mirror the roles of `c`'s brief to the record of the Space user it binds,
when that record names `c` for `S`. -/
def mirrorRoles (s : State) (c : ContactID) : State :=
  match s.brief? c, (s.brief? c).bind (·.user) with
  | some b, some u =>
    match s.record? u, s.entry? u with
    | some r, some entry =>
      if s.isSpaceUser u && entry.contactID == c then
        let entry' := { entry with roles := recordRoles b.roles }
        let r' := { r with spaces := put r.spaces s.space entry' }
        { s with userRecords := put s.userRecords u r' }
      else s
    | _, _ => s
  | _, _ => s

/-- Worklist walk for `cascade`; `fuel` bounds the steps. -/
def cascadeGo (s : State) : Nat → List ContactID → List ContactID → List ContactID
  | 0, _, acc => acc
  | _, [], acc => acc
  | n + 1, c :: rest, acc =>
    if acc.contains c then cascadeGo s n rest acc
    else cascadeGo s n (rest ++ (((s.doc? c).map (·.children)).getD [])) (acc ++ [c])

/-- The listed contacts and their descendants (children, transitively), each once,
in breadth-first order. A child without a document has no children. -/
def cascade (s : State) (roots : List ContactID) : List ContactID :=
  let fuel := roots.length + s.docs.foldl (fun n p => n + p.2.children.length) 0 + 1
  cascadeGo s fuel roots []

/-! ## Departure notices (REQ `departure-notified`) -/

/-- `u`'s own record names another contact whose brief still binds `u` with `member`. -/
def stillHeldElsewhere (post : State) (u : UserID) (c : ContactID) : Bool :=
  match post.entry? u with
  | some e => e.contactID != c &&
      (post.brief? e.contactID).any (fun b => b.user == some u && b.roles.contains "member")
  | none => false

/-- `u`, bound by `c` before the write, departs through `c` when the write removes
`u` from `spaceUsers`, or when `c` stops being a membership holder for `u` and
`u` is not still held by the contact their record names (finding M8). -/
def departed (pre post : State) (c : ContactID) (u : UserID) : Bool :=
  (pre.isSpaceUser u && !post.isSpaceUser u) ||
    ((holderUsers pre c).contains u && !(holderUsers post c).contains u &&
      !stillHeldElsewhere post u c)

/-- Append one notice per registered extension for each departure, in contact
order then extension order. The model emits each exactly once; the Feature
requires "at least once". -/
def withNotices (pre post : State) (cs : List ContactID) : State :=
  let pairs := cs.foldl (fun acc c =>
    acc ++ ((boundUsers pre c).filter (departed pre post c)).map (fun u => (c, u))) []
  let ns := pairs.foldl (fun acc p =>
    acc ++ pre.extensions.map (fun x => ({ extension := x, space := pre.space, contact := p.1, user := p.2 } : Notice))) []
  { post with notices := post.notices ++ ns }

/-! ## Operations -/

inductive Op where
  /-- `createMember(roles, user?)`; `id` is the ID the server chose (optional). -/
  | createMember (roles : List Role) (user : Option UserID) (id : Option ContactID)
  | createContact (roles : List Role) (user : Option UserID) (id : Option ContactID)
  /-- `ensureMember(contact, user?, owner, by)`; `mode` is the `by` string. -/
  | ensureMember (contact : ContactID) (user : Option UserID) (owner : Bool) (mode : String)
  | setRoles (contact : ContactID) (add remove : List Role)
  /-- A contact edit other than roles (names, gender, ...) that changes the document. -/
  | editContact (contact : ContactID)
  | removeMember (contact : ContactID)
  | archiveContact (contact : ContactID)
  | setStatus (contacts : List ContactID) (status : String)
  | deleteContact (contact : ContactID)
  deriving Repr, DecidableEq

structure Outcome where
  state : State
  newContact : Option ContactID := none
  deriving Repr, DecidableEq

def taken (s : State) (c : ContactID) : Bool := (s.doc? c).isSome || (s.brief? c).isSome

def freshGo (s : State) : Nat → Nat → ContactID
  | 0, n => "cN" ++ toString n
  | f + 1, n =>
    let c := if n == 1 then "cN" else "cN" ++ toString n
    if taken s c then freshGo s f (n + 1) else c

/-- Default ID for a created contact: `cN`, then `cN2`, `cN3`, ... -/
def freshID (s : State) : ContactID := freshGo s (s.docs.length + s.briefs.length + 2) 1

def check0 (s : State) (caller : UserID) (op : String) : Except Refusal Unit :=
  require (s.isSpaceUser caller) .unauthorized s!"{op}.0" "caller is not a Space user (ErrNotSpaceMember)"

def noServerAssigned (s : State) (rs : List Role) : Bool := rs.all (fun r => !s.isServerAssigned r)

/-- `createMember` / `createContact`. -/
def create (p : Policy) (s : State) (caller : UserID) (op : String) (withMember : Bool)
    (roles : List Role) (user : Option UserID) (id : Option ContactID) : Except Refusal Outcome := do
  require user.isNone .badRequest s!"{op}.0a" "a created contact must not name a user"
  check0 s caller op
  require ((callerBriefID? s caller).isSome && (callerRoles s caller).contains "member")
    .other s!"{op}.1" "user is not a member of the space"
  let rs := norm (if withMember then "member" :: roles else roles)
  require (noServerAssigned s rs) .forbidden s!"{op}.2" "a server-assigned role may not be written by a client"
  let auth := rs.filter isAuthorityRole
  require (auth.isEmpty || (isGrantor s caller && rankOk p s caller auth 0))
    .forbidden s!"{op}.3" "an authority-conferring role needs a caller with a grantor role"
  let c := id.getD (freshID s)
  pure { state := { s with docs := put s.docs c ({ roles := rs } : Doc)
                           briefs := put s.briefs c ({ roles := rs } : Brief) }
         newContact := some c }

def ensureMember (p : Policy) (s : State) (caller : UserID) (c : ContactID)
    (user : Option UserID) (owner : Bool) (mode : String) : Except Refusal Outcome := do
  let op := "ensureMember"
  require (mode == "manager" || mode == "self_join") .badRequest s!"{op}.1" "by must be manager or self_join"
  if mode == "self_join" then
    require (user.isSome && !owner) .badRequest s!"{op}.1" "self_join needs a user and may not grant owner"
  if owner then
    require user.isSome .badRequest s!"{op}.1" "owner needs a user"
  if mode == "self_join" then
    require (user == some caller) .forbidden s!"{op}.2" "a self-join binds only the authenticated caller"
  else
    check0 s caller op
  let some doc := s.doc? c
    | throw { cls := .badRequest, check := s!"{op}.3", reason := "contact document does not exist" }
  let some brief := s.brief? c
    | throw { cls := .badRequest, check := s!"{op}.3", reason := "contact brief does not exist" }
  if mode == "manager" then
    require (isManager p s caller) .forbidden s!"{op}.4" "caller is not a membership manager"
  if owner && p.ownerFlagBy == .grantorNotSelf then
    require (isGrantor s caller && user != some caller && !boundTo s c caller)
      .forbidden s!"{op}.5" "owner needs a grantor acting on another user's unbound contact"
  let recRoles := match user with
    | some u => ((s.entry? u).map (·.roles)).getD []
    | none => []
  -- 5a (REQ access-grant-channels): a self-join confers no authority-conferring
  -- role, except a Space user re-joining the contact whose document and brief
  -- already bind them.
  if mode == "self_join" &&
      !(s.isSpaceUser caller && doc.user == some caller && brief.user == some caller) then
    require (!(doc.roles ++ brief.roles ++ recRoles).any isAuthorityRole) .forbidden s!"{op}.5a"
      "a self-join may not confer an authority-conferring role"
  if (doc.roles ++ brief.roles ++ recRoles).any s.isServerAssigned then
    require (user.isSome && doc.user == user && brief.user == user)
      .forbidden s!"{op}.6" "a server-assigned role is present and the contact is not already bound to the user"
  let r := norm ("member" :: (if owner then ["owner", "contributor"] else []))
  match user with
  | none =>
    pure { state := mirrorRoles { s with docs := put s.docs c { doc with roles := union doc.roles r }
                                         briefs := put s.briefs c { brief with roles := union brief.roles r } } c }
  | some u =>
    let some rec := s.record? u
      | throw { cls := .badRequest, check := s!"{op}.7", reason := "user record does not exist" }
    require ((doc.user.isNone || doc.user == some u) && (brief.user.isNone || brief.user == some u))
      .badRequest s!"{op}.7" "the contact is bound to another user"
    -- A competing binding is another contact's brief, or another contact's
    -- `active` document (an archived or deleted stale document binds nobody;
    -- REQ one-binding-per-user). Checked only when the call would establish a
    -- binding: a Space user re-joining a contact whose document and brief
    -- already bind them establishes none and stays idempotent (the SSO
    -- re-sign-in; reviews r1 and r2 of PR #213).
    if !(doc.user == some u && brief.user == some u && s.isSpaceUser u) then
      let others := (dedup (s.docs.map (·.1) ++ s.briefs.map (·.1))).filter (· != c)
      require (others.all (fun c' => !bindsActively s c' u))
        .badRequest s!"{op}.7" "another contact is bound to the user"
    require ((s.entry? u).all (fun e => e.contactID == c))
      .badRequest s!"{op}.7" "the user's record names another contact for the Space"
    let rec' := { rec with spaceIDs := addUniq rec.spaceIDs s.space
                           spaces := put rec.spaces s.space { contactID := c, roles := recordRoles (union brief.roles r) } }
    pure { state := { s with
      docs := put s.docs c { doc with roles := union doc.roles r, user := some u }
      briefs := put s.briefs c { brief with roles := union brief.roles r, user := some u }
      spaceUsers := addUniq s.spaceUsers u
      moduleUsers := addUniq s.moduleUsers u
      userRecords := put s.userRecords u rec' } }

/-- REQ `remove-member-authority`: own contact (bound only to the caller), or a
manager passing the rank rule and, unless `contributorEndsGrantors`, REQ
`grantors-ended-by-grantors`. Also the membership-ending gate. -/
def endingGate (p : Policy) (s : State) (caller : UserID) (c : ContactID) : Bool :=
  boundOnlyTo s c caller || (isManager p s caller && rankOk p s caller [] (contactRank s c) &&
    (p.contributorEndsGrantors || isGrantor s caller || !holdsGrantorRole s c))

/-- A brief re-created for `c` from its document binds no user another
contact's brief or `active` document binds (REQ one-binding-per-user; reviews
r1 and r2 of PR #213). -/
def briefFree (s : State) (c : ContactID) : Bool :=
  match (s.doc? c).bind (·.user) with
  | some u => !s.briefs.any (fun e => e.1 != c && e.2.user == some u) &&
      !s.docs.any (fun e => e.1 != c && e.2.status == .active && e.2.user == some u)
  | none => true

/-- `setRoles` check 8 (also a contact edit's): re-creating an absent brief from
an `active` document. "As in check 4" is read to include the no-self rule of REQ
`authority-roles-need-a-grantor` (finding M4). -/
def check8 (p : Policy) (s : State) (caller : UserID) (op : String) (c : ContactID)
    (newRoles : List Role) : Except Refusal Unit := do
  require (noServerAssigned s newRoles) .forbidden s!"{op}.8"
    "a brief re-created from the document would carry a server-assigned role"
  let auth := newRoles.filter isAuthorityRole
  if !auth.isEmpty then
    require (!boundTo s c caller) .forbidden s!"{op}.8"
      "may not write an elevated space member role onto their own contact"
    require (isGrantor s caller && rankOk p s caller auth (contactRank s c)) .forbidden s!"{op}.8"
      "a brief re-created with an authority-conferring role needs a caller with a grantor role"
  require (briefFree s c) .badRequest s!"{op}.8b"
    "the re-created brief would bind a user another brief binds"

def setRoles (p : Policy) (s : State) (caller : UserID) (c : ContactID)
    (add0 remove0 : List Role) : Except Refusal Outcome := do
  let op := "setRoles"
  let add := norm add0
  let remove := norm remove0
  require (!add.isEmpty || !remove.isEmpty) .badRequest s!"{op}.1" "nothing to add or remove"
  require (add.all (fun r => !remove.contains r)) .badRequest s!"{op}.1" "add and remove overlap"
  require (!remove.contains "member") .badRequest s!"{op}.1" "member may not be removed by a role edit"
  check0 s caller op
  let some doc := s.doc? c
    | throw { cls := .other, check := s!"{op}.2", reason := "contact document does not exist" }
  let touched := union add remove
  require (noServerAssigned s touched) .forbidden s!"{op}.3" "a server-assigned role may not be written by a client"
  let authT := touched.filter isAuthorityRole
  if !authT.isEmpty then
    require (!(add.any isAuthorityRole && boundTo s c caller)) .forbidden s!"{op}.4"
      "may not write an elevated space member role onto their own contact"
    require (isGrantor s caller && rankOk p s caller authT (contactRank s c)) .forbidden s!"{op}.4"
      "an authority-conferring role needs a caller with a grantor role"
  if add.contains "member" && p.memberLabelBy == .managerOrSelf then
    require (isManager p s caller || boundOnlyTo s c caller) .forbidden s!"{op}.5"
      "member may be added only by a manager or on the caller's own contact"
  let newRoles := union (without doc.roles remove) add
  let changed := newRoles != norm doc.roles
  let ob := s.brief? c
  let edited : State :=
    if !changed then s else
    let s1 := { s with docs := put s.docs c { doc with roles := newRoles } }
    match ob with
    | some b => { s1 with briefs := put s1.briefs c { b with roles := newRoles } }
    | none =>
      if doc.status == .active then { s1 with briefs := put s1.briefs c ({ user := doc.user, roles := newRoles } : Brief) }
      else s1
  let post := if changed then mirrorRoles edited c else s
  -- 6a (REQ member-role-not-removed-by-role-edit, membership-ending-gate): the
  -- edit would drop `member` from a brief that binds a user.
  if changed then
    match ob with
    | some b =>
      if b.user.isSome && b.roles.contains "member" && !newRoles.contains "member" then
        require (endingGate p s caller c) .forbidden s!"{op}.6a"
          "the edit would drop member from a brief that binds a user; only its own user or a membership manager may"
    | none => pure ()
  if changed then
    match ob with
    | some b =>
      require ((newRoles.filter s.isServerAssigned) == (norm b.roles).filter s.isServerAssigned)
        .forbidden s!"{op}.7" "the edit would change the brief's server-assigned roles"
      -- 7b (REQ authority-roles-need-a-grantor): the brief gets the document's
      -- whole role set, so on a drifted contact the effective change to the
      -- brief can differ from the request; it takes check 4's rules.
      let bAdd := newRoles.filter (fun r => !(norm b.roles).contains r)
      let bRemove := (norm b.roles).filter (fun r => !newRoles.contains r)
      let effAuth := (union bAdd bRemove).filter isAuthorityRole
      if !effAuth.isEmpty then
        require (!(bAdd.any isAuthorityRole && boundTo s c caller)) .forbidden s!"{op}.7b"
          "the edit would add an elevated space member role to the caller's own brief"
        require (isGrantor s caller && rankOk p s caller effAuth (contactRank s c)) .forbidden s!"{op}.7b"
          "the edit would change an authority-conferring role on the brief; that needs a caller with a grantor role"
      -- 7c (REQ last-owner-stays): requested or done by the copy.
      require (lastOwnerOk p s post) .badRequest s!"{op}.7c"
        "the Space would be left with users but no owner"
    | none =>
      if doc.status == .active then check8 p s caller op c newRoles
  -- departures (a role edit can only end a membership through check 6a)
  pure { state := if changed then withNotices s post [c] else post }

def editContact (p : Policy) (s : State) (caller : UserID) (c : ContactID) : Except Refusal Outcome := do
  let op := "editContact"
  check0 s caller op
  let some doc := s.doc? c
    | throw { cls := .other, check := s!"{op}.2", reason := "contact document does not exist" }
  match s.brief? c with
  | some _ => pure { state := s }
  | none =>
    if doc.status == .active then
      check8 p s caller op c (norm doc.roles)
      pure { state := mirrorRoles { s with briefs := put s.briefs c ({ user := doc.user, roles := norm doc.roles } : Brief) } c }
    else pure { state := s }

/-- REQ `remove-member-effects`. `removeUnbindsDocument` applies only when the
brief binds a user (finding M9). -/
def removeMemberEffects (p : Policy) (s : State) (c : ContactID) : State :=
  let bu := (s.brief? c).bind (·.user)
  let docs := match s.doc? c with
    | some d =>
      let d' := match bu with
        | some _ => if p.removeUnbindsDocument then { d with user := none, roles := [] }
                    else { d with roles := without d.roles ["member"] }
        | none => { d with roles := without d.roles ["member"] }
      put s.docs c d'
    | none => s.docs
  let s1 := { s with docs := docs, briefs := del s.briefs c }
  match bu with
  | some u => revokeUser s1 u
  | none => s1

def removeMember (p : Policy) (s : State) (caller : UserID) (c : ContactID) : Except Refusal Outcome := do
  let op := "removeMember"
  check0 s caller op
  require (endingGate p s caller c) .forbidden s!"{op}.1"
    "only the contact's own user or a membership manager may remove it"
  match (s.brief? c).bind (·.user) with
  | some u =>
    require (s.spaceUsers != [u]) .badRequest s!"{op}.2"
      "the last member cannot leave the space; delete the space instead"
  | none => pure ()
  let post := removeMemberEffects p s c
  require (lastOwnerOk p s post) .badRequest s!"{op}.3"
    "the last owner may not leave while Space users remain"
  pure { state := withNotices s post [c] }

/-- `setStatus` checks 4-5 (and `deleteContact` check 3, `archiveContact` checks
1-2): gate every cascade
contact whose ending ends a membership or access (`endsAccess`, finding M3) or
which holds a grantor role (REQ `grantors-ended-by-grantors`), then
apply `endingByStatusOrDelete`. Returns the users whose access ends (empty
unless `revokeAccess` and such a contact exists): `revokedIn`. -/
def endingChecks (p : Policy) (s : State) (caller : UserID) (k : List ContactID)
    (gateCheck endCheck : String) : Except Refusal (List UserID) := do
  let holders := k.filter (endsAccess s k)
  let gated := k.filter (fun c => endsAccess s k c || (!p.contributorEndsGrantors && holdsGrantorRole s c))
  require (gated.all (endingGate p s caller)) .forbidden gateCheck
    "only the contact's own user or a membership manager may end its membership"
  if holders.isEmpty then return []
  match p.endingByStatusOrDelete with
  | .refuse => throw { cls := .badRequest, check := endCheck,
                       reason := "ending a membership holder's contact is refused; use removeMember" }
  | .revokeAccess => pure (dedup (holders.foldl (fun acc c => acc ++ revokedIn s k c) []))

/-- `removeMember` checks 2-3 for the whole ending together. An ending that ends
nobody's access can still remove the brief that makes a user an owner. -/
def revokeChecks (p : Policy) (pre post : State) (check : String) : Except Refusal Unit := do
  require (!post.spaceUsers.isEmpty) .badRequest check
    "the last member cannot leave the space; delete the space instead"
  require (lastOwnerOk p pre post) .badRequest check
    "the Space would be left with users but no owner"

/-- REQ `archive-ends-membership`: archiving a contact that is a membership
holder, or whose ending ends access, takes the checks and the effects of the
other endings (`endingChecks`, `revokeUser`, `revokeChecks`) and removes the
brief. Any other contact only loses `member`. The document keeps its status and
its binding; it is not a cascade. -/
def archiveContact (p : Policy) (s : State) (caller : UserID) (c : ContactID) : Except Refusal Outcome := do
  let op := "archiveContact"
  check0 s caller op
  require (endingGate p s caller c) .forbidden s!"{op}.1"
    "only the contact's own user or a membership manager may archive it"
  let users ← endingChecks p s caller [c] s!"{op}.1" s!"{op}.2"
  let docs := match s.doc? c with
    | some d => put s.docs c { d with roles := without d.roles ["member"] }
    | none => s.docs
  let briefs := if endsAccess s [c] c then del s.briefs c else match s.brief? c with
    | some b => put s.briefs c { b with roles := without b.roles ["member"] }
    | none => s.briefs
  let post := users.foldl revokeUser { s with docs := docs, briefs := briefs }
  revokeChecks p s post s!"{op}.2"
  pure { state := withNotices s post [c] }

def parseStatus : String → Option Status
  | "active" => some .active
  | "archived" => some .archived
  | "deleted" => some .deleted
  | _ => none

def setStatus (p : Policy) (s : State) (caller : UserID) (cs : List ContactID) (status : String) :
    Except Refusal Outcome := do
  let op := "setStatus"
  require (!cs.isEmpty && cs.all (fun c => !c.isEmpty)) .badRequest s!"{op}.1" "contacts must be non-empty, with no blank ID"
  let some st := parseStatus status
    | throw { cls := .badRequest, check := s!"{op}.1", reason := "unknown status" }
  check0 s caller op
  let listed := dedup cs
  require (listed.all (fun c => (s.doc? c).isSome)) .other s!"{op}.2" "contact document does not exist"
  let k := cascade s listed
  match st with
  | .active =>
    for c in k do
      match s.doc? c with
      | some d =>
        if d.status != .active || (s.brief? c).isNone then
          require (noServerAssigned s d.roles) .forbidden s!"{op}.3"
            "a contact with a server-assigned role may not be restored by a client"
      | none => pure ()
    for c in listed do
      if (s.brief? c).isNone then
        match s.doc? c with
        | some d =>
          let auth := (norm d.roles).filter isAuthorityRole
          if !auth.isEmpty then
            require (!boundTo s c caller) .forbidden s!"{op}.3"
              "may not write an elevated space member role onto their own contact"
            require (isGrantor s caller && rankOk p s caller auth (contactRank s c)) .forbidden s!"{op}.3"
              "a brief re-created with an authority-conferring role needs a caller with a grantor role"
        | none => pure ()
    -- 3b: every binding the restore activates (a cascade document that becomes
    -- active, a re-created brief) leaves its user bound by one contact only:
    -- no other contact's brief or active document binds the user, and no two
    -- activated contacts bind the same user (REQ one-binding-per-user;
    -- reviews r1 and r2 of PR #213).
    let activated : List (ContactID × UserID) := k.filterMap (fun c => match s.doc? c with
      | some d =>
        if d.status != .active || (listed.contains c && (s.brief? c).isNone) then d.user.map (c, ·) else none
      | none => none)
    for (c, u) in activated do
      require (!activated.any (fun e => e.1 != c && e.2 == u)) .badRequest s!"{op}.3b"
        "two restored contacts would bind the same user"
      require (!s.briefs.any (fun e => e.1 != c && e.2.user == some u) &&
          !s.docs.any (fun e => e.1 != c && e.2.status == .active && e.2.user == some u)) .badRequest s!"{op}.3b"
        "a restored contact's user is bound to another contact"
    let s1 := k.foldl (fun acc c => match acc.doc? c with
      | some d => { acc with docs := put acc.docs c { d with status := .active } }
      | none => acc) s
    let s2 := listed.foldl (fun acc c => match acc.brief? c, acc.doc? c with
      | none, some d => mirrorRoles { acc with briefs := put acc.briefs c ({ user := d.user, roles := norm d.roles } : Brief) } c
      | _, _ => acc) s1
    pure { state := s2 }
  | st =>
    let users ← endingChecks p s caller k s!"{op}.4" s!"{op}.5"
    let s1 := k.foldl (fun acc c =>
      let acc := match acc.doc? c with
        | some d => { acc with docs := put acc.docs c { d with status := st } }
        | none => acc
      { acc with briefs := del acc.briefs c }) s
    let post := users.foldl revokeUser s1
    revokeChecks p s post s!"{op}.5"
    pure { state := withNotices s post k }

def deleteContact (p : Policy) (s : State) (caller : UserID) (c : ContactID) : Except Refusal Outcome := do
  let op := "deleteContact"
  check0 s caller op
  require (c != s.space) .badRequest s!"{op}.1" "the Space's own contact may not be deleted"
  let k := cascade s [c]
  require (k.all (fun c => (s.doc? c).isSome)) .other s!"{op}.2" "contact document does not exist"
  let users ← endingChecks p s caller k s!"{op}.3a" s!"{op}.3b"
  let s1 := k.foldl (fun acc c =>
    let acc := match acc.doc? c with
      | some d => if d.status == Status.deleted then acc else { acc with docs := put acc.docs c { d with status := .deleted } }
      | none => acc
    { acc with briefs := del acc.briefs c }) s
  let post := users.foldl revokeUser s1
  revokeChecks p s post s!"{op}.3b"
  pure { state := withNotices s post k }

/-- One operation by an authenticated caller. -/
def step (p : Policy) (s : State) (caller : UserID) : Op → Except Refusal Outcome
  | .createMember roles user id => create p s caller "createMember" true roles user id
  | .createContact roles user id => create p s caller "createContact" false roles user id
  | .ensureMember c user owner mode => ensureMember p s caller c user owner mode
  | .setRoles c add remove => setRoles p s caller c add remove
  | .editContact c => editContact p s caller c
  | .removeMember c => removeMember p s caller c
  | .archiveContact c => archiveContact p s caller c
  | .setStatus cs status => setStatus p s caller cs status
  | .deleteContact c => deleteContact p s caller c

/-- The state after one operation: a refusal changes nothing. -/
def exec (p : Policy) (s : State) (caller : UserID) (op : Op) : State :=
  match step p s caller op with
  | .ok o => o.state
  | .error _ => s

/-- The state after a sequence of operations (refused ones change nothing). -/
def execAll (p : Policy) (s : State) (calls : List (UserID × Op)) : State :=
  calls.foldl (fun acc c => exec p acc c.1 c.2) s

/-- The refusal of one operation, as (class, check), or `none` when allowed. -/
def refusal (p : Policy) (s : State) (caller : UserID) (op : Op) : Option (ErrorClass × String) :=
  match step p s caller op with
  | .ok _ => none
  | .error r => some (r.cls, r.check)

/-! ## REQ `projections-consistent`, as a computable check (not a proposition) -/

def allUsers (s : State) : List UserID :=
  dedup (s.spaceUsers ++ s.moduleUsers ++ s.userRecords.map (·.1))

def consistentFor (s : State) (u : UserID) : Bool :=
  let inSU := s.spaceUsers.contains u
  let inMU := s.moduleUsers.contains u
  let listed := match s.record? u with
    | some r => r.spaceIDs.contains s.space && (get? r.spaces s.space).isSome
    | none => false
  let binding := s.briefs.filter (fun p => p.2.user == some u)
  let item3 := !inSU ||
    (binding.length == 1 && (s.entry? u).any (fun e => binding.any (fun p => p.1 == e.contactID)))
  let item6 := match s.record? u with
    | some r => r.defaultSpace.all (fun d => r.spaceIDs.contains d)
    | none => true
  inSU == inMU && inSU == listed && item3 && item6

def consistentContact (s : State) (c : ContactID) : Bool :=
  match s.brief? c, s.doc? c with
  | some b, some d => b.user == d.user && d.status == .active
  | some _, none => false
  | none, _ => true

/-- Items 1-6 of REQ `projections-consistent`. -/
def consistent (s : State) : Bool :=
  (allUsers s).all (consistentFor s) && s.briefs.all (fun p => consistentContact s p.1)

end SpaceMembership
