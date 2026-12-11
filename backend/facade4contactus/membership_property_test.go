package facade4contactus

// Property tests of the space-membership rules on production alone (no
// model): seeded random op sequences over the Feature's fixture, with these
// properties checked after every op.
//
//   - never-empty-space (REQ never-empty-space): spaceUsers is never empty.
//   - projections-consistent (REQ projections-consistent), the items production
//     claims: 1 (spaceUsers = moduleUsers), 2 (spaceUsers = users whose record
//     lists S), 4 (a contact's document and brief bind the same user) and 6
//     (defaultSpace is one of spaceIDs). Items 3 and 5 are known to break on
//     origin/main (F4 and F11); their violations are counted and attributed,
//     and an unattributed one fails.
//   - no-self-elevation (REQ authority-roles-need-a-grantor): an allowed op
//     never adds an authority-conferring role to the caller's own briefs.
//     ensureMember's `owner` is exempt: today's policy lets a manager mint
//     owners, themself included (finding F1, Open Question 2).
//   - refused-op-writes-nothing: a refused op commits no transaction write and
//     leaves every stored record byte-for-byte as it was.
//   - repeated-remove: removeMember repeated at once by the same caller is
//     refused, or allowed and changes nothing (no state change, no notice).
//
// A violation is tolerated only when it is attributed to a finding by an exact
// trigger (see attributeViolation); anything else fails.

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
)

var authorityRoles = []string{"owner", "admin", "creator", "contributor"}

// rawSnapshot is every stored record the projection knows about, serialized
// whole (authority epochs, versions and timestamps included), plus the
// authority-event writes the commit tracker saw.
func (w *membershipWorld) rawSnapshot() map[string]string {
	w.t.Helper()
	ctx := context.Background()
	snap := map[string]string{}
	put := func(key string, r record.Record) {
		if err := w.db.Get(ctx, r); err != nil {
			if record.IsNotFound(err) {
				snap[key] = "<absent>"
				return
			}
			w.t.Fatalf("snapshot %s: %v", key, err)
		}
		b, err := json.Marshal(r.Data())
		if err != nil {
			w.t.Fatalf("snapshot %s: %v", key, err)
		}
		snap[key] = string(b)
	}
	put("space", dbo4spaceus.NewSpaceEntry(w.spaceID).Record)
	put("module", dal4contactus.NewContactusSpaceEntry(w.spaceID).Record)
	for _, id := range w.contacts {
		put("contact/"+id, dal4contactus.NewContactEntry(w.spaceID, id).Record)
	}
	for _, id := range w.users {
		put("user/"+id, dbo4userus.NewUserEntry(id).Record)
	}
	return snap
}

func diffSnapshots(before, after map[string]string) (diffs []string) {
	get := func(m map[string]string, k string) string {
		if v, ok := m[k]; ok {
			return v
		}
		return "<absent>" // a key the projection learned of during the op
	}
	for _, k := range unionKeys(before, after) {
		if get(before, k) != get(after, k) {
			diffs = append(diffs, k)
		}
	}
	return diffs
}

// authorityHeldBy is the authority-conferring roles on the briefs that bind
// user.
func authorityHeldBy(s mState, user string) (roles []string) {
	for _, b := range s.Briefs {
		if strOrEmpty(b.UserID) != user {
			continue
		}
		for _, r := range b.Roles {
			if slices.Contains(authorityRoles, r) && !slices.Contains(roles, r) {
				roles = append(roles, r)
			}
		}
	}
	slices.Sort(roles)
	return roles
}

// projectionViolations checks REQ projections-consistent, item by item.
func projectionViolations(s mState) map[int][]string {
	v := map[int][]string{}
	users := sortedSet(append(append(append([]string{}, s.SpaceUsers...), s.ModuleUsers...), unionKeys(s.UserRecords, map[string]mUserRecord{})...))
	for _, u := range users {
		inSU, inMU := slices.Contains(s.SpaceUsers, u), slices.Contains(s.ModuleUsers, u)
		rec, hasRec := s.UserRecords[u]
		_, hasEntry := rec.Spaces[modelSpaceID]
		listed := hasRec && slices.Contains(rec.SpaceIDs, modelSpaceID) && hasEntry
		if inSU != inMU {
			v[1] = append(v[1], u)
		}
		if inSU != listed {
			v[2] = append(v[2], u)
		}
		if inSU {
			var binding []string
			for id, b := range s.Briefs {
				if strOrEmpty(b.UserID) == u {
					binding = append(binding, id)
				}
			}
			if len(binding) != 1 || !hasEntry || rec.Spaces[modelSpaceID].ContactID != binding[0] {
				v[3] = append(v[3], u)
			}
		}
		if hasRec && rec.DefaultSpace != nil && !slices.Contains(rec.SpaceIDs, *rec.DefaultSpace) {
			v[6] = append(v[6], u)
		}
	}
	for id, b := range s.Briefs {
		if d, ok := s.Docs[id]; ok && strOrEmpty(d.UserID) != strOrEmpty(b.UserID) {
			v[4] = append(v[4], id)
		}
		if d, ok := s.Docs[id]; !ok || d.Status != "active" {
			v[5] = append(v[5], id)
		}
	}
	for k := range v {
		slices.Sort(v[k])
	}
	return v
}

// violation is one property failure after one op.
type violation struct {
	property string
	detail   string
}

// attributeViolation names the finding an exact trigger explains, or "".
//
//   - projections-consistent item 3 (a Space user without exactly one brief
//     that their record names): F9 when the op created a second contact
//     bound to that user; F3 / F11 when the op re-created a brief that binds
//     the user a second time; F4 when the op ended a holder's contact by
//     deleteContact/setStatus and the user was bound by it; M3 when that
//     contact was no longer a holder (archived first: the Feature's own text
//     lets it be ended without revoking access). Carried-over violations
//     (present before the op) are not re-counted.
//   - item 5 (a brief for a non-active or missing document): F11 when this op
//     was a contact edit that created the brief.
//   - no-self-elevation: F13 when a self-join bound the caller to a contact
//     (or record) that already carried the role (the model refuses at 5a);
//     F3 when the roles came with a brief setStatus(active)
//     re-created; F11 when update_contact re-created it; F9 when the op
//     created a contact bound to the caller.
func attributeViolation(pre, post mState, op mOp, v violation) string {
	switch v.property {
	case "projections-consistent/3":
		if (op.Op == "createMember" || op.Op == "createContact") && op.User == v.detail {
			return "F9" // a second brief binds the user
		}
		if id := recreatedBriefFor(pre, post, op, v.detail); id != "" {
			return id // a re-created brief now binds the user a second time
		}
		if op.Op == "deleteContact" || (op.Op == "setStatus" && op.Status != "active") {
			contacts := []string{op.Contact}
			if op.Op == "setStatus" {
				contacts = op.Contacts
			}
			for _, c := range cascadeOf(pre, contacts) {
				b, hasB := pre.Briefs[c]
				d := pre.Docs[c]
				if (hasB && strOrEmpty(b.UserID) == v.detail) || strOrEmpty(d.UserID) == v.detail {
					if (hasB && slices.Contains(b.Roles, "member")) || (d.Status == "active" && slices.Contains(d.Roles, "member")) {
						return "F4"
					}
					return "M3"
				}
			}
		}
	case "projections-consistent/5":
		_, had := pre.Briefs[v.detail]
		_, has := post.Briefs[v.detail]
		if !had && has && (op.Op == "setRoles" || op.Op == "editContact") && op.Contact == v.detail {
			return "F11"
		}
	case "no-self-elevation":
		// F13 (listed since the Feature's check 5a): a self-join acquires
		// the authority roles already on the contact or the user's record.
		// The property reads briefs, so the role must have been on the
		// target's brief before the join, and that brief must bind the caller
		// after it.
		if r := (&stepRecord{pre: pre, op: op}); f13Candidate(r) && op.User == op.Caller {
			gained := v.detail[strings.LastIndex(v.detail, " ")+1:]
			preBrief, hadBrief := pre.Briefs[op.Contact]
			postBrief, hasBrief := post.Briefs[op.Contact]
			if hadBrief && hasBrief && slices.Contains(preBrief.Roles, gained) && strOrEmpty(postBrief.UserID) == op.Caller {
				return "F13"
			}
		}
		for id, b := range post.Briefs {
			if strOrEmpty(b.UserID) != op.Caller {
				continue
			}
			if _, had := pre.Briefs[id]; had {
				continue
			}
			switch {
			case op.Op == "setStatus" && op.Status == "active" && slices.Contains(op.Contacts, id):
				return "F3"
			case (op.Op == "setRoles" || op.Op == "editContact") && op.Contact == id:
				return "F11"
			case (op.Op == "createMember" || op.Op == "createContact") && op.ID == id && op.User == op.Caller:
				return "F9"
			}
		}
	}
	return ""
}

// recreatedBriefFor names the finding when this op re-created a brief, from
// its document, that binds user: F3 for setStatus(active), F11 for a contact
// edit.
func recreatedBriefFor(pre, post mState, op mOp, user string) string {
	for id, b := range post.Briefs {
		if _, had := pre.Briefs[id]; had || strOrEmpty(b.UserID) != user {
			continue
		}
		switch {
		case op.Op == "setStatus" && op.Status == "active" && slices.Contains(op.Contacts, id):
			return "F3"
		case (op.Op == "setRoles" || op.Op == "editContact") && op.Contact == id:
			return "F11"
		}
	}
	return ""
}

// checkProperties checks one step. With ambiguous set (the step's outcome can
// depend on Go's lookup of a double-bound user, see ambiguousLookup),
// no-self-elevation is not checked: which of the caller's briefs Go read is
// unknown.
func checkProperties(w *membershipWorld, pre mState, preSnap map[string]string, op mOp, g goStep, post mState, ambiguous bool) (out []violation) {
	if len(post.SpaceUsers) == 0 {
		out = append(out, violation{"never-empty-space", "spaceUsers is empty"})
	}
	before := projectionViolations(pre)
	for item, subjects := range projectionViolations(post) {
		for _, s := range subjects {
			if slices.Contains(before[item], s) {
				continue // carried over from an earlier op
			}
			out = append(out, violation{fmt.Sprintf("projections-consistent/%d", item), s})
		}
	}
	if g.class == classOK && (op.Op != "ensureMember" || !op.Owner) && !ambiguous {
		was, now := authorityHeldBy(pre, op.Caller), authorityHeldBy(post, op.Caller)
		for _, r := range now {
			if !slices.Contains(was, r) {
				out = append(out, violation{"no-self-elevation", op.Caller + " gained " + r})
			}
		}
	}
	if g.class != classOK {
		if len(g.committed) > 0 {
			out = append(out, violation{"refused-op-writes-nothing", "committed writes: " + strings.Join(g.committed, ", ")})
		}
		if d := diffSnapshots(preSnap, w.rawSnapshot()); len(d) > 0 {
			out = append(out, violation{"refused-op-writes-nothing", "records changed: " + strings.Join(d, ", ")})
		}
		if len(g.notices) > 0 {
			out = append(out, violation{"refused-op-writes-nothing", fmt.Sprintf("notices: %v", g.notices)})
		}
	}
	return out
}

func TestMembershipProperty(t *testing.T) {
	requireMembershipSuite(t) // the suite's one switch; the oracle itself is not used here
	seed, cases := membershipSettings(t)
	t.Logf("seed=%d cases=%d (rerun with MEMBERSHIP_SEED=%d MEMBERSHIP_CASES=%d)", seed, cases, seed, cases)
	rng := rand.New(rand.NewPCG(seed^0x5bd1e995, seed))

	checked := map[string]int{}
	skipped := map[string]int{} // steps whose outcome can depend on an ambiguous lookup
	attributed := map[string]int{}
	examples := map[string]string{}
	var failures []string
	steps, repeats := 0, 0
	for i := range cases {
		fixture := randomFixture(rng)
		gen := newMembershipOpGenerator(rng, i)
		w := seedMembershipDB(t, fixture)
		var ops []mOp
		n := 1 + rng.IntN(10)
		for range n {
			pre := w.project()
			op := gen.next(pre)
			run := func(op mOp, pre mState) (goStep, mState) {
				preSnap := w.rawSnapshot()
				g := w.runOp(op)
				post := stateWithNotices(w.project(), g.notices)
				ops = append(ops, op)
				steps++
				ambiguous := ambiguousLookup(pre, op) != ""
				for _, p := range []string{"never-empty-space", "projections-consistent", "no-self-elevation", "refused-op-writes-nothing"} {
					if p == "no-self-elevation" && ambiguous {
						skipped[p]++
						continue
					}
					checked[p]++
				}
				for _, v := range checkProperties(w, pre, preSnap, op, g, post, ambiguous) {
					var parts []string
					for _, o := range ops {
						parts = append(parts, o.String())
					}
					if id := attributeViolation(pre, post, op, v); id != "" {
						key := v.property + " (" + id + ")"
						if attributed[key] == 0 {
							examples[key] = fmt.Sprintf("%s after %s; sequence from the fixture: [%s]", v.detail, op, strings.Join(parts, ","))
							t.Logf("first %s: %s", key, examples[key])
						}
						attributed[key]++
						continue
					}
					msg := fmt.Sprintf("%s: %s after %s (go: %s %s)\n  sequence from the fixture: [%s]", v.property, v.detail, op, g.class, g.err, strings.Join(parts, ","))
					failures = append(failures, msg)
					if len(failures) <= 10 {
						t.Error(msg)
					}
				}
				return g, post
			}
			g, post := run(op, pre)
			if ambiguousLookup(pre, op) != "" {
				// The step's outcome is not deterministic: its lookup-free
				// properties were checked; the sequence ends here so later
				// steps do not vary between runs.
				if op.Op == "removeMember" {
					skipped["repeated-remove"]++
				}
				break
			}
			if op.Op == "removeMember" && g.class != classPanic {
				// repeated-remove: the same call again, at once.
				repeats++
				checked["repeated-remove"]++
				preSnap := w.rawSnapshot()
				g2 := w.runOp(op)
				again := stateWithNotices(w.project(), g2.notices)
				ops = append(ops, op)
				steps++
				var problems []string
				switch g2.class {
				case classOK:
					if d := diffStates(stateWithNotices(post, nil), again); len(d) > 0 {
						problems = append(problems, "was allowed and changed "+strings.Join(d, "; "))
					}
				case classPanic, classOther:
					problems = append(problems, fmt.Sprintf("failed with %s: %s", g2.class, g2.err))
				}
				// Allowed or refused, the repeat is a no-op: no committed
				// write, every stored record byte-identical, no notice.
				if len(g2.committed) > 0 {
					problems = append(problems, "committed writes: "+strings.Join(g2.committed, ", "))
				}
				if d := diffSnapshots(preSnap, w.rawSnapshot()); len(d) > 0 {
					problems = append(problems, "records changed: "+strings.Join(d, ", "))
				}
				if len(g2.notices) > 0 {
					problems = append(problems, fmt.Sprintf("notified %v", g2.notices))
				}
				for _, p := range problems {
					msg := fmt.Sprintf("repeated-remove: the repeat of %s %s", op, p)
					failures = append(failures, msg)
					t.Error(msg)
				}
			}
		}
		w.close()
	}
	t.Logf("properties: %d sequences, %d steps (%d repeated removes); checks %v; attributed violations %v; unattributed %d; not checked (ambiguous lookup) %v",
		cases, steps, repeats, checked, attributed, len(failures), skipped)
	recordMembershipEvidence(t, "properties", map[string]any{
		"outcome":                outcomeOf(len(failures) > 0),
		"generator":              "seeded random op sequences over the fixture's users and contacts (membershipOpGenerator), production only",
		"seed":                   seed,
		"sequences":              cases,
		"steps":                  steps,
		"checks":                 checked,
		"notCheckedAmbiguous":    skipped,
		"exclusionRule":          "no-self-elevation and repeated-remove are not checked on a step whose outcome can depend on Go's lookup of a user two briefs bind (ambiguousLookup; finding M1); every other property is, and the sequence ends after that step",
		"attributedViolations":   attributed,
		"unattributedViolations": failures,
		"claimedProjectionItems": []int{1, 2, 4, 6},
		"attributedOnlyItems":    map[string]string{"3": "F4, M3", "5": "F11"},
	})
}
