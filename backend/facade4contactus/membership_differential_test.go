package facade4contactus

// Differential conformance test: the real Contactus facades against the
// executable Lean model of spec/features/space-membership (formal/,
// membership-oracle). It is evidence that Go agrees with the model on the
// inputs tried, under today's policy only (production has no policy switches;
// the non-default branches are model-only). It is not a proof.
//
// How a step is compared: Go applies the op to its DB first; the model is then
// asked the same op on Go's own pre-state (the projected state as an explicit
// fixture), and the two answers are compared in full: the error class (Go has
// no check numbers) and the whole projected state, including this step's
// departure notices. Asking from Go's pre-state lets a sequence continue past
// a known divergence and makes every mismatch a one-step repro (state, op).
//
// A mismatch is tolerated only when one of the rules in membershipDivergences
// fires: each rule is a known finding (formal/PILOT.md) with a trigger and an
// exact computation of what Go does instead. Anything else fails as
// unexplained. Hand-written acceptance cases pin the complete state on both
// sides, and fail if a pinned divergence stops diverging.
//
// Run (from backend/):
//
//	(cd ../formal && lake build membership-oracle)
//	CONTACTUS_MEMBERSHIP_ORACLE=$PWD/../formal/.lake/build/bin/membership-oracle \
//	MEMBERSHIP_SEED=1 MEMBERSHIP_CASES=300 \
//	go test ./facade4contactus -run 'Differential|Property' -count=1 -v

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Steps and their comparison.

// stepRecord is one op run on Go, with the oracle questions it needs.
type stepRecord struct {
	pre    mState
	op     mOp
	goStep goStep
	post   mState // Go's projected post-state with this step's notices

	main         int // index of the main oracle scenario
	shadow       int // index of the rule's shadow scenario, -1 if none
	answer       mResult
	shadowAnswer *mResult
}

// verdict is the comparison of one step.
type verdict struct {
	agree      bool
	divergence string   // finding id of the rule that explained a mismatch
	diffs      []string // why Go and the model disagree (empty when agree)
}

func compareStep(r *stepRecord) verdict {
	diffs := []string{}
	if r.answer.class() != r.goStep.class {
		diffs = append(diffs, fmt.Sprintf("class: model %s (%s %s), go %s (%s)", r.answer.class(), r.answer.Check, r.answer.Reason, r.goStep.class, r.goStep.err))
	}
	if r.answer.State == nil {
		diffs = append(diffs, "model answer has no state")
	} else {
		diffs = append(diffs, diffStates(*r.answer.State, r.post)...)
	}
	if len(diffs) == 0 {
		return verdict{agree: true}
	}
	for _, rule := range membershipDivergences {
		if !rule.applies(r) {
			continue
		}
		wantClass, wantState, ok := rule.expectGo(r)
		if !ok {
			continue
		}
		if wantClass == r.goStep.class && len(diffStates(wantState, r.post)) == 0 {
			return verdict{divergence: rule.id, diffs: diffs}
		}
	}
	return verdict{diffs: diffs}
}

// ---------------------------------------------------------------------------
// Known divergences on origin/main, as exact rules.

// divergenceRule explains one kind of mismatch. applies is the trigger, over
// the step and the model's answer; expectGo computes Go's exact class and
// post-state (ok=false when the rule cannot compute it for this step). A
// mismatch is explained only when Go equals that computation in full.
type divergenceRule struct {
	id       string
	summary  string
	applies  func(r *stepRecord) bool
	shadow   func(r *stepRecord) *mScenario // an extra oracle question the rule needs, or nil
	expectGo func(r *stepRecord) (class string, state mState, ok bool)
}

const phantomUser = "ZZphantom"

var membershipDivergences = []divergenceRule{
	{
		id:      "F9",
		summary: "createMember/createContact naming a user: the model refuses (BadRequest .0a); Go binds that user to the new contact",
		applies: func(r *stepRecord) bool {
			return (r.op.Op == "createMember" || r.op.Op == "createContact") && r.op.User != "" &&
				r.answer.Error == classBadRequest && strings.HasSuffix(r.answer.Check, ".0a")
		},
		// The model's answer to the same request without the user.
		shadow: func(r *stepRecord) *mScenario {
			if (r.op.Op != "createMember" && r.op.Op != "createContact") || r.op.User == "" {
				return nil
			}
			op := r.op
			op.User = ""
			sc := stepScenario(r.pre, op)
			return &sc
		},
		expectGo: func(r *stepRecord) (string, mState, bool) {
			if r.shadowAnswer == nil || r.shadowAnswer.State == nil {
				return "", mState{}, false
			}
			s := r.shadowAnswer.State.clone()
			if r.shadowAnswer.OK {
				id := r.shadowAnswer.NewContact
				d, b := s.Docs[id], s.Briefs[id]
				d.UserID, b.UserID = sp(r.op.User), sp(r.op.User)
				s.Docs[id], s.Briefs[id] = d, b
			}
			return r.shadowAnswer.class(), s, true
		},
	},
	{
		id:      "F10",
		summary: "ensureMember binding a user another contact's document still binds: the model refuses (BadRequest .7); Go looks only at briefs",
		applies: func(r *stepRecord) bool {
			return r.op.Op == "ensureMember" && r.op.User != "" && r.answer.Check == "ensureMember.7" && len(docOnlyBindings(r.pre, r.op.Contact, r.op.User)) > 0
		},
		// The model on a pre-state where those documents bind nobody.
		shadow: func(r *stepRecord) *mScenario {
			if r.op.Op != "ensureMember" || r.op.User == "" || f13Candidate(r) {
				return nil // F13's shadow clears these bindings too
			}
			ids := docOnlyBindings(r.pre, r.op.Contact, r.op.User)
			if len(ids) == 0 {
				return nil
			}
			pre := r.pre.clone()
			for _, id := range ids {
				d := pre.Docs[id]
				d.UserID = nil
				pre.Docs[id] = d
			}
			sc := stepScenario(pre, r.op)
			return &sc
		},
		expectGo: func(r *stepRecord) (string, mState, bool) {
			if r.shadowAnswer == nil || r.shadowAnswer.State == nil || f13Candidate(r) {
				return "", mState{}, false
			}
			s := r.shadowAnswer.State.clone()
			for _, id := range docOnlyBindings(r.pre, r.op.Contact, r.op.User) {
				d := s.Docs[id]
				d.UserID = sp(r.op.User)
				s.Docs[id] = d
			}
			return r.shadowAnswer.class(), s, true
		},
	},
	{
		id:      "F13",
		summary: "a self-join onto a contact (or by a user record) carrying an authority-conferring role: the model refuses (Forbidden .5a); Go has no such check, binds the user and keeps the roles",
		applies: func(r *stepRecord) bool {
			return f13Candidate(r) && r.answer.Check == "ensureMember.5a" && r.shadowAnswer != nil && r.shadowAnswer.OK
		},
		// The model on a pre-state without those authority roles (and, as
		// F10's shadow, without document-only bindings of the user): what
		// Go's remaining checks answer.
		shadow: func(r *stepRecord) *mScenario {
			if !f13Candidate(r) {
				return nil
			}
			pre := r.pre.clone()
			d, b := pre.Docs[r.op.Contact], pre.Briefs[r.op.Contact]
			d.Roles, b.Roles = withoutAuthority(d.Roles), withoutAuthority(b.Roles)
			pre.Docs[r.op.Contact] = d
			if _, ok := pre.Briefs[r.op.Contact]; ok {
				pre.Briefs[r.op.Contact] = b
			}
			if rec, ok := pre.UserRecords[r.op.User]; ok {
				if e, ok := rec.Spaces[modelSpaceID]; ok {
					rec.Spaces = maps.Clone(rec.Spaces)
					e.Roles = withoutAuthority(e.Roles)
					rec.Spaces[modelSpaceID] = e
					pre.UserRecords[r.op.User] = rec
				}
			}
			for _, id := range docOnlyBindings(r.pre, r.op.Contact, r.op.User) {
				dd := pre.Docs[id]
				dd.UserID = nil
				pre.Docs[id] = dd
			}
			sc := stepScenario(pre, r.op)
			return &sc
		},
		expectGo: func(r *stepRecord) (string, mState, bool) {
			if r.shadowAnswer == nil || r.shadowAnswer.State == nil {
				return "", mState{}, false
			}
			s := r.shadowAnswer.State.clone()
			c := r.op.Contact
			if d, ok := s.Docs[c]; ok {
				d.Roles = sortedSet(append(slices.Clone(d.Roles), r.pre.Docs[c].Roles...))
				s.Docs[c] = d
			}
			if b, ok := s.Briefs[c]; ok {
				b.Roles = sortedSet(append(slices.Clone(b.Roles), r.pre.Briefs[c].Roles...))
				s.Briefs[c] = b
			}
			if rec, ok := s.UserRecords[r.op.User]; ok {
				if e, ok := rec.Spaces[modelSpaceID]; ok {
					if old, ok := r.pre.UserRecords[r.op.User].Spaces[modelSpaceID]; ok && old.ContactID == e.ContactID {
						rec.Spaces = maps.Clone(rec.Spaces)
						e.Roles = sortedSet(append(slices.Clone(e.Roles), old.Roles...))
						rec.Spaces[modelSpaceID] = e
						s.UserRecords[r.op.User] = rec
					}
				}
			}
			for _, id := range docOnlyBindings(r.pre, c, r.op.User) {
				d := s.Docs[id]
				d.UserID = sp(r.op.User)
				s.Docs[id] = d
			}
			return classOK, s.normalized(), true
		},
	},
	{
		// The check-order consequence of F13: both refuse, with different
		// classes. Uses F13's shadow answer (the model without the authority
		// roles), which must refuse at check 7.
		id:      "F13-order",
		summary: "a self-join F13 covers, that Go refuses anyway at its binding check: the model refuses first at .5a (Forbidden); Go has no check 5a and refuses at check 7 (BadRequest), changing nothing",
		applies: func(r *stepRecord) bool {
			return f13Candidate(r) && r.answer.Check == "ensureMember.5a" && r.shadowAnswer != nil &&
				!r.shadowAnswer.OK && r.shadowAnswer.Check == "ensureMember.7" && r.shadowAnswer.class() == classBadRequest
		},
		expectGo: func(r *stepRecord) (string, mState, bool) {
			s := r.pre.clone()
			s.Notices = nil
			return classBadRequest, s, true
		},
	},
	{
		id:      "F3",
		summary: "setStatus(active) re-creating a brief with authority roles: the model refuses (Forbidden .3, incl. M4's no-self rule); Go re-creates it for any caller",
		applies: func(r *stepRecord) bool {
			return r.op.Op == "setStatus" && r.op.Status == "active" && r.answer.Check == "setStatus.3" &&
				len(r.pre.ServerAssigned) == 0
		},
		expectGo: func(r *stepRecord) (string, mState, bool) {
			s := r.pre.clone()
			for _, c := range cascadeOf(r.pre, r.op.Contacts) {
				if d, ok := s.Docs[c]; ok {
					d.Status = "active"
					s.Docs[c] = d
				}
			}
			for _, c := range r.op.Contacts {
				if _, has := s.Briefs[c]; has {
					continue
				}
				if d, ok := s.Docs[c]; ok {
					s.Briefs[c] = mBrief{UserID: d.UserID, Roles: d.Roles}
				}
			}
			s.Notices = nil
			return classOK, s, true
		},
	},
	{
		id:      "F11",
		summary: "a contact edit re-creating an absent brief: the model applies the grantor check (.8) and creates none for a non-active document; Go re-creates it without the check, whatever the status",
		applies: func(r *stepRecord) bool {
			if r.op.Op != "setRoles" && r.op.Op != "editContact" {
				return false
			}
			d, hasDoc := r.pre.Docs[r.op.Contact]
			_, hasBrief := r.pre.Briefs[r.op.Contact]
			if !hasDoc || hasBrief || len(r.pre.ServerAssigned) > 0 {
				return false
			}
			refusedAt8 := r.answer.Check == r.op.Op+".8"
			allowedNoBrief := r.answer.OK && d.Status != "active"
			return refusedAt8 || allowedNoBrief
		},
		expectGo: func(r *stepRecord) (string, mState, bool) {
			s := r.pre.clone()
			d := s.Docs[r.op.Contact]
			if r.op.Op == "setRoles" {
				roles := slices.DeleteFunc(slices.Clone(d.Roles), func(x string) bool { return slices.Contains(derefRoles(r.op.Remove), x) })
				roles = sortedSet(append(roles, derefRoles(r.op.Add)...))
				if slices.Equal(roles, d.Roles) {
					return "", mState{}, false // no change: Go writes nothing
				}
				d.Roles = roles
			}
			s.Docs[r.op.Contact] = d
			s.Briefs[r.op.Contact] = mBrief{UserID: d.UserID, Roles: d.Roles}
			s.Notices = nil
			return classOK, s, true
		},
	},
	{
		id:      "F4",
		summary: "deleteContact/setStatus(archived|deleted) of a membership holder: the model (revokeAccess) ends the user's access; Go removes the brief and keeps the access",
		applies: func(r *stepRecord) bool {
			return r.op.Op == "deleteContact" || (r.op.Op == "setStatus" && r.op.Status != "active")
		},
		// The model with a phantom Space user, so that a revocation the
		// model refuses as emptying the Space (check .5 / .3b) still yields
		// the model's post-state; Go has no such check because it revokes
		// nothing.
		shadow: func(r *stepRecord) *mScenario {
			if r.op.Op != "deleteContact" && (r.op.Op != "setStatus" || r.op.Status == "active") {
				return nil
			}
			pre := r.pre.clone()
			pre.SpaceUsers = append(pre.SpaceUsers, phantomUser)
			pre.ModuleUsers = append(pre.ModuleUsers, phantomUser)
			sc := stepScenario(pre, r.op)
			return &sc
		},
		expectGo: func(r *stepRecord) (string, mState, bool) {
			var m mState
			switch {
			case r.answer.OK:
				m = r.answer.State.clone()
			case (r.answer.Check == "setStatus.5" || r.answer.Check == "deleteContact.3b") && r.shadowAnswer != nil && r.shadowAnswer.OK:
				m = r.shadowAnswer.State.clone()
				m.SpaceUsers = slices.DeleteFunc(m.SpaceUsers, func(u string) bool { return u == phantomUser })
				m.ModuleUsers = slices.DeleteFunc(m.ModuleUsers, func(u string) bool { return u == phantomUser })
			default:
				return "", mState{}, false
			}
			revoked := false
			for _, u := range r.pre.SpaceUsers {
				if !slices.Contains(m.SpaceUsers, u) {
					revoked = true
					m.SpaceUsers = append(m.SpaceUsers, u)
					if rec, ok := r.pre.UserRecords[u]; ok {
						m.UserRecords[u] = rec
					}
				}
			}
			for _, u := range r.pre.ModuleUsers {
				if !slices.Contains(m.ModuleUsers, u) {
					m.ModuleUsers = append(m.ModuleUsers, u)
				}
			}
			if !revoked {
				return "", mState{}, false
			}
			return classOK, m.normalized(), true
		},
	},
}

// f13Candidate: a self-join where the model's check 5a can refuse: the
// contact's document or brief, or the user's record for the Space, carries an
// authority-conferring role, and the exemption (a Space user re-joining the
// contact whose document and brief already bind them) does not hold.
func f13Candidate(r *stepRecord) bool {
	if r.op.Op != "ensureMember" || r.op.By != "self_join" || r.op.User == "" {
		return false
	}
	d, hasDoc := r.pre.Docs[r.op.Contact]
	b := r.pre.Briefs[r.op.Contact]
	if !hasDoc {
		return false
	}
	if slices.Contains(r.pre.SpaceUsers, r.op.Caller) && strOrEmpty(d.UserID) == r.op.Caller && strOrEmpty(b.UserID) == r.op.Caller {
		return false
	}
	roles := append(append(slices.Clone(d.Roles), b.Roles...), r.pre.UserRecords[r.op.User].Spaces[modelSpaceID].Roles...)
	return slices.ContainsFunc(roles, func(x string) bool { return slices.Contains(authorityRoles, x) })
}

func withoutAuthority(roles []string) []string {
	return slices.DeleteFunc(slices.Clone(roles), func(x string) bool { return slices.Contains(authorityRoles, x) })
}

// docOnlyBindings lists the contacts other than contact whose document binds
// user while no brief binds user through that contact: the bindings Go's
// ensureMember does not see (F10).
func docOnlyBindings(s mState, contact, user string) (ids []string) {
	for id, d := range s.Docs {
		if id == contact || strOrEmpty(d.UserID) != user {
			continue
		}
		if b, ok := s.Briefs[id]; ok && strOrEmpty(b.UserID) == user {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// cascadeOf is the listed contacts and their descendants (children,
// transitively), as both the Feature and Go compute it.
func cascadeOf(s mState, listed []string) []string {
	var out []string
	var walk func(c string)
	walk = func(c string) {
		if slices.Contains(out, c) {
			return
		}
		out = append(out, c)
		for _, child := range s.Docs[c].Children {
			walk(child)
		}
	}
	for _, c := range listed {
		walk(c)
	}
	return out
}

// ---------------------------------------------------------------------------
// Running sequences.

// runSequence applies ops to a fresh Go world seeded from fixture and records
// every step.
func runSequence(t testing.TB, fixture mState, ops []mOp) (steps []*stepRecord) {
	w := seedMembershipDB(t, fixture)
	defer w.close()
	for _, op := range ops {
		pre := w.project()
		g := w.runOp(op)
		steps = append(steps, &stepRecord{pre: pre, op: op, goStep: g, post: stateWithNotices(w.project(), g.notices), shadow: -1})
	}
	return steps
}

// askOracle fills in the model's answers for every step, in one oracle run.
func askOracle(t *testing.T, oracle string, steps []*stepRecord) {
	t.Helper()
	var scenarios []mScenario
	for _, r := range steps {
		r.main = len(scenarios)
		scenarios = append(scenarios, stepScenario(r.pre, r.op))
		r.shadow = -1
		for _, rule := range membershipDivergences {
			if rule.shadow == nil {
				continue
			}
			if sc := rule.shadow(r); sc != nil {
				if r.shadow >= 0 {
					t.Fatalf("harness: two rules want a shadow scenario for %s", r.op)
				}
				r.shadow = len(scenarios)
				scenarios = append(scenarios, *sc)
			}
		}
	}
	answers := runOracle(t, oracle, scenarios)
	for _, r := range steps {
		r.answer = answers[r.main].Results[0]
		if r.shadow >= 0 {
			a := answers[r.shadow].Results[0]
			r.shadowAnswer = &a
		}
	}
}

// doubleBoundUsers are the users two or more briefs bind (only F9 creates
// them).
func doubleBoundUsers(s mState) (users []string) {
	count := map[string]int{}
	for _, b := range s.Briefs {
		if u := strOrEmpty(b.UserID); u != "" {
			count[u]++
		}
	}
	for u, n := range count {
		if n > 1 {
			users = append(users, u)
		}
	}
	sort.Strings(users)
	return users
}

// ambiguousLookup is the random runs' domain exclusion, decided per step: Go
// resolves a user's brief by ranging a map (GetContactBriefByUserID, used for
// the caller in role edits and membership checks, for the subject in
// ensureMember and createContact, and for user records), so with two briefs
// binding one user its answer for that user is not deterministic. A step is
// not compared when its outcome can depend on such a lookup: the caller or the
// op's user is double-bound, or a contact the op touches (with its cascade) is
// bound to a double-bound user. Steps before it are compared even while some
// user is double-bound; the excluded step still runs in Go, and the sequence
// ends after it, since its outcome would make later steps vary between runs.
// Model finding M1 is the same ambiguity in the Feature.
func ambiguousLookup(pre mState, op mOp) string {
	users := doubleBoundUsers(pre)
	if len(users) == 0 {
		return ""
	}
	involved := func(u string) bool {
		if u == op.Caller || u == op.User {
			return true
		}
		for _, c := range cascadeOf(pre, append(append([]string{op.Contact}, op.Contacts...), op.ID)) {
			if b, ok := pre.Briefs[c]; ok && strOrEmpty(b.UserID) == u {
				return true
			}
			if strOrEmpty(pre.Docs[c].UserID) == u {
				return true
			}
		}
		return false
	}
	for _, u := range users {
		if involved(u) {
			return "two briefs bind " + u
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// Settings and evidence.

func membershipEnvInt(t *testing.T, name string, def int64) int64 {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		t.Fatalf("%s=%q is not an integer: %v", name, v, err)
	}
	return n
}

// membershipSettings reads MEMBERSHIP_SEED and MEMBERSHIP_CASES. A
// non-positive or absurd case count is refused, never silently replaced.
func membershipSettings(t *testing.T) (seed uint64, cases int) {
	t.Helper()
	s := membershipEnvInt(t, "MEMBERSHIP_SEED", time.Now().UnixNano())
	c := membershipEnvInt(t, "MEMBERSHIP_CASES", 200)
	if c <= 0 {
		t.Fatalf("MEMBERSHIP_CASES=%d: the case count must be positive", c)
	}
	if c > 100_000 {
		t.Fatalf("MEMBERSHIP_CASES=%d is above the 100,000 limit", c)
	}
	return uint64(s), int(c)
}

var (
	evidenceMu      sync.Mutex
	evidenceWritten bool
)

// recordMembershipEvidence merges one suite's outcome into the conformance
// JSON named by MEMBERSHIP_EVIDENCE. The first suite to finish in this process
// replaces any older file; later suites merge into it. result is "pass" only
// when every suite recorded so far passed.
func recordMembershipEvidence(t *testing.T, suite string, outcome map[string]any) {
	t.Helper()
	path := os.Getenv("MEMBERSHIP_EVIDENCE")
	if path == "" {
		return
	}
	evidenceMu.Lock()
	defer evidenceMu.Unlock()
	ev := map[string]any{}
	if evidenceWritten {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read evidence %s: %v", path, err)
		}
		if err = json.Unmarshal(b, &ev); err != nil {
			t.Fatalf("parse evidence %s: %v", path, err)
		}
	} else {
		sha, err := exec.Command("git", "rev-parse", "HEAD").Output()
		if err != nil {
			t.Fatalf("git rev-parse HEAD: %v", err)
		}
		pin, err := os.ReadFile(filepath.Join("..", "..", "formal", "lean-toolchain"))
		if err != nil {
			t.Fatalf("read formal/lean-toolchain: %v", err)
		}
		ev = map[string]any{
			"method":        "differential",
			"testedSHA":     strings.TrimSpace(string(sha)),
			"testedSHANote": "git rev-parse HEAD in the checkout the tests ran in; on a pull_request CI run that is the merge commit GitHub builds, not the PR head",
			"implementation": map[string]any{
				"name":  "go:contactus/backend/facade4contactus",
				"paths": []string{"backend/facade4contactus", "backend/dal4contactus"},
			},
			"reference_model": map[string]any{
				"provider":   "lean4",
				"project":    "formal",
				"toolchain":  strings.TrimPrefix(strings.TrimSpace(string(pin)), "leanprover/lean4:v"),
				"executable": "membership-oracle",
				"feature":    "spec/features/space-membership",
			},
			"policy":       "Policy.today only (production has no policy switches); endingByStatusOrDelete = revokeAccess, the model's default (finding M2)",
			"establishes":  "agreement with the model, or a listed divergence computed exactly, on the steps tried",
			"doesNotProve": "correctness of the Go code on all inputs",
			"suites":       map[string]any{},
		}
	}
	suites, _ := ev["suites"].(map[string]any)
	if suites == nil {
		suites = map[string]any{}
	}
	suites[suite] = outcome
	ev["suites"] = suites
	// pass only when every suite of the conformance run is recorded and
	// passed: a run that aborted before a suite recorded is not a pass.
	result := "pass"
	for _, name := range membershipSuites {
		if m, _ := suites[name].(map[string]any); m == nil || m["outcome"] != "pass" {
			result = "fail"
		}
	}
	for _, s := range suites {
		if m, _ := s.(map[string]any); m == nil || m["outcome"] != "pass" {
			result = "fail"
		}
	}
	ev["requiredSuites"] = membershipSuites
	ev["result"] = result
	b, err := json.MarshalIndent(ev, "", "  ")
	if err != nil {
		t.Fatalf("encode evidence: %v", err)
	}
	if err = os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		t.Fatalf("write evidence %s: %v", path, err)
	}
	evidenceWritten = true
}

// membershipSuites are the suites one conformance run must record.
var membershipSuites = []string{"differential-acceptance", "differential-random", "properties"}

func outcomeOf(failed bool) string {
	if failed {
		return "fail"
	}
	return "pass"
}

// ---------------------------------------------------------------------------
// The test.

func TestMembershipDifferential(t *testing.T) {
	oracle := requireMembershipSuite(t)
	seed, cases := membershipSettings(t)
	t.Logf("seed=%d cases=%d (rerun with MEMBERSHIP_SEED=%d MEMBERSHIP_CASES=%d)", seed, cases, seed, cases)

	// A suite that aborts (t.Fatal) records as failed.
	acceptance := map[string]any{"failed": true, "aborted": true}
	random := map[string]any{"failed": true, "aborted": true}
	okA := t.Run("acceptance", func(t *testing.T) { acceptance = runAcceptanceCases(t, oracle) })
	okR := t.Run("random", func(t *testing.T) { random = runRandomSequences(t, oracle, seed, cases) })

	acceptance["outcome"] = outcomeOf(!okA || acceptance["failed"] != false)
	random["outcome"] = outcomeOf(!okR || random["failed"] != false)
	recordMembershipEvidence(t, "differential-acceptance", acceptance)
	random["generator"] = "seeded random op sequences over the fixture's users and contacts, generated step by step from Go's state (membershipOpGenerator)"
	random["seed"] = seed
	recordMembershipEvidence(t, "differential-random", random)
}

// ---------------------------------------------------------------------------
// Random sequences.

func runRandomSequences(t *testing.T, oracle string, seed uint64, cases int) map[string]any {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	type seqRun struct {
		fixture mState
		ops     []mOp
		steps   []*stepRecord
	}
	var runs []seqRun
	excluded := map[string]int{}
	var all []*stepRecord // the compared steps
	for i := range cases {
		fixture := randomFixture(rng)
		gen := newMembershipOpGenerator(rng, i)
		n := 1 + rng.IntN(10)
		// Generate step by step from Go's state, so ops name live contacts.
		w := seedMembershipDB(t, fixture)
		var ops []mOp
		var steps []*stepRecord
		for range n {
			pre := w.project()
			op := gen.next(pre)
			g := w.runOp(op)
			ops = append(ops, op)
			if reason := ambiguousLookup(pre, op); reason != "" {
				// Run, not compared; and the sequence ends here, because the
				// step's own outcome is not deterministic and would make every
				// later pre-state (and the generator's next choices) vary
				// between runs.
				excluded[reason]++
				steps = append(steps, nil)
				break
			}
			steps = append(steps, &stepRecord{pre: pre, op: op, goStep: g, post: stateWithNotices(w.project(), g.notices), shadow: -1})
			all = append(all, steps[len(steps)-1])
		}
		w.close()
		runs = append(runs, seqRun{fixture: fixture, ops: ops, steps: steps})
	}
	askOracle(t, oracle, all)

	divergences := map[string]int{}
	var unexplained []map[string]any
	agreed := 0
	for _, run := range runs {
		for i, r := range run.steps {
			if r == nil {
				continue // excluded
			}
			v := compareStep(r)
			switch {
			case v.agree:
				agreed++
			case v.divergence != "":
				divergences[v.divergence]++
			default:
				repro := shrinkMismatch(t, oracle, run.fixture, run.ops[:i+1])
				pre, _ := json.Marshal(r.pre)
				unexplained = append(unexplained, map[string]any{
					"op":                        r.op,
					"preState":                  json.RawMessage(pre),
					"model":                     map[string]any{"class": r.answer.class(), "check": r.answer.Check, "reason": r.answer.Reason},
					"go":                        map[string]any{"class": r.goStep.class, "error": r.goStep.err},
					"diffs":                     v.diffs,
					"shortestPrefixFromFixture": repro,
				})
				if len(unexplained) <= 10 {
					t.Errorf("unexplained mismatch on %s\n  model: %s %s %s\n  go:    %s %s\n  %s\n  shortest failing prefix from the fixture: %s",
						r.op, r.answer.class(), r.answer.Check, r.answer.Reason, r.goStep.class, r.goStep.err, strings.Join(v.diffs, "\n  "), repro)
				}
			}
		}
	}
	t.Logf("random: %d sequences, %d compared steps: %d agree, %d listed divergences %v, %d unexplained; sequences ended at a step not compared %v",
		len(runs), len(all), agreed, sumCounts(divergences), divergences, len(unexplained), excluded)
	return map[string]any{
		"sequences":             len(runs),
		"steps":                 len(all),
		"agree":                 agreed,
		"expectedDivergences":   divergences,
		"f13Note":               "F13 counts only Go-allowed authority acquisitions; F13-order counts self-joins both refuse: the model at ensureMember.5a (Forbidden), Go at its binding check 7 (BadRequest), unchanged",
		"unexplainedMismatches": unexplained,
		"excludedSteps":         excluded,
		"exclusionRule":         "a step is run but not compared when its outcome can depend on Go's lookup of a user two briefs bind (ambiguousLookup; finding M1); the sequence ends after it",
		"failed":                len(unexplained) > 0,
	}
}

func sumCounts(m map[string]int) (n int) {
	for _, v := range m {
		n += v
	}
	return n
}

// shrinkMismatch returns the shortest op prefix (from the fixture) that still
// ends in an unexplained mismatch, removing earlier ops one at a time.
func shrinkMismatch(t *testing.T, oracle string, fixture mState, ops []mOp) string {
	t.Helper()
	fails := func(candidate []mOp) bool {
		steps := runSequence(t, fixture, candidate)
		last := steps[len(steps)-1]
		if ambiguousLookup(last.pre, last.op) != "" {
			return false
		}
		askOracle(t, oracle, steps[len(steps)-1:])
		v := compareStep(steps[len(steps)-1])
		return !v.agree && v.divergence == ""
	}
	cur := slices.Clone(ops)
	for i := 0; i < len(cur)-1; {
		candidate := append(slices.Clone(cur[:i]), cur[i+1:]...)
		if fails(candidate) {
			cur = candidate
		} else {
			i++
		}
	}
	fx := "standard"
	if _, ok := fixture.Docs["cP"]; ok {
		fx = "standard+cP(child cK)+cZ(archived)"
	}
	var parts []string
	for _, op := range cur {
		parts = append(parts, op.String())
	}
	return fmt.Sprintf("fixture=%s extensions=%v ops=[%s]", fx, fixture.Extensions, strings.Join(parts, ","))
}

// randomFixture is the Feature's fixture with extension x registered (so
// notices are observable), or that plus a parent contact cP whose child is cK
// and an archived unbound contact cZ (so cascades and non-active documents
// occur).
func randomFixture(rng *rand.Rand) mState {
	s := standardMembershipFixture(membershipExtensionID)
	if rng.IntN(3) == 0 {
		s.Docs["cP"] = mDoc{Roles: rolesOf("member"), Status: "active", Children: []string{"cK"}}
		s.Briefs["cP"] = mBrief{Roles: rolesOf("member")}
		s.Docs["cZ"] = mDoc{Roles: rolesOf("member"), Status: "archived"}
	}
	return s.normalized()
}

var membershipRoleVocabulary = []string{"member", "owner", "admin", "creator", "contributor", "adult", "child", "customer"}

var membershipCallers = []string{"A", "A2", "B", "E", "C", "D"}

// membershipOpGenerator draws ops over the fixture's users and the contacts
// that exist in the current state (plus one that never exists).
type membershipOpGenerator struct {
	rng     *rand.Rand
	seq     int
	created int
}

func newMembershipOpGenerator(rng *rand.Rand, seq int) *membershipOpGenerator {
	return &membershipOpGenerator{rng: rng, seq: seq}
}

func (g *membershipOpGenerator) pick(l []string) string { return l[g.rng.IntN(len(l))] }

func (g *membershipOpGenerator) roles(max int) []string {
	n := g.rng.IntN(max + 1)
	var out []string
	for range n {
		r := g.pick(membershipRoleVocabulary)
		if !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

func (g *membershipOpGenerator) contact(s mState) string {
	ids := slices.Collect(maps.Keys(s.Docs))
	for id := range s.Briefs {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if g.rng.IntN(25) == 0 || len(ids) == 0 {
		return "cNone"
	}
	return g.pick(ids)
}

func (g *membershipOpGenerator) next(s mState) mOp {
	caller := g.pick(membershipCallers)
	if caller == "D" && g.rng.IntN(2) == 0 {
		caller = g.pick(membershipCallers[:5]) // D is an outsider; keep it rarer
	}
	op := mOp{Caller: caller}
	switch g.rng.IntN(12) {
	case 0:
		op.Op = "createMember"
	case 1:
		op.Op = "createContact"
	case 2, 3:
		op.Op = "ensureMember"
	case 4, 5:
		op.Op = "setRoles"
	case 6:
		op.Op = "editContact"
	case 7, 8:
		op.Op = "removeMember"
	case 9:
		op.Op = "archiveContact"
	case 10:
		op.Op = "setStatus"
	default:
		op.Op = "deleteContact"
	}
	switch op.Op {
	case "createMember", "createContact":
		g.created++
		op.ID = fmt.Sprintf("n%dx%d", g.seq, g.created)
		op.Roles = ptrRoles(g.roles(2)...)
		if g.rng.IntN(10) == 0 {
			op.User = g.pick(membershipCallers)
		}
	case "ensureMember":
		op.Contact = g.contact(s)
		if g.rng.IntN(10) < 7 {
			op.By = "manager"
		} else {
			op.By = "self_join"
		}
		switch r := g.rng.IntN(10); {
		case r < 2:
			op.User = ""
		case op.By == "self_join" && r < 8:
			op.User = caller
		default:
			op.User = g.pick(membershipCallers)
		}
		op.Owner = g.rng.IntN(7) == 0
	case "setRoles":
		op.Contact = g.contact(s)
		add, remove := g.roles(2), g.roles(1)
		if g.rng.IntN(8) != 0 { // mostly valid requests
			remove = slices.DeleteFunc(remove, func(r string) bool { return r == "member" || slices.Contains(add, r) })
			if len(add) == 0 && len(remove) == 0 {
				add = []string{g.pick(membershipRoleVocabulary)}
			}
		}
		op.Add, op.Remove = &add, &remove
	case "setStatus":
		op.Contacts = []string{g.contact(s)}
		if g.rng.IntN(4) == 0 {
			if c := g.contact(s); !slices.Contains(op.Contacts, c) {
				op.Contacts = append(op.Contacts, c)
			}
		}
		op.Status = g.pick([]string{"active", "active", "archived", "deleted"})
	default:
		op.Contact = g.contact(s)
	}
	return op
}
