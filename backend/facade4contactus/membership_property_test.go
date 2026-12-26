package facade4contactus

// Property tests of the space-membership rules on production alone (no
// model): seeded random op sequences over the Feature's fixture, with these
// properties checked after every op.
//
//   - never-empty-space (REQ never-empty-space): spaceUsers is never empty.
//   - keeps-an-owner (REQ last-owner-stays): no op takes the Space from having
//     an owner to having none.
//   - record-mirrors-roles (REQ user-record-mirrors-roles): the user record of
//     every Space user carries the roles of the brief it names.
//   - projections-consistent (REQ projections-consistent), items 1 to 6.
//   - no-self-elevation (REQ authority-roles-need-a-grantor): an allowed op
//     never adds an authority-conferring role to the caller's own briefs.
//     ensureMember's `owner` is exempt: today's policy lets a manager mint
//     owners, themself included (finding F1, Open Question 2).
//   - refused-op-writes-nothing: a refused op commits no transaction write and
//     leaves every stored record byte-for-byte as it was.
//   - repeated-remove: removeMember repeated at once by the same caller is
//     refused, or allowed and changes nothing (no state change, no notice).
//
// Every violation fails. (Until the membership fixes, violations of items 3
// and 5 and of no-self-elevation were attributed to findings F3, F4, F9,
// F11, F13 and M3; those are fixed, so nothing is attributed.)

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

// multiplyBound lists the users more than one contact binds, through its
// brief or its active document (REQ one-binding-per-user; an archived or
// deleted document binds nobody).
func multiplyBound(s mState) []string {
	by := map[string]map[string]bool{}
	bind := func(u *string, contactID string) {
		if u == nil || *u == "" {
			return
		}
		if by[*u] == nil {
			by[*u] = map[string]bool{}
		}
		by[*u][contactID] = true
	}
	for id, b := range s.Briefs {
		bind(b.UserID, id)
	}
	for id, d := range s.Docs {
		if d.Status == "active" {
			bind(d.UserID, id)
		}
	}
	var users []string
	for u, contacts := range by {
		if len(contacts) > 1 {
			users = append(users, u)
		}
	}
	slices.Sort(users)
	return users
}

// ownersOf counts the briefs with owner that bind a Space user.
func ownersOf(s mState) (n int) {
	for _, b := range s.Briefs {
		if slices.Contains(b.Roles, "owner") && slices.Contains(s.SpaceUsers, strOrEmpty(b.UserID)) {
			n++
		}
	}
	return n
}

// unmirroredUsers are the Space users whose record's roles are not those of
// the brief of the contact it names (member, when the brief has none).
func unmirroredUsers(s mState) (users []string) {
	for _, u := range s.SpaceUsers {
		entry, ok := s.UserRecords[u].Spaces[modelSpaceID]
		brief := s.Briefs[entry.ContactID]
		if !ok || strOrEmpty(brief.UserID) != u {
			continue
		}
		want := brief.Roles
		if len(want) == 0 {
			want = []string{"member"}
		}
		if !slices.Equal(sortedSet(want), sortedSet(entry.Roles)) {
			users = append(users, u)
		}
	}
	return users
}

// violation is one property failure after one op.
type violation struct {
	property string
	detail   string
}

// checkProperties checks one step. With ambiguous set (the step's outcome can
// depend on Go's lookup of a double-bound user, see ambiguousLookup),
// no-self-elevation is not checked: which of the caller's briefs Go read is
// unknown.
func checkProperties(w *membershipWorld, pre mState, preSnap map[string]string, op mOp, g goStep, post mState, ambiguous bool) (out []violation) {
	if len(post.SpaceUsers) == 0 {
		out = append(out, violation{"never-empty-space", "spaceUsers is empty"})
	}
	if ownersOf(pre) > 0 && ownersOf(post) == 0 {
		out = append(out, violation{"keeps-an-owner", "the last owner went"})
	}
	unmirrored := unmirroredUsers(pre)
	for _, u := range unmirroredUsers(post) {
		if !slices.Contains(unmirrored, u) {
			out = append(out, violation{"record-mirrors-roles", u + "'s record differs from their brief"})
		}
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
	boundBefore := multiplyBound(pre)
	for _, u := range multiplyBound(post) {
		if !slices.Contains(boundBefore, u) {
			out = append(out, violation{"one-binding-per-user", u + " is bound by more than one contact"})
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
				for _, p := range []string{"never-empty-space", "keeps-an-owner", "record-mirrors-roles", "projections-consistent", "one-binding-per-user", "no-self-elevation", "refused-op-writes-nothing"} {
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
	t.Logf("properties: %d sequences, %d steps (%d repeated removes); checks %v; violations %d; not checked (ambiguous lookup) %v",
		cases, steps, repeats, checked, len(failures), skipped)
	recordMembershipEvidence(t, "properties", map[string]any{
		"outcome":                outcomeOf(len(failures) > 0),
		"generator":              "seeded random op sequences over the fixture's users and contacts (membershipOpGenerator), production only",
		"seed":                   seed,
		"sequences":              cases,
		"steps":                  steps,
		"checks":                 checked,
		"notCheckedAmbiguous":    skipped,
		"exclusionRule":          "no-self-elevation and repeated-remove are not checked on a step whose outcome can depend on Go's lookup of a user two briefs bind (ambiguousLookup; finding M1); every other property is, and the sequence ends after that step",
		"violations":             failures,
		"claimedProjectionItems": []int{1, 2, 3, 4, 5, 6},
	})
}
