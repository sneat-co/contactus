import Lean.Data.Json
import SpaceMembership.Fixture

/-!
# membership-oracle: the space-membership model as an executable reference

One JSON scenario per input line, one JSON answer per output line, computed by
the very definitions the `#guard` examples check (`SpaceMembership.step`). The
protocol is specified in `formal/README.md`; the harness codes against that.

Usage: `membership-oracle [FILE]` reads FILE, or stdin when no FILE is given.
Exit status 0 when every line was a valid scenario, 2 when any line was a
protocol error (`{"ok":false,"error":"bad-request: ..."}`), so a broken harness
cannot pass.
-/

open Lean SpaceMembership

/-! ## Encoding -/

def jStrs (l : List String) : Json := Json.arr (l.map Json.str).toArray
def jOpt (o : Option String) : Json := match o with
  | some x => Json.str x
  | none => Json.null

def statusName : Status → String
  | .active => "active"
  | .archived => "archived"
  | .deleted => "deleted"

def errorName : ErrorClass → String
  | .unauthorized => "Unauthorized"
  | .forbidden => "Forbidden"
  | .badRequest => "BadRequest"
  | .other => "Other"

def briefJ (b : Brief) : Json := Json.mkObj [("userID", jOpt b.user), ("roles", jStrs b.roles)]

def docJ (d : Doc) : Json := Json.mkObj [("userID", jOpt d.user), ("roles", jStrs d.roles),
  ("status", Json.str (statusName d.status)), ("children", jStrs d.children)]

def entryJ (e : SpaceEntry) : Json := Json.mkObj [("contactID", Json.str e.contactID), ("roles", jStrs e.roles)]

def recordJ (r : UserRecord) : Json := Json.mkObj [("spaceIDs", jStrs r.spaceIDs),
  ("spaces", Json.mkObj (r.spaces.map (fun p => (p.1, entryJ p.2)))),
  ("defaultSpace", jOpt r.defaultSpace)]

def noticeJ (n : Notice) : Json := Json.mkObj [("extension", Json.str n.extension),
  ("space", Json.str n.space), ("contact", Json.str n.contact), ("user", Json.str n.user)]

def stateJ (s : State) : Json := Json.mkObj [
  ("space", Json.str s.space),
  ("spaceUsers", jStrs s.spaceUsers),
  ("moduleUsers", jStrs s.moduleUsers),
  ("briefs", Json.mkObj (s.briefs.map (fun p => (p.1, briefJ p.2)))),
  ("docs", Json.mkObj (s.docs.map (fun p => (p.1, docJ p.2)))),
  ("userRecords", Json.mkObj (s.userRecords.map (fun p => (p.1, recordJ p.2)))),
  ("serverAssigned", jStrs s.serverAssigned),
  ("extensions", jStrs s.extensions),
  ("notices", Json.arr (s.notices.map noticeJ).toArray)]

/-! ## Decoding (strict: unknown keys are protocol errors) -/

def entries (what : String) (j : Json) : Except String (List (String × Json)) := do
  match j with
  | .obj kvs => pure (kvs.foldl (fun acc k v => acc ++ [(k, v)]) [])
  | _ => throw s!"{what}: object expected"

def onlyKeys (what : String) (j : Json) (allowed : List String) : Except String Unit := do
  for (k, _) in ← entries what j do
    if !allowed.contains k then throw s!"{what}: unknown key '{k}'"

/-- A present, non-null field. -/
def field? (j : Json) (k : String) : Option Json :=
  match j.getObjVal? k with
  | .ok v => if v.isNull then none else some v
  | .error _ => none

def strList (what : String) (j : Json) : Except String (List String) := do
  let a ← j.getArr? |>.mapError (fun _ => s!"{what}: array of strings expected")
  a.toList.mapM (fun x => x.getStr? |>.mapError (fun _ => s!"{what}: array of strings expected"))

def optStrs (j : Json) (k : String) : Except String (List String) :=
  match field? j k with
  | some v => strList k v
  | none => pure []

def optStr (j : Json) (k : String) : Except String (Option String) :=
  match field? j k with
  | some v => (some <$> v.getStr?) |>.mapError (fun _ => s!"{k}: string expected")
  | none => pure none

def reqStr (j : Json) (k : String) : Except String String := do
  match ← optStr j k with
  | some x => pure x
  | none => throw s!"missing string '{k}'"

def optBool (j : Json) (k : String) (d : Bool) : Except String Bool :=
  match field? j k with
  | some v => v.getBool? |>.mapError (fun _ => s!"{k}: boolean expected")
  | none => pure d

def parseBrief (j : Json) : Except String Brief := do
  onlyKeys "brief" j ["userID", "roles"]
  pure { user := ← optStr j "userID", roles := norm (← optStrs j "roles") }

def parseDocStatus (j : Json) : Except String Status := do
  match ← optStr j "status" with
  | none => pure .active
  | some x => match parseStatus x with
    | some st => pure st
    | none => throw s!"doc: unknown status '{x}'"

def parseDoc (j : Json) : Except String Doc := do
  onlyKeys "doc" j ["userID", "roles", "status", "children"]
  pure { user := ← optStr j "userID", roles := norm (← optStrs j "roles"),
         status := ← parseDocStatus j, children := dedup (← optStrs j "children") }

def parseEntry (j : Json) : Except String SpaceEntry := do
  onlyKeys "spaces entry" j ["contactID", "roles"]
  pure { contactID := ← reqStr j "contactID", roles := norm (← optStrs j "roles") }

def parseMap {β : Type} (what : String) (j : Json) (f : Json → Except String β) :
    Except String (List (String × β)) := do
  match field? j what with
  | none => pure []
  | some v => (← entries what v).mapM (fun p => do pure (p.1, ← f p.2))

def parseRecord (j : Json) : Except String UserRecord := do
  onlyKeys "user record" j ["spaceIDs", "spaces", "defaultSpace"]
  pure { spaceIDs := dedup (← optStrs j "spaceIDs"), spaces := ← parseMap "spaces" j parseEntry,
         defaultSpace := ← optStr j "defaultSpace" }

def parseNotice (j : Json) : Except String Notice := do
  onlyKeys "notice" j ["extension", "space", "contact", "user"]
  pure { extension := ← reqStr j "extension", space := ← reqStr j "space",
         contact := ← reqStr j "contact", user := ← reqStr j "user" }

def parseState (j : Json) : Except String State := do
  onlyKeys "state" j ["space", "spaceUsers", "moduleUsers", "briefs", "docs", "userRecords",
    "serverAssigned", "extensions", "notices"]
  let notices ← match field? j "notices" with
    | none => pure []
    | some v => do
      let a ← v.getArr? |>.mapError (fun _ => "notices: array expected")
      a.toList.mapM parseNotice
  pure { space := (← optStr j "space").getD "S"
         spaceUsers := dedup (← optStrs j "spaceUsers")
         moduleUsers := dedup (← optStrs j "moduleUsers")
         briefs := ← parseMap "briefs" j parseBrief
         docs := ← parseMap "docs" j parseDoc
         userRecords := ← parseMap "userRecords" j parseRecord
         serverAssigned := norm (← optStrs j "serverAssigned")
         extensions := dedup (← optStrs j "extensions")
         notices := notices }

def parsePolicy (j : Json) : Except String Policy := do
  onlyKeys "policy" j ["lastOwnerMayStepDown", "contributorManages", "contributorEndsGrantors", "ownerFlagBy", "actOnHigherRank",
    "endingByStatusOrDelete", "memberLabelBy", "removeUnbindsDocument"]
  let d := Policy.today
  let ownerFlagBy ← match ← optStr j "ownerFlagBy" with
    | none => pure d.ownerFlagBy
    | some "manager" => pure .manager
    | some "grantorNotSelf" => pure .grantorNotSelf
    | some x => throw s!"policy.ownerFlagBy: unknown value '{x}'"
  let ending ← match ← optStr j "endingByStatusOrDelete" with
    | none => pure d.endingByStatusOrDelete
    | some "refuse" => pure .refuse
    | some "revokeAccess" => pure .revokeAccess
    | some x => throw s!"policy.endingByStatusOrDelete: unknown value '{x}'"
  let memberLabelBy ← match ← optStr j "memberLabelBy" with
    | none => pure d.memberLabelBy
    | some "anySpaceUser" => pure .anySpaceUser
    | some "managerOrSelf" => pure .managerOrSelf
    | some x => throw s!"policy.memberLabelBy: unknown value '{x}'"
  pure { lastOwnerMayStepDown := ← optBool j "lastOwnerMayStepDown" d.lastOwnerMayStepDown
         contributorManages := ← optBool j "contributorManages" d.contributorManages
         contributorEndsGrantors := ← optBool j "contributorEndsGrantors" d.contributorEndsGrantors
         ownerFlagBy := ownerFlagBy
         actOnHigherRank := ← optBool j "actOnHigherRank" d.actOnHigherRank
         endingByStatusOrDelete := ending
         memberLabelBy := memberLabelBy
         removeUnbindsDocument := ← optBool j "removeUnbindsDocument" d.removeUnbindsDocument }

/-- One op object: the caller and the operation. Values the model's *request*
checks judge (`by`, `status`, empty `add`/`remove`/`contacts`) are passed through,
so they come back as model `BadRequest`, not as protocol errors. -/
def parseCall (j : Json) : Except String (UserID × Op) := do
  let op ← reqStr j "op"
  let caller ← reqStr j "caller"
  let keys (ks : List String) := onlyKeys op j (["op", "caller"] ++ ks)
  match op with
  | "createMember" | "createContact" =>
    keys ["roles", "user", "id"]
    let roles ← optStrs j "roles"
    let user ← optStr j "user"
    let id ← optStr j "id"
    pure (caller, if op == "createMember" then .createMember roles user id else .createContact roles user id)
  | "ensureMember" =>
    keys ["contact", "user", "owner", "by"]
    pure (caller, .ensureMember (← reqStr j "contact") (← optStr j "user") (← optBool j "owner" false)
      ((← optStr j "by").getD ""))
  | "setRoles" =>
    keys ["contact", "add", "remove"]
    pure (caller, .setRoles (← reqStr j "contact") (← optStrs j "add") (← optStrs j "remove"))
  | "editContact" => keys ["contact"]; pure (caller, .editContact (← reqStr j "contact"))
  | "removeMember" => keys ["contact"]; pure (caller, .removeMember (← reqStr j "contact"))
  | "archiveContact" => keys ["contact"]; pure (caller, .archiveContact (← reqStr j "contact"))
  | "setStatus" =>
    keys ["contacts", "status"]
    pure (caller, .setStatus (← optStrs j "contacts") ((← optStr j "status").getD ""))
  | "deleteContact" => keys ["contact"]; pure (caller, .deleteContact (← reqStr j "contact"))
  | other => throw s!"unknown op '{other}'"

/-! ## Scenarios -/

def resultJ (r : Except Refusal Outcome) (before : State) : Json :=
  match r with
  | .ok o =>
    let base := [("ok", Json.bool true), ("state", stateJ o.state)]
    Json.mkObj (match o.newContact with
      | some c => base ++ [("newContact", Json.str c)]
      | none => base)
  | .error e => Json.mkObj [("ok", Json.bool false), ("error", Json.str (errorName e.cls)),
      ("check", Json.str e.check), ("reason", Json.str e.reason), ("state", stateJ before)]

def handle (j : Json) : Except String Json := do
  onlyKeys "scenario" j ["policy", "fixture", "ops"]
  let p ← match field? j "policy" with
    | some v => parsePolicy v
    | none => pure Policy.today
  let s0 ← match field? j "fixture" with
    | none => pure fixture
    | some (.str "standard") => pure fixture
    | some (.str other) => throw s!"unknown fixture '{other}'"
    | some v => parseState v
  let ops ← match field? j "ops" with
    | some v => v.getArr? |>.mapError (fun _ => "ops: array expected")
    | none => throw "missing 'ops'"
  let mut s := s0
  let mut results : Array Json := #[]
  for o in ops do
    let (caller, op) ← parseCall o
    match op with
    | .createMember _ _ (some c) | .createContact _ _ (some c) =>
      if taken s c then throw s!"id '{c}' is already a contact in the state"
    | _ => pure ()
    let r := step p s caller op
    results := results.push (resultJ r s)
    match r with
    | .ok out => s := out.state
    | .error _ => pure ()
  pure (Json.mkObj [("ok", Json.bool true), ("initialState", stateJ s0), ("results", Json.arr results)])

partial def loop (input : IO.FS.Stream) (stdout : IO.FS.Stream) (bad : Nat) : IO Nat := do
  let line ← input.getLine
  if line.isEmpty then return bad
  let line := line.trimAscii.toString
  if line.isEmpty then loop input stdout bad else
  let out := match Json.parse line >>= handle with
    | .ok j => (j, bad)
    | .error msg => (Json.mkObj [("ok", Json.bool false), ("error", Json.str s!"bad-request: {msg}")], bad + 1)
  stdout.putStrLn out.1.compress
  loop input stdout out.2

def main (args : List String) : IO UInt32 := do
  let stdout ← IO.getStdout
  let input ← match args with
    | [] => IO.getStdin
    | [path] => pure (IO.FS.Stream.ofHandle (← IO.FS.Handle.mk path .read))
    | _ => do
      IO.eprintln "usage: membership-oracle [FILE]"
      return 2
  let bad ← loop input stdout 0
  stdout.flush
  return if bad == 0 then 0 else 2
