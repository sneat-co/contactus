import SpaceMembership.Model

/-!
# The Feature's fixture

Space `S` (a group Space): owner A (`cA`), owner A2 (`cA2`), admin B (`cB`),
contributor E (`cE`), member C (`cC`), outsider D (record without `S`), and
`cK` bound to no user. Every document is `active`, matches its brief and has no
children; `serverAssigned` and `extensions` are empty; nobody has a
`defaultSpace`.
-/

namespace SpaceMembership

/-- One fixture contact: document, brief and (for a bound user) the record entry. -/
def fixtureContacts : List (ContactID × Option UserID × List Role) :=
  [ ("cA", some "A", norm ["member", "creator", "owner", "contributor"]),
    ("cA2", some "A2", norm ["member", "owner"]),
    ("cB", some "B", norm ["member", "admin"]),
    ("cE", some "E", norm ["member", "contributor"]),
    ("cC", some "C", norm ["member"]),
    ("cK", none, norm ["member"]) ]

def fixtureRecord (u : UserID) : UserRecord :=
  match fixtureContacts.find? (fun x => x.2.1 == some u) with
  | some (c, _, rs) => { spaceIDs := ["S"], spaces := [("S", { contactID := c, roles := rs })] }
  | none => {}

def fixture : State :=
  { space := "S"
    spaceUsers := ["A", "A2", "B", "E", "C"]
    moduleUsers := ["A", "A2", "B", "E", "C"]
    briefs := fixtureContacts.map (fun x => (x.1, ({ user := x.2.1, roles := x.2.2 } : Brief)))
    docs := fixtureContacts.map (fun x => (x.1, ({ user := x.2.1, roles := x.2.2 } : Doc)))
    userRecords := ["A", "A2", "B", "E", "C", "D"].map (fun u => (u, fixtureRecord u)) }

end SpaceMembership
