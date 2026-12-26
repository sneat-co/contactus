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
	"fmt"
	"slices"
	"strings"
	"testing"
)

// acStep is one op of an acceptance case.
type acStep struct {
	op   mOp
	want string // the class the AC names for this step ("" = setup step, any agreed class)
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

func notice(contact, user string) mNotice {
	return mNotice{Extension: membershipExtensionID, Space: modelSpaceID, Contact: contact, User: user}
}

// afterRemovingA is the fixture after A2 called removeMember(cA): cA's
// document is active, binds A, roles [creator, owner, contributor]; no brief;
// A is not a Space user; plus cZ (unbound, [member], archived, no brief).
func restoreFixture() mState {
	return fxWith(func(s *mState) {
		s.Docs["cZ"] = mDoc{Roles: rolesOf("member"), Status: "archived"}
	})
}

// withoutMemberA is the fixture with cA without member, still binding Space
// user A. archiveContact made this state until 2026-12-26; no modelled
// operation makes it now.
func withoutMemberA() mState {
	return fxWith(func(s *mState) {
		s.Docs["cA"] = mDoc{UserID: sp("A"), Roles: rolesOf("creator", "owner", "contributor"), Status: "active"}
		s.Briefs["cA"] = mBrief{UserID: sp("A"), Roles: rolesOf("creator", "owner", "contributor")}
	})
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
	// F9 (fixed): a created contact binds no user; the route refuses a
	// client-supplied binding while decoding the body.
	f9 := func(user string) acCase {
		return acCase{ac: "created-contact-binds-no-user", name: "user " + user, fixture: fx(), steps: []acStep{
			expect(mop("C", "createMember").withRoles().withUser(user).withID("nuser"), classBadRequest),
		}}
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
		{ac: "brief-without-member-cannot-create", fixture: withoutMemberA(), steps: []acStep{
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
		// F10 (fixed): cA's document still binds A after the removal.
		{ac: "binding-is-unique", name: "(c)", fixture: fx(), steps: []acStep{
			removeAByA2,
			expect(mop("A2", "ensureMember").on("cK").withUser("A").by("manager"), classBadRequest),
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
		// F14 (fixed): an unknown status is refused at the request, as
		// BadRequest, before check 0, for an outsider and a member alike.
		{ac: "finding:F14", name: "unknown status", fixture: fx(), steps: []acStep{
			expect(mop("D", "setStatus").status("bogus", "cC"), classBadRequest),
			expect(mop("B", "setStatus").status("bogus", "cC"), classBadRequest),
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
			expect(mop("A", "archiveContact").on("cA"), classBadRequest),
		}},
		{ac: "archive-ends-access", name: "C archives own", fixture: fx(), steps: []acStep{
			expect(mop("C", "archiveContact").on("cB"), classForbidden),
			expect(mop("C", "archiveContact").on("cC"), classOK),
			expect(mop("C", "archiveContact").on("cC"), classUnauthorized),
		}},
		{ac: "archive-ends-access", name: "B archives C, restores the contact and adds C again", fixture: fxWith(withDefaultSpaceS), steps: []acStep{
			expect(mop("B", "archiveContact").on("cC"), classOK),
			expect(mop("B", "setStatus").status("active", "cC"), classOK),
			expect(mop("C", "editContact").on("cC"), classUnauthorized),
			expect(mop("B", "ensureMember").on("cC").withUser("C").by("manager"), classOK),
			expect(mop("C", "editContact").on("cC"), classOK),
		}},
		{ac: "archive-ends-access", name: "a contact of no user keeps its brief", fixture: fx(), steps: []acStep{
			expect(mop("C", "archiveContact").on("cK"), classForbidden),
			expect(mop("B", "archiveContact").on("cK"), classOK),
		}},
		{ac: "archive-ends-access", name: "a contact without member that binds a Space user", fixture: withoutMemberA(), steps: []acStep{
			expect(mop("C", "archiveContact").on("cA"), classForbidden),
			expect(mop("B", "archiveContact").on("cA"), classOK),
		}},
		{ac: "archive-ends-access", name: "a stale duplicate ends no access", fixture: fxWith(func(s *mState) {
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cDup"] = mBrief{UserID: sp("C"), Roles: rolesOf("member")}
		}), steps: []acStep{
			expect(mop("B", "archiveContact").on("cDup"), classOK),
			expect(mop("B", "archiveContact").on("cC"), classOK),
		}},
		{ac: "contributor-cannot-end-grantors", name: "E on owner cA and admin cB", fixture: fx(), steps: []acStep{
			expect(mop("E", "removeMember").on("cA"), classForbidden),
			expect(mop("E", "archiveContact").on("cA"), classForbidden),
			expect(mop("E", "setStatus").status("archived", "cC", "cB"), classForbidden),
			expect(mop("E", "deleteContact").on("cB"), classForbidden),
			expect(mop("B", "archiveContact").on("cA"), classOK),
			expect(mop("E", "archiveContact").on("cC"), classOK),
			expect(mop("E", "removeMember").on("cE"), classOK),
		}},
		{ac: "contributor-cannot-end-grantors", name: "a contact of no user that holds owner", fixture: fxWith(withContact("cG", nil, rolesOf("owner"), rolesOf("owner"))), steps: []acStep{
			expect(mop("E", "archiveContact").on("cG"), classForbidden),
			expect(mop("C", "setStatus").status("archived", "cG"), classForbidden),
			expect(mop("E", "deleteContact").on("cG"), classForbidden),
			expect(mop("B", "deleteContact").on("cG"), classOK),
		}},
		{ac: "last-owner-stays", name: "A is the only owner", fixture: oneOwner(), steps: []acStep{
			expect(mop("A", "removeMember").on("cA"), classBadRequest),
			expect(mop("A", "archiveContact").on("cA"), classBadRequest),
			expect(mop("B", "setStatus").status("archived", "cA"), classBadRequest),
			expect(mop("B", "deleteContact").on("cA"), classBadRequest),
			expect(setRolesOp("A", "cA", nil, []string{"owner"}), classBadRequest),
			expect(setRolesOp("B", "cA", nil, []string{"owner"}), classBadRequest),
			expect(setRolesOp("A", "cC", []string{"owner"}, nil), classOK),
			expect(mop("A", "removeMember").on("cA"), classOK),
		}},
		{ac: "user-record-mirrors-roles", name: "promote and step down", fixture: fx(), steps: []acStep{
			expect(setRolesOp("A", "cC", []string{"owner", "group:x"}, nil), classOK),
			expect(setRolesOp("C", "cA", nil, []string{"owner"}), classOK),
			expect(mop("B", "ensureMember").on("cC").withUser("C").by("manager"), classOK),
		}},
		{ac: "user-record-mirrors-roles", name: "a re-created brief", fixture: fxWith(func(s *mState) {
			delete(s.Briefs, "cC")
			s.Docs["cC"] = mDoc{UserID: sp("C"), Roles: rolesOf("child", "member"), Status: "active"}
			delete(s.Briefs, "cE")
			s.Docs["cE"] = mDoc{UserID: sp("E"), Roles: rolesOf("adult"), Status: "active"}
		}), steps: []acStep{
			expect(mop("B", "setStatus").status("active", "cC"), classOK),
			expect(mop("B", "editContact").on("cE"), classOK),
			expect(setRolesOp("B", "cE", nil, []string{"adult"}), classOK),
		}},
		{ac: "user-record-mirrors-roles", name: "a stale duplicate, and a user without access", fixture: fxWith(func(s *mState) {
			withContact("cDup", sp("C"), rolesOf(), rolesOf())(s)
			withContact("cOut", sp("D"), rolesOf("customer"), rolesOf("customer"))(s)
		}), steps: []acStep{
			expect(setRolesOp("A", "cDup", []string{"admin"}, nil), classOK),
			expect(setRolesOp("A", "cOut", []string{"admin"}, nil), classOK),
		}},
		{ac: "last-owner-stays", name: "both owners in one call", fixture: fx(), steps: []acStep{
			expect(mop("B", "setStatus").status("archived", "cA", "cA2"), classBadRequest),
			expect(mop("B", "setStatus").status("archived", "cA"), classOK),
			expect(mop("B", "setStatus").status("archived", "cA2"), classBadRequest),
		}},
		{ac: "membership-ending-delete-and-status-gated", name: "F5 fixed by #204: C refused on cB", fixture: fx(), steps: []acStep{
			expect(mop("C", "deleteContact").on("cB"), classForbidden),
			expect(mop("C", "setStatus").status("archived", "cB"), classForbidden),
		}},
		{ac: "membership-ending-delete-and-status-gated", name: "B deletes cC (gate passes)", fixture: fx(), steps: []acStep{
			expect(mop("B", "deleteContact").on("cC"), classOK),
		}},
		{ac: "membership-ending-delete-and-status-gated", name: "C deletes cC (gate passes)", fixture: fx(), steps: []acStep{
			expect(mop("C", "deleteContact").on("cC"), classOK),
		}},
		{ac: "membership-ending-delete-and-status-gated", name: "C deletes cK (no user)", fixture: fx(), steps: []acStep{
			expect(mop("C", "deleteContact").on("cK"), classOK),
		}},
		{ac: "membership-ending-keeps-projections", name: "B setStatus archived cC", fixture: fx(), steps: []acStep{
			expect(mop("B", "setStatus").status("archived", "cC"), classOK),
		}},
		{ac: "delete-removes-descendant-briefs", name: "F6 fixed by #204", fixture: fxWith(func(s *mState) {
			s.Docs["cP"] = mDoc{Roles: rolesOf("member"), Status: "active", Children: []string{"cK"}}
			s.Briefs["cP"] = mBrief{Roles: rolesOf("member")}
		}), steps: []acStep{
			expect(mop("B", "deleteContact").on("cP"), classOK),
		}},
		// F3 and F11 (fixed): re-creating cA's brief would write creator,
		// owner and contributor for a caller with no grantor role; an
		// archived document gets no brief.
		{ac: "contact-edit-cannot-restore-briefs", name: "C setStatus active cA", fixture: restoreFixture(), steps: []acStep{
			removeAByA2,
			expect(mop("C", "setStatus").status("active", "cA"), classForbidden),
		}},
		{ac: "contact-edit-cannot-restore-briefs", name: "C setRoles cA add adult", fixture: restoreFixture(), steps: []acStep{
			removeAByA2,
			expect(setRolesOp("C", "cA", []string{"adult"}, nil), classForbidden),
		}},
		{ac: "contact-edit-cannot-restore-briefs", name: "B setRoles cZ add adult", fixture: restoreFixture(), steps: []acStep{
			removeAByA2,
			expect(setRolesOp("B", "cZ", []string{"adult"}, nil), classOK),
		}},
		{ac: "contact-edit-cannot-restore-briefs", name: "A2 restores A's brief (grantor, not A's own)", fixture: restoreFixture(), steps: []acStep{
			removeAByA2,
			expect(mop("A2", "setStatus").status("active", "cA"), classOK),
		}},
		{ac: "departure-notified-once-committed", name: "remove commits; a refused write adds none (M11)", fixture: fx(), steps: []acStep{
			expect(mop("C", "removeMember").on("cB"), classForbidden),
			expect(mop("B", "removeMember").on("cC"), classOK),
		}},
		{ac: "departure-notified-once-committed", name: "archive then remove", fixture: fx(), steps: []acStep{
			expect(mop("C", "archiveContact").on("cC"), classOK),
			expect(mop("B", "removeMember").on("cC"), classOK),
		}},
		{ac: "departure-notified-once-committed", name: "remove a contact that already lacks member", fixture: withoutMemberA(), steps: []acStep{
			expect(mop("B", "removeMember").on("cA"), classOK),
		}},
		// F13 (fixed): a self-join confers no authority-conferring role.
		{ac: "self-join-acquires-no-authority", name: "D self-joins cm, which carries contributor", fixture: fx(), steps: []acStep{
			expect(mop("B", "createContact").withRoles("contributor").withID("cm"), classOK),
			expect(mop("D", "ensureMember").on("cm").withUser("D").by("self_join"), classForbidden),
		}},
		// F13-order (fixed): the authority check comes before the binding
		// check, so a self-join onto cE (contributor, bound to E) is
		// Forbidden, not BadRequest.
		{ac: "finding:F13-order", name: "A2 self-joins cE, bound to E", fixture: fx(), steps: []acStep{
			expect(mop("A2", "ensureMember").on("cE").withUser("A2").by("self_join"), classForbidden),
		}},
		{ac: "self-join-acquires-no-authority", name: "A re-joins cA (exempt)", fixture: fx(), steps: []acStep{
			expect(mop("A", "ensureMember").on("cA").withUser("A").by("self_join"), classOK),
		}},
		// F4 and F11 (fixed): archiving A's contact ends A's access, and A
		// can no longer restore their own authority brief.
		{ac: "finding:F4+F11", name: "an archived owner cannot restore their own authority brief", fixture: fx(), steps: []acStep{
			expect(mop("A2", "setStatus").status("archived", "cA"), classOK),
			expect(setRolesOp("A", "cA", []string{"adult"}, nil), classUnauthorized),
		}},
		// M3 (fixed in the Feature, the model and Go): once cA lost member,
		// its brief still binds Space user A, so deleting it is gated and
		// ends A's access.
		{ac: "finding:M3", name: "a contact without member: an ordinary member is refused", fixture: withoutMemberA(), steps: []acStep{
			expect(mop("C", "deleteContact").on("cA"), classForbidden),
			expect(mop("C", "setStatus").status("archived", "cA"), classForbidden),
		}},
		{ac: "finding:M3", name: "a contact without member: a manager ends the access", fixture: withoutMemberA(), steps: []acStep{
			expect(mop("B", "deleteContact").on("cA"), classOK),
		}},
		// A stale duplicate contact (only its document binds C) ends no
		// access: C keeps their membership through cC.
		{ac: "finding:M3", name: "a stale duplicate contact ends no access", fixture: fxWith(func(s *mState) {
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cDup"] = mBrief{Roles: rolesOf("member")}
		}), steps: []acStep{
			expect(mop("B", "deleteContact").on("cDup"), classOK),
		}},
		// Review r1 of PR #213, blocker: a role edit copies the document's
		// whole role set onto the brief, so on a drifted contact the
		// effective change to the brief takes check 4's rules (setRoles 7b).
		{ac: "finding:R1-brief-role-delta", name: "the copy would add admin to C's own brief", fixture: fxWith(func(s *mState) {
			s.Docs["cC"] = mDoc{UserID: sp("C"), Roles: rolesOf("admin", "member"), Status: "active"}
		}), steps: []acStep{
			expect(setRolesOp("C", "cC", []string{"adult"}, nil), classForbidden),
			expect(setRolesOp("E", "cC", []string{"adult"}, nil), classForbidden),
			expect(setRolesOp("B", "cC", []string{"adult"}, nil), classOK),
		}},
		{ac: "finding:R1-brief-role-delta", name: "the copy would strip owner from A's brief", fixture: fxWith(func(s *mState) {
			s.Docs["cA"] = mDoc{UserID: sp("A"), Roles: rolesOf("member", "creator", "contributor"), Status: "active"}
		}), steps: []acStep{
			expect(setRolesOp("C", "cA", []string{"adult"}, nil), classForbidden),
			expect(setRolesOp("A2", "cA", []string{"adult"}, nil), classOK),
		}},
		// Review r1, major 1: ending a stale duplicate whose brief binds C
		// while C's record names cC revokes nobody and notifies no departure.
		{ac: "finding:R1-ending-ownership", name: "a stale duplicate with a bound brief", fixture: fxWith(func(s *mState) {
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cDup"] = mBrief{UserID: sp("C"), Roles: rolesOf("member")}
		}), steps: []acStep{
			expect(mop("B", "deleteContact").on("cDup"), classOK),
			expect(mop("B", "setStatus").status("archived", "cC"), classOK),
		}},
		{ac: "finding:R1-ending-ownership", name: "C ends their own stale duplicate", fixture: fxWith(func(s *mState) {
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cDup"] = mBrief{UserID: sp("C"), Roles: rolesOf("member")}
		}), steps: []acStep{
			expect(mop("C", "setStatus").status("archived", "cDup"), classOK),
		}},
		// The contact C's record names has lost its brief (legacy drift):
		// ending it ends the access nothing else represents.
		{ac: "finding:R1-ending-ownership", name: "a document-only binding named by the user record", fixture: fxWith(func(s *mState) {
			delete(s.Briefs, "cC")
		}), steps: []acStep{
			expect(mop("D", "setStatus").status("archived", "cC"), classUnauthorized),
			expect(mop("E", "setStatus").status("archived", "cC"), classOK),
		}},
		{ac: "finding:R1-ending-ownership", name: "a document-only binding named by the user record, by an ordinary member", fixture: fxWith(func(s *mState) {
			delete(s.Briefs, "cC")
		}), steps: []acStep{
			expect(mop("A2", "archiveContact").on("cA2"), classOK),
			expect(mop("C", "deleteContact").on("cC"), classOK),
		}},
		{ac: "finding:R1-ending-ownership", name: "the named contact ends while a duplicate's brief survives", fixture: fxWith(func(s *mState) {
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cDup"] = mBrief{UserID: sp("C"), Roles: rolesOf("member")}
		}), steps: []acStep{
			expect(mop("B", "setStatus").status("archived", "cC"), classOK),
		}},
		{ac: "finding:R1-binding-competition", name: "restoring an ended contact whose user was bound again", fixture: fx(), steps: []acStep{
			expect(mop("B", "setStatus").status("archived", "cC"), classOK),
			expect(mop("B", "ensureMember").on("cK").withUser("C").by("manager"), classOK),
			expect(mop("B", "setStatus").status("active", "cC"), classBadRequest),
		}},
		{ac: "finding:R1-binding-competition", name: "restoring a deleted contact whose user was bound again", fixture: fx(), steps: []acStep{
			expect(mop("B", "deleteContact").on("cC"), classOK),
			expect(mop("B", "ensureMember").on("cK").withUser("C").by("manager"), classOK),
			expect(mop("B", "setStatus").status("active", "cC"), classBadRequest),
			expect(setRolesOp("B", "cC", []string{"adult"}, nil), classOK),
		}},
		{ac: "finding:R1-binding-competition", name: "restoring two contacts that bind one user in one call", fixture: fx(), steps: []acStep{
			expect(mop("B", "setStatus").status("archived", "cC"), classOK),
			expect(mop("B", "ensureMember").on("cK").withUser("C").by("manager"), classOK),
			expect(mop("B", "setStatus").status("archived", "cK"), classOK),
			expect(mop("B", "setStatus").status("active", "cC", "cK"), classBadRequest),
			expect(mop("B", "setStatus").status("active", "cK"), classOK),
		}},
		// A contact edit that would re-create a brief binding a user another
		// brief binds is refused (setRoles/editContact check 8b).
		{ac: "finding:R1-binding-competition", name: "an edit re-creating a second brief for one user", fixture: fxWith(func(s *mState) {
			s.Docs["cDupC"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
		}), steps: []acStep{
			expect(mop("B", "editContact").on("cDupC"), classBadRequest),
			expect(setRolesOp("B", "cDupC", []string{"adult"}, nil), classBadRequest),
		}},
		// Review r2, major 1: check 3b covers every binding a restore activates.
		{ac: "finding:R2-restore-activations", name: "a reactivated descendant whose user was bound again", fixture: fxWith(func(s *mState) {
			s.Docs["cP"] = mDoc{Roles: rolesOf("member"), Status: "active", Children: []string{"cC"}}
			s.Briefs["cP"] = mBrief{Roles: rolesOf("member")}
		}), steps: []acStep{
			expect(mop("B", "setStatus").status("archived", "cP"), classOK),
			expect(mop("B", "ensureMember").on("cK").withUser("C").by("manager"), classOK),
			expect(mop("B", "setStatus").status("active", "cP"), classBadRequest),
		}},
		{ac: "finding:R2-restore-activations", name: "a restored document against an active document without a brief", fixture: fxWith(func(s *mState) {
			s.Docs["cOldA"] = mDoc{UserID: sp("A"), Roles: rolesOf("member"), Status: "archived"}
		}), steps: []acStep{
			removeAByA2,
			expect(mop("B", "setStatus").status("active", "cOldA"), classBadRequest),
		}},
		{ac: "finding:R2-restore-activations", name: "a descendant and a listed contact binding one user", fixture: fxWith(func(s *mState) {
			s.Docs["cP"] = mDoc{Roles: rolesOf("member"), Status: "active", Children: []string{"cOldD"}}
			s.Briefs["cP"] = mBrief{Roles: rolesOf("member")}
			s.Docs["cOldD"] = mDoc{UserID: sp("D"), Roles: rolesOf("member"), Status: "archived"}
			s.Docs["cOldD2"] = mDoc{UserID: sp("D"), Roles: rolesOf("member"), Status: "archived"}
		}), steps: []acStep{
			expect(mop("B", "setStatus").status("active", "cP", "cOldD2"), classBadRequest),
			expect(mop("B", "setStatus").status("active", "cP"), classOK),
		}},
		// Review r2, major 2: only a Space user's re-join skips the competition
		// check; a contact pre-bound for a newcomer is still checked.
		{ac: "finding:R2-binding-boundary", name: "a pre-bound contact for a user another active document binds", fixture: fxWith(func(s *mState) {
			s.Docs["cPre"] = mDoc{UserID: sp("D"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cPre"] = mBrief{UserID: sp("D"), Roles: rolesOf("member")}
			s.Docs["cOldD"] = mDoc{UserID: sp("D"), Roles: rolesOf("member"), Status: "active"}
		}), steps: []acStep{
			expect(mop("B", "ensureMember").on("cPre").withUser("D").by("manager"), classBadRequest),
		}},
		// Review r2, minor 1: the contact C's record names is confirmed by its
		// active document when its brief is missing.
		{ac: "finding:R1-ending-ownership", name: "the named contact's brief is missing", fixture: fxWith(func(s *mState) {
			delete(s.Briefs, "cC")
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cDup"] = mBrief{UserID: sp("C"), Roles: rolesOf("member")}
		}), steps: []acStep{
			expect(mop("B", "deleteContact").on("cDup"), classOK),
		}},
		// Review r1, major 2: the SSO re-sign-in of a bound member stays
		// idempotent despite a stale duplicate document; an archived stale
		// document binds nobody; every competing brief is checked.
		{ac: "finding:R1-binding-competition", name: "SSO re-sign-in with a stale duplicate document", fixture: fxWith(func(s *mState) {
			s.Docs["cDupC"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
		}), steps: []acStep{
			expect(mop("C", "ensureMember").on("cC").withUser("C").by("self_join"), classOK),
			expect(mop("C", "ensureMember").on("cC").withUser("C").by("self_join"), classOK),
		}},
		{ac: "finding:R1-binding-competition", name: "an archived stale document binds nobody", fixture: fxWith(func(s *mState) {
			s.Docs["cOldD"] = mDoc{UserID: sp("D"), Roles: rolesOf(), Status: "archived"}
		}), steps: []acStep{
			expect(mop("B", "ensureMember").on("cK").withUser("D").by("manager"), classOK),
		}},
		{ac: "finding:R1-binding-competition", name: "an active stale document competes", fixture: fxWith(func(s *mState) {
			s.Docs["cOldD"] = mDoc{UserID: sp("D"), Roles: rolesOf(), Status: "active"}
		}), steps: []acStep{
			expect(mop("B", "ensureMember").on("cK").withUser("D").by("manager"), classBadRequest),
		}},
		{ac: "finding:R1-binding-competition", name: "a second brief binding the user competes", fixture: fxWith(func(s *mState) {
			s.Briefs["cK"] = mBrief{UserID: sp("D"), Roles: rolesOf("member")}
			s.Briefs["cX"] = mBrief{UserID: sp("D"), Roles: rolesOf("member")}
			s.Docs["cX"] = mDoc{Roles: rolesOf("member"), Status: "active"}
		}), steps: []acStep{
			expect(mop("B", "ensureMember").on("cK").withUser("D").by("manager"), classBadRequest),
			expect(mop("B", "ensureMember").on("cX").withUser("D").by("manager"), classBadRequest),
		}},
		// deleteContact with a missing descendant document: refused up front
		// (Other), before the membership gate.
		{ac: "finding:D-delete-missing-doc", name: "a cascade child without a document", fixture: fxWith(func(s *mState) {
			s.Docs["cP"] = mDoc{Roles: rolesOf("member"), Status: "active", Children: []string{"cGhost"}}
			s.Briefs["cP"] = mBrief{Roles: rolesOf("member")}
		}), steps: []acStep{
			expect(mop("B", "deleteContact").on("cP"), classOther),
			expect(mop("B", "deleteContact").on("cNone"), classOther),
		}},
	}
}

// acNotices pins the notices the departure AC names, on top of the model
// comparison (which already compares notices on every step).
var acNotices = map[string][][]mNotice{
	"departure-notified-once-committed/remove commits; a refused write adds none (M11)": {{}, {notice("cC", "C")}},
	"departure-notified-once-committed/archive then remove":                             {{notice("cC", "C")}, {}},
	"departure-notified-once-committed/remove a contact that already lacks member":      {{notice("cA", "A")}},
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
	agreed := 0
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
				v := compareStep(r)
				if !v.agree {
					fail("Go and the model disagree:\n  model: %s %s %s\n  go:    %s %s\n  %s",
						r.answer.class(), r.answer.Check, r.answer.Reason, r.goStep.class, r.goStep.err, strings.Join(v.diffs, "\n  "))
					continue
				}
				if s.want != "" && r.answer.class() != s.want {
					fail("both answered %s (%s), the AC names %s", r.answer.class(), r.answer.Check, s.want)
					continue
				}
				agreed++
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
	t.Logf("acceptance: %d cases over %d ACs (+ finding cases %v), %d steps: %d agree",
		len(cases), len(acList), findingCases, len(all), agreed)
	return map[string]any{
		"cases":              len(cases),
		"acceptanceCriteria": acList,
		"modelOnly":          []string{"non-default-policy-branches"},
		"findingCases":       findingCases,
		"steps":              len(all),
		"agree":              agreed,
		"failures":           failures,
		"failed":             failed,
	}
}
