package facade4contactus

// The Feature's acceptance criteria as hand-written differential cases
// (spec/features/space-membership, "Acceptance Criteria"), under today's
// policy. Every step is compared with the model on Go's pre-state (see
// membership_differential_test.go). A step either agrees, and then its class
// must also be the one the AC names; or it is a pinned divergence, and then
// both sides must equal the complete states written here. A pinned divergence
// that stops diverging fails as a stale pin.
//
// Extension x is registered in every case, so departure notices are compared
// on every step, not only in AC departure-notified-once-committed.
//
// AC non-default-policy-branches is model-only: production implements today's
// values of the policy parameters (formal/SpaceMembership/Examples.lean runs
// it).

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// acStep is one op of an acceptance case.
type acStep struct {
	op   mOp
	want string // the class the AC names for this step ("" = setup step, any agreed class)

	// A pinned divergence: the finding id and the complete expected state and
	// class on each side, built from the step's pre-state.
	divergence string
	modelClass string
	modelState func(pre mState) mState
	goClass    string
	goState    func(pre mState) mState
}

type acCase struct {
	ac      string
	name    string
	fixture mState
	steps   []acStep
}

func mop(caller, name string) mOp { return mOp{Caller: caller, Op: name} }

func (o mOp) on(contact string) mOp             { o.Contact = contact; return o }
func (o mOp) withID(id string) mOp              { o.ID = id; return o }
func (o mOp) withUser(user string) mOp          { o.User = user; return o }
func (o mOp) withRoles(roles ...string) mOp     { o.Roles = ptrRoles(roles...); return o }
func (o mOp) by(mode string) mOp                { o.By = mode; return o }
func (o mOp) owner() mOp                        { o.Owner = true; return o }
func (o mOp) status(s string, cs ...string) mOp { o.Contacts = cs; o.Status = s; return o }

func setRolesOp(caller, contact string, add, remove []string) mOp {
	o := mop(caller, "setRoles").on(contact)
	o.Add, o.Remove = ptrRoles(add...), ptrRoles(remove...)
	return o
}

func expect(o mOp, class string) acStep { return acStep{op: o, want: class} }
func setup(o mOp) acStep                { return acStep{op: o} }

func fx() mState { return standardMembershipFixture(membershipExtensionID) }

func fxWith(edit func(s *mState)) mState {
	s := fx().clone()
	edit(&s)
	return s.normalized()
}

func unchanged(pre mState) mState { return pre.clone() }

// fxRoleDrift is the fixture of AC role-edit-ending-membership-gated: cB's
// and cC's documents have lost member (roles [admin] and []) while their
// briefs keep it.
func fxRoleDrift() mState {
	return fxWith(func(s *mState) {
		d := s.Docs["cB"]
		d.Roles = rolesOf("admin")
		s.Docs["cB"] = d
		d = s.Docs["cC"]
		d.Roles = rolesOf()
		s.Docs["cC"] = d
	})
}

// withDefaultSpaceS gives C a defaultSpace of S.
func withDefaultSpaceS(s *mState) {
	r := s.UserRecords["C"]
	r.DefaultSpace = sp(modelSpaceID)
	s.UserRecords["C"] = r
}

func without(l []string, x string) []string {
	return slices.DeleteFunc(slices.Clone(l), func(v string) bool { return v == x })
}

// revoke is the effect of removeMember / revokeAccess on user u: u leaves
// both user lists and loses S from their record (and defaultSpace).
func revoke(s *mState, u string) {
	s.SpaceUsers = without(s.SpaceUsers, u)
	s.ModuleUsers = without(s.ModuleUsers, u)
	r := s.UserRecords[u]
	r.SpaceIDs = without(r.SpaceIDs, modelSpaceID)
	delete(r.Spaces, modelSpaceID)
	if strOrEmpty(r.DefaultSpace) == modelSpaceID {
		r.DefaultSpace = nil
	}
	s.UserRecords[u] = r
}

func notice(contact, user string) mNotice {
	return mNotice{Extension: membershipExtensionID, Space: modelSpaceID, Contact: contact, User: user}
}

// endedHolder is the state after cC ends with the given status: the model's
// revokeAccess (C loses access) or Go's (the brief goes, C keeps access, F4).
// Either way the departure notice for C is emitted.
func endedHolder(status string, revokeC bool) func(pre mState) mState {
	return func(pre mState) mState {
		s := pre.clone()
		d := s.Docs["cC"]
		d.Status = status
		s.Docs["cC"] = d
		delete(s.Briefs, "cC")
		if revokeC {
			revoke(&s, "C")
		}
		s.Notices = []mNotice{notice("cC", "C")}
		return s
	}
}

func f4Ending(o mOp, status string) acStep {
	return acStep{op: o, want: classOK, divergence: "F4",
		modelClass: classOK, modelState: endedHolder(status, true),
		goClass: classOK, goState: endedHolder(status, false)}
}

// afterRemovingA is the fixture after A2 called removeMember(cA): cA's
// document is active, binds A, roles [creator, owner, contributor]; no brief;
// A is not a Space user; plus cZ (unbound, [member], archived, no brief).
func restoreFixture() mState {
	return fxWith(func(s *mState) {
		s.Docs["cZ"] = mDoc{Roles: rolesOf("member"), Status: "archived"}
	})
}

// archivedA is cA archived with its brief gone and A's departure notified,
// A's access untouched (Go's side of F4).
func archivedA(pre mState) mState {
	s := pre.clone()
	d := s.Docs["cA"]
	d.Status = "archived"
	s.Docs["cA"] = d
	delete(s.Briefs, "cA")
	s.Notices = []mNotice{notice("cA", "A")}
	return s
}

var removeAByA2 = setup(mop("A2", "removeMember").on("cA"))

func membershipAcceptanceCases() []acCase {
	outsider := []acStep{
		expect(mop("D", "createMember").withRoles().withID("nout"), classUnauthorized),
		expect(mop("D", "ensureMember").on("cK").withUser("D").by("manager"), classUnauthorized),
		expect(setRolesOp("D", "cC", []string{"adult"}, nil), classUnauthorized),
		expect(mop("D", "removeMember").on("cC"), classUnauthorized),
		expect(mop("D", "archiveContact").on("cC"), classUnauthorized),
		expect(mop("D", "setStatus").status("archived", "cC"), classUnauthorized),
		expect(mop("D", "deleteContact").on("cC"), classUnauthorized),
	}
	f9 := func(user string) acCase {
		return acCase{ac: "created-contact-binds-no-user", name: "user " + user, fixture: fx(), steps: []acStep{{
			op: mop("C", "createMember").withRoles().withUser(user).withID("nuser"), want: classBadRequest, divergence: "F9",
			modelClass: classBadRequest, modelState: unchanged,
			goClass: classOK, goState: func(pre mState) mState {
				s := pre.clone()
				s.Docs["nuser"] = mDoc{UserID: sp(user), Roles: rolesOf("member"), Status: "active"}
				s.Briefs["nuser"] = mBrief{UserID: sp(user), Roles: rolesOf("member")}
				return s
			},
		}}}
	}
	return []acCase{
		{ac: "outsider-refused", fixture: fx(), steps: outsider},
		{ac: "manager-table", fixture: fx(), steps: []acStep{
			// ensureMember(by manager) without a user changes nothing on cK,
			// so it isolates the manager gate (check 4).
			expect(mop("A", "ensureMember").on("cK").by("manager"), classOK),
			expect(mop("A2", "ensureMember").on("cK").by("manager"), classOK),
			expect(mop("B", "ensureMember").on("cK").by("manager"), classOK),
			expect(mop("E", "ensureMember").on("cK").by("manager"), classOK),
			expect(mop("C", "ensureMember").on("cK").by("manager"), classForbidden),
		}},
		{ac: "member-creates-unbound-member", fixture: fx(), steps: []acStep{
			expect(mop("C", "createMember").withRoles("child").withID("nnew"), classOK),
		}},
		{ac: "brief-without-member-cannot-create", fixture: fx(), steps: []acStep{
			setup(mop("A", "archiveContact").on("cA")),
			expect(mop("A", "createMember").withRoles("child").withID("nnew"), classOther),
		}},
		f9("A"),
		f9("D"),
		{ac: "member-cannot-create-authority-contact", fixture: fx(), steps: []acStep{
			expect(mop("C", "createMember").withRoles("owner").withID("nnew"), classForbidden),
			expect(mop("E", "createMember").withRoles("contributor").withID("nnew"), classForbidden),
		}},
		{ac: "manager-grants-access", fixture: fx(), steps: []acStep{
			expect(mop("B", "ensureMember").on("cK").withUser("D").by("manager"), classOK),
			expect(mop("B", "ensureMember").on("cK").withUser("D").by("manager"), classOK),
		}},
		{ac: "non-manager-cannot-grant-access", fixture: fx(), steps: []acStep{
			expect(mop("C", "ensureMember").on("cK").withUser("D").by("manager"), classForbidden),
		}},
		{ac: "self-join-binds-only-the-caller", fixture: fx(), steps: []acStep{
			expect(mop("D", "ensureMember").on("cK").withUser("C").by("self_join"), classForbidden),
			expect(mop("D", "ensureMember").on("cK").withUser("D").owner().by("self_join"), classBadRequest),
			expect(mop("D", "ensureMember").on("cK").withUser("D").by("self_join"), classOK),
		}},
		{ac: "binding-is-unique", name: "(a) (b)", fixture: fx(), steps: []acStep{
			expect(mop("B", "ensureMember").on("cK").withUser("C").by("manager"), classBadRequest),
			expect(mop("B", "ensureMember").on("cC").withUser("D").by("manager"), classBadRequest),
		}},
		{ac: "binding-is-unique", name: "(c)", fixture: fx(), steps: []acStep{
			removeAByA2,
			{op: mop("A2", "ensureMember").on("cK").withUser("A").by("manager"), want: classBadRequest, divergence: "F10",
				modelClass: classBadRequest, modelState: unchanged,
				goClass: classOK, goState: func(pre mState) mState {
					s := pre.clone()
					s.Docs["cK"] = mDoc{UserID: sp("A"), Roles: rolesOf("member"), Status: "active"}
					s.Briefs["cK"] = mBrief{UserID: sp("A"), Roles: rolesOf("member")}
					s.SpaceUsers = append(s.SpaceUsers, "A")
					s.ModuleUsers = append(s.ModuleUsers, "A")
					s.UserRecords["A"] = mUserRecord{SpaceIDs: []string{modelSpaceID}, Spaces: map[string]mSpaceEntry{modelSpaceID: {ContactID: "cK", Roles: rolesOf("member")}}}
					return s
				}},
		}},
		{ac: "grantor-grants-authority-roles", name: "A adds owner", fixture: fx(), steps: []acStep{
			expect(setRolesOp("A", "cC", []string{"owner"}, nil), classOK),
		}},
		{ac: "grantor-grants-authority-roles", name: "B adds admin", fixture: fx(), steps: []acStep{
			expect(setRolesOp("B", "cC", []string{"admin"}, nil), classOK),
		}},
		{ac: "grantor-grants-authority-roles", name: "E and C refused", fixture: fx(), steps: []acStep{
			expect(setRolesOp("E", "cC", []string{"owner"}, nil), classForbidden),
			expect(setRolesOp("C", "cK", []string{"contributor"}, nil), classForbidden),
		}},
		{ac: "no-self-elevation", fixture: fx(), steps: []acStep{
			expect(setRolesOp("A", "cA", []string{"admin"}, nil), classForbidden),
			expect(setRolesOp("B", "cB", []string{"owner"}, nil), classForbidden),
			expect(setRolesOp("A", "cA", []string{"owner"}, nil), classForbidden),
		}},
		{ac: "grantor-revokes-authority-roles", name: "A2 removes A's owner", fixture: fx(), steps: []acStep{
			expect(setRolesOp("A2", "cA", nil, []string{"owner"}), classOK),
		}},
		{ac: "grantor-revokes-authority-roles", name: "A steps down; C refused", fixture: fx(), steps: []acStep{
			expect(setRolesOp("C", "cE", nil, []string{"contributor"}), classForbidden),
			expect(setRolesOp("A", "cA", nil, []string{"owner"}), classOK),
		}},
		{ac: "role-edit-request-validated", fixture: fx(), steps: []acStep{
			expect(setRolesOp("B", "cC", nil, []string{"member"}), classBadRequest),
			expect(setRolesOp("B", "cC", []string{}, []string{}), classBadRequest),
			expect(setRolesOp("B", "cC", []string{"adult"}, []string{"adult"}), classBadRequest),
		}},
		// A role edit that ends a membership (setRoles check 6a): cB's and
		// cC's documents have lost member while their briefs keep it.
		{ac: "role-edit-ending-membership-gated", name: "C on drifted cB refused", fixture: fxRoleDrift(), steps: []acStep{
			expect(setRolesOp("C", "cB", []string{"adult"}, nil), classForbidden),
		}},
		{ac: "role-edit-ending-membership-gated", name: "B on drifted cC allowed, notified", fixture: fxRoleDrift(), steps: []acStep{
			expect(setRolesOp("B", "cC", []string{"adult"}, nil), classOK),
		}},
		{ac: "role-edit-ending-membership-gated", name: "C on own drifted cC allowed, notified", fixture: fxRoleDrift(), steps: []acStep{
			expect(setRolesOp("C", "cC", []string{"adult"}, nil), classOK),
		}},
		// Invalid input and missing membership compete: the route validates
		// the body before check 0, so an outsider's invalid request is a
		// BadRequest, not Unauthorized.
		{ac: "role-edit-request-validated", name: "invalid input from outsider D", fixture: fx(), steps: []acStep{
			expect(setRolesOp("D", "cC", nil, []string{"member"}), classBadRequest),
			expect(setRolesOp("D", "cC", []string{"adult"}, []string{"adult"}), classBadRequest),
			expect(mop("D", "setStatus").status("archived", ""), classBadRequest),
		}},
		// F14 (found by this differential): an unknown status passes the
		// route's validation; Go refuses it only when the contact record is
		// validated on write, after check 0, as Other. The model refuses it
		// as BadRequest at the request (setStatus.1). Not a listed id, so no
		// random-run rule tolerates it (the generator only sends known
		// statuses).
		{ac: "finding:F14", name: "unknown status", fixture: fx(), steps: []acStep{
			{op: mop("D", "setStatus").status("bogus", "cC"), divergence: "F14",
				modelClass: classBadRequest, modelState: unchanged, goClass: classUnauthorized, goState: unchanged},
			{op: mop("B", "setStatus").status("bogus", "cC"), divergence: "F14",
				modelClass: classBadRequest, modelState: unchanged, goClass: classOther, goState: unchanged},
		}},
		{ac: "server-assigned-roles-refused", fixture: fxWith(func(s *mState) {
			s.ServerAssigned = []string{"seat"}
			s.Docs["cS"] = mDoc{Roles: rolesOf("seat"), Status: "active"}
		}), steps: []acStep{
			expect(setRolesOp("A", "cC", []string{"seat"}, nil), classForbidden),
			expect(setRolesOp("A", "cS", nil, []string{"seat"}), classForbidden),
			expect(setRolesOp("A", "cS", []string{"adult"}, nil), classForbidden),
			expect(mop("A", "setStatus").status("active", "cS"), classForbidden),
		}},
		{ac: "manager-removes-member", fixture: fxWith(withDefaultSpaceS), steps: []acStep{
			expect(mop("B", "removeMember").on("cC"), classOK),
		}},
		{ac: "ordinary-member-cannot-remove-others", fixture: fx(), steps: []acStep{
			expect(mop("C", "removeMember").on("cB"), classForbidden),
			expect(mop("C", "removeMember").on("cK"), classForbidden),
		}},
		{ac: "member-leaves", fixture: fxWith(withDefaultSpaceS), steps: []acStep{
			expect(mop("C", "removeMember").on("cC"), classOK),
			expect(mop("C", "removeMember").on("cC"), classUnauthorized),
			expect(mop("B", "removeMember").on("cC"), classOK),
		}},
		{ac: "drifted-contact-is-not-self", name: "F2 fixed by #204", fixture: fxWith(func(s *mState) {
			s.Docs["cX"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cX"] = mBrief{UserID: sp("B"), Roles: rolesOf("member")}
		}), steps: []acStep{
			expect(mop("C", "removeMember").on("cX"), classForbidden),
			expect(mop("C", "archiveContact").on("cX"), classForbidden),
		}},
		{ac: "last-user-cannot-leave", fixture: mState{
			Space: modelSpaceID, SpaceUsers: []string{"A"}, ModuleUsers: []string{"A"},
			Briefs:      map[string]mBrief{"cA": {UserID: sp("A"), Roles: rolesOf("member", "owner")}},
			Docs:        map[string]mDoc{"cA": {UserID: sp("A"), Roles: rolesOf("member", "owner"), Status: "active"}},
			UserRecords: map[string]mUserRecord{"A": {SpaceIDs: []string{modelSpaceID}, Spaces: map[string]mSpaceEntry{modelSpaceID: {ContactID: "cA", Roles: rolesOf("member", "owner")}}}},
			Extensions:  []string{membershipExtensionID},
		}.normalized(), steps: []acStep{
			expect(mop("A", "removeMember").on("cA"), classBadRequest),
		}},
		{ac: "archive-keeps-access", name: "C archives own", fixture: fx(), steps: []acStep{
			expect(mop("C", "archiveContact").on("cB"), classForbidden),
			expect(mop("C", "archiveContact").on("cC"), classOK),
		}},
		{ac: "archive-keeps-access", name: "B archives C", fixture: fx(), steps: []acStep{
			expect(mop("B", "archiveContact").on("cC"), classOK),
		}},
		{ac: "membership-ending-delete-and-status-gated", name: "F5 fixed by #204: C refused on cB", fixture: fx(), steps: []acStep{
			expect(mop("C", "deleteContact").on("cB"), classForbidden),
			expect(mop("C", "setStatus").status("archived", "cB"), classForbidden),
		}},
		{ac: "membership-ending-delete-and-status-gated", name: "B deletes cC (gate passes)", fixture: fx(), steps: []acStep{
			f4Ending(mop("B", "deleteContact").on("cC"), "deleted"),
		}},
		{ac: "membership-ending-delete-and-status-gated", name: "C deletes cC (gate passes)", fixture: fx(), steps: []acStep{
			f4Ending(mop("C", "deleteContact").on("cC"), "deleted"),
		}},
		{ac: "membership-ending-delete-and-status-gated", name: "C deletes cK (no user)", fixture: fx(), steps: []acStep{
			expect(mop("C", "deleteContact").on("cK"), classOK),
		}},
		{ac: "membership-ending-keeps-projections", name: "B setStatus archived cC", fixture: fx(), steps: []acStep{
			f4Ending(mop("B", "setStatus").status("archived", "cC"), "archived"),
		}},
		{ac: "delete-removes-descendant-briefs", name: "F6 fixed by #204", fixture: fxWith(func(s *mState) {
			s.Docs["cP"] = mDoc{Roles: rolesOf("member"), Status: "active", Children: []string{"cK"}}
			s.Briefs["cP"] = mBrief{Roles: rolesOf("member")}
		}), steps: []acStep{
			expect(mop("B", "deleteContact").on("cP"), classOK),
		}},
		{ac: "contact-edit-cannot-restore-briefs", name: "C setStatus active cA", fixture: restoreFixture(), steps: []acStep{
			removeAByA2,
			{op: mop("C", "setStatus").status("active", "cA"), want: classForbidden, divergence: "F3",
				modelClass: classForbidden, modelState: unchanged,
				goClass: classOK, goState: func(pre mState) mState {
					s := pre.clone()
					s.Briefs["cA"] = mBrief{UserID: sp("A"), Roles: rolesOf("contributor", "creator", "owner")}
					return s
				}},
		}},
		{ac: "contact-edit-cannot-restore-briefs", name: "C setRoles cA add adult", fixture: restoreFixture(), steps: []acStep{
			removeAByA2,
			{op: setRolesOp("C", "cA", []string{"adult"}, nil), want: classForbidden, divergence: "F11",
				modelClass: classForbidden, modelState: unchanged,
				goClass: classOK, goState: func(pre mState) mState {
					s := pre.clone()
					d := s.Docs["cA"]
					d.Roles = rolesOf("adult", "contributor", "creator", "owner")
					s.Docs["cA"] = d
					s.Briefs["cA"] = mBrief{UserID: sp("A"), Roles: rolesOf("adult", "contributor", "creator", "owner")}
					return s
				}},
		}},
		{ac: "contact-edit-cannot-restore-briefs", name: "B setRoles cZ add adult", fixture: restoreFixture(), steps: []acStep{
			removeAByA2,
			{op: setRolesOp("B", "cZ", []string{"adult"}, nil), want: classOK, divergence: "F11",
				modelClass: classOK, modelState: func(pre mState) mState {
					s := pre.clone()
					d := s.Docs["cZ"]
					d.Roles = rolesOf("adult", "member")
					s.Docs["cZ"] = d
					return s
				},
				goClass: classOK, goState: func(pre mState) mState {
					s := pre.clone()
					d := s.Docs["cZ"]
					d.Roles = rolesOf("adult", "member")
					s.Docs["cZ"] = d
					s.Briefs["cZ"] = mBrief{Roles: rolesOf("adult", "member")}
					return s
				}},
		}},
		{ac: "departure-notified-once-committed", name: "remove commits; a refused write adds none (M11)", fixture: fx(), steps: []acStep{
			expect(mop("C", "removeMember").on("cB"), classForbidden),
			expect(mop("B", "removeMember").on("cC"), classOK),
		}},
		{ac: "departure-notified-once-committed", name: "archive then remove", fixture: fx(), steps: []acStep{
			expect(mop("C", "archiveContact").on("cC"), classOK),
			expect(mop("B", "removeMember").on("cC"), classOK),
		}},
		// Findings that are not ACs, where Go and the model agree and both
		// break a REQ (the property test flags them; formal/PILOT.md).
		// F13 (a listed divergence since the Feature's check 5a): the model
		// refuses the self-join; Go binds D and keeps the contact's
		// contributor, so D becomes a membership manager.
		{ac: "self-join-acquires-no-authority", name: "D self-joins cm, which carries contributor", fixture: fx(), steps: []acStep{
			expect(mop("B", "createContact").withRoles("contributor").withID("cm"), classOK),
			{op: mop("D", "ensureMember").on("cm").withUser("D").by("self_join"), want: classForbidden, divergence: "F13",
				modelClass: classForbidden, modelState: unchanged,
				goClass: classOK, goState: func(pre mState) mState {
					s := pre.clone()
					roles := rolesOf("contributor", "member")
					s.Briefs["cm"] = mBrief{UserID: sp("D"), Roles: roles}
					d := s.Docs["cm"]
					d.UserID, d.Roles = sp("D"), roles
					s.Docs["cm"] = d
					s.SpaceUsers = append(s.SpaceUsers, "D")
					s.ModuleUsers = append(s.ModuleUsers, "D")
					r := s.UserRecords["D"]
					r.SpaceIDs = []string{modelSpaceID}
					// The user record names member only; the brief, which the
					// manager table reads, carries contributor.
					r.Spaces = map[string]mSpaceEntry{modelSpaceID: {ContactID: "cm", Roles: rolesOf("member")}}
					s.UserRecords["D"] = r
					return s
				}},
		}},
		// F13-order: both refuse, with different classes. cE carries
		// contributor and binds E, so the model stops at 5a and Go at its
		// binding check.
		{ac: "finding:F13-order", name: "A2 self-joins cE, bound to E", fixture: fx(), steps: []acStep{
			{op: mop("A2", "ensureMember").on("cE").withUser("A2").by("self_join"), divergence: "F13-order",
				modelClass: classForbidden, modelState: unchanged, goClass: classBadRequest, goState: unchanged},
		}},
		{ac: "self-join-acquires-no-authority", name: "A re-joins cA (exempt)", fixture: fx(), steps: []acStep{
			expect(mop("A", "ensureMember").on("cA").withUser("A").by("self_join"), classOK),
		}},
		{ac: "finding:F4+F11", name: "an archived owner restores their own authority brief", fixture: fx(), steps: []acStep{
			{op: mop("A2", "setStatus").status("archived", "cA"), want: classOK, divergence: "F4",
				modelClass: classOK, modelState: func(pre mState) mState {
					s := archivedA(pre)
					revoke(&s, "A")
					return s
				},
				goClass: classOK, goState: archivedA},
			{op: setRolesOp("A", "cA", []string{"adult"}, nil), want: classOK, divergence: "F11",
				modelClass: classOK, modelState: func(pre mState) mState {
					s := pre.clone()
					d := s.Docs["cA"]
					d.Roles = rolesOf("adult", "contributor", "creator", "member", "owner")
					s.Docs["cA"] = d
					return s
				},
				goClass: classOK, goState: func(pre mState) mState {
					s := pre.clone()
					d := s.Docs["cA"]
					d.Roles = rolesOf("adult", "contributor", "creator", "member", "owner")
					s.Docs["cA"] = d
					s.Briefs["cA"] = mBrief{UserID: sp("A"), Roles: d.Roles}
					return s
				}},
		}},
		{ac: "finding:M3", name: "an archived member's contact deleted by an ordinary member", fixture: fx(), steps: []acStep{
			expect(mop("A", "archiveContact").on("cA"), classOK),
			expect(mop("C", "deleteContact").on("cA"), classOK),
		}},
	}
}

// isRuleID reports whether id is one of the listed divergences the random
// runs have a rule for. A pin of an unlisted finding must stay unexplained by
// every rule.
func isRuleID(id string) bool {
	for _, r := range membershipDivergences {
		if r.id == id {
			return true
		}
	}
	return false
}

// acNotices pins the notices the departure AC names, on top of the model
// comparison (which already compares notices on every step).
var acNotices = map[string][][]mNotice{
	"departure-notified-once-committed/remove commits; a refused write adds none (M11)": {{}, {notice("cC", "C")}},
	"departure-notified-once-committed/archive then remove":                             {{notice("cC", "C")}, {notice("cC", "C")}},
	"role-edit-ending-membership-gated/C on drifted cB refused":                         {{}},
	"role-edit-ending-membership-gated/B on drifted cC allowed, notified":               {{notice("cC", "C")}},
	"role-edit-ending-membership-gated/C on own drifted cC allowed, notified":           {{notice("cC", "C")}},
}

func runAcceptanceCases(t *testing.T, oracle string) map[string]any {
	cases := membershipAcceptanceCases()
	runs := make([][]*stepRecord, len(cases))
	var all []*stepRecord
	for i, c := range cases {
		ops := make([]mOp, len(c.steps))
		for j, s := range c.steps {
			ops[j] = s.op
		}
		steps := runSequence(t, c.fixture, ops)
		runs[i] = steps
		all = append(all, steps...)
	}
	askOracle(t, oracle, all)

	failed := false
	agreed, pinned := 0, map[string]int{}
	var failures []string
	acs := map[string]bool{}
	for i, c := range cases {
		key := c.ac
		if c.name != "" {
			key += "/" + c.name
		}
		acs[c.ac] = true
		t.Run(key, func(t *testing.T) {
			for j, s := range c.steps {
				r := runs[i][j]
				fail := func(format string, args ...any) {
					t.Helper()
					msg := fmt.Sprintf("step %d %s: %s", j+1, s.op, fmt.Sprintf(format, args...))
					failures = append(failures, key+": "+msg)
					t.Error(msg)
				}
				if want := acNotices[key]; want != nil {
					if d := diffStates(stateWithNotices(r.post, want[j]), r.post); len(d) > 0 {
						fail("AC notices: %s", strings.Join(d, "; "))
					}
				}
				if s.divergence == "" {
					v := compareStep(r)
					if !v.agree {
						why := "unexplained"
						if v.divergence != "" {
							why = "matches rule " + v.divergence + ", but this AC step is not pinned as a divergence"
						}
						fail("Go and the model disagree (%s):\n  model: %s %s %s\n  go:    %s %s\n  %s", why,
							r.answer.class(), r.answer.Check, r.answer.Reason, r.goStep.class, r.goStep.err, strings.Join(v.diffs, "\n  "))
						continue
					}
					if s.want != "" && r.answer.class() != s.want {
						fail("both answered %s (%s), the AC names %s", r.answer.class(), r.answer.Check, s.want)
						continue
					}
					agreed++
					continue
				}
				// A pinned divergence: both sides exactly as written.
				if r.answer.class() != s.modelClass {
					fail("model class %s (%s %s), pinned %s", r.answer.class(), r.answer.Check, r.answer.Reason, s.modelClass)
				}
				if s.want != "" && s.modelClass != s.want {
					fail("pinned model class %s is not the AC's %s", s.modelClass, s.want)
				}
				if d := diffStates(s.modelState(r.pre), *r.answer.State); len(d) > 0 {
					fail("model state differs from the pin: %s", strings.Join(d, "; "))
				}
				if r.goStep.class != s.goClass {
					fail("go class %s (%s), pinned %s", r.goStep.class, r.goStep.err, s.goClass)
				}
				if d := diffStates(s.goState(r.pre), r.post); len(d) > 0 {
					fail("go state differs from the pin: %s", strings.Join(d, "; "))
				}
				v := compareStep(r)
				if v.agree {
					fail("STALE PIN: %s no longer diverges; Go now agrees with the model", s.divergence)
				} else if v.divergence != s.divergence && (v.divergence != "" || isRuleID(s.divergence)) {
					fail("pinned as %s, but the random-run rules explain it as %q", s.divergence, v.divergence)
				}
				if !t.Failed() {
					pinned[s.divergence]++
				}
			}
			if t.Failed() {
				failed = true
			}
		})
	}
	acList := make([]string, 0, len(acs))
	var findingCases []string
	for ac := range acs {
		if strings.HasPrefix(ac, "finding:") {
			findingCases = append(findingCases, strings.TrimPrefix(ac, "finding:"))
			continue
		}
		acList = append(acList, ac)
	}
	slices.Sort(findingCases)
	slices.Sort(acList)
	b, _ := json.Marshal(pinned)
	t.Logf("acceptance: %d cases over %d ACs (+ finding cases %v), %d steps: %d agree, pinned divergences %s",
		len(cases), len(acList), findingCases, len(all), agreed, b)
	return map[string]any{
		"cases":              len(cases),
		"acceptanceCriteria": acList,
		"modelOnly":          []string{"non-default-policy-branches"},
		"findingCases":       findingCases,
		"steps":              len(all),
		"agree":              agreed,
		"pinnedDivergences":  pinned,
		"failures":           failures,
		"failed":             failed,
	}
}
