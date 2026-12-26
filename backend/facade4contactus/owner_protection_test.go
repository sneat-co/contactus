package facade4contactus

// The two rules that protect a Space's owners (founder, 2026-12-26; REQs
// grantors-ended-by-grantors and last-owner-stays of
// spec/features/space-membership), through the facades the routes call.

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	lastOwnerText           = "a space must have an owner: make someone else an owner first, or archive the space"
	ownerOrAdminRequireText = "only an owner or admin can archive or remove an owner or admin"
)

// endingOps are all the ways caller can end contact's membership.
func endingOps(caller, contact string) []mOp {
	return []mOp{
		mop(caller, "removeMember").on(contact),
		mop(caller, "archiveContact").on(contact),
		mop(caller, "setStatus").status("archived", contact),
		mop(caller, "setStatus").status("deleted", contact),
		mop(caller, "deleteContact").on(contact),
	}
}

// requireRefused runs op on fixture and requires the refusal, its text, and
// that nothing was written or notified.
func requireRefused(t *testing.T, fixture mState, op mOp, class, text string) {
	t.Helper()
	w := seedMembershipDB(t, fixture)
	defer w.close()
	before := w.rawSnapshot()
	g := w.runOp(op)
	require.Equal(t, class, g.class, "%s: %s", op, g.err)
	require.Contains(t, g.err, text, "%s", op)
	require.Empty(t, g.committed, "%s: a refused change writes nothing", op)
	require.Empty(t, diffSnapshots(before, w.rawSnapshot()), "%s: a refused change writes nothing", op)
	require.Empty(t, g.notices, "%s", op)
}

func requireAllowed(t *testing.T, fixture mState, op mOp) mState {
	t.Helper()
	w := seedMembershipDB(t, fixture)
	defer w.close()
	g := w.runOp(op)
	require.Equal(t, classOK, g.class, "%s: %s", op, g.err)
	return w.project()
}

// oneOwner is the fixture after A2 stepped down: A is the only owner.
func oneOwner() mState {
	return fxWith(func(s *mState) {
		s.Docs["cA2"] = mDoc{UserID: sp("A2"), Roles: rolesOf("member"), Status: "active"}
		s.Briefs["cA2"] = mBrief{UserID: sp("A2"), Roles: rolesOf("member")}
	})
}

// withContact adds a contact with these document and brief roles.
func withContact(id string, user *string, docRoles, briefRoles []string) func(s *mState) {
	return func(s *mState) {
		s.Docs[id] = mDoc{UserID: user, Roles: docRoles, Status: "active"}
		s.Briefs[id] = mBrief{UserID: user, Roles: briefRoles}
	}
}

func TestOwnerProtection_ContributorCannotEndGrantors(t *testing.T) {
	t.Run("owners and admins", func(t *testing.T) {
		for _, contact := range []string{"cA", "cA2", "cB"} {
			for _, op := range endingOps("E", contact) {
				requireRefused(t, fx(), op, classForbidden, ownerOrAdminRequireText)
			}
		}
	})
	t.Run("the role on the document or the brief is enough, with or without a user", func(t *testing.T) {
		for name, edit := range map[string]func(s *mState){
			"creator on the document": withContact("cG", nil, rolesOf("creator"), rolesOf()),
			"admin on the brief":      withContact("cG", nil, rolesOf(), rolesOf("admin")),
			"owner, bound to D":       withContact("cG", sp("D"), rolesOf("owner"), rolesOf("owner")),
		} {
			t.Run(name, func(t *testing.T) {
				for _, op := range endingOps("E", "cG") {
					requireRefused(t, fxWith(edit), op, classForbidden, ownerOrAdminRequireText)
				}
				for _, op := range endingOps("C", "cG") {
					requireRefused(t, fxWith(edit), op, classForbidden, "required to manage space membership")
				}
				for _, op := range endingOps("B", "cG") {
					requireAllowed(t, fxWith(edit), op)
				}
			})
		}
	})
	t.Run("in a cascade", func(t *testing.T) {
		cascade := fxWith(func(s *mState) {
			s.Docs["cP"] = mDoc{Roles: rolesOf(), Status: "active", Children: []string{"cB"}}
			s.Briefs["cP"] = mBrief{Roles: rolesOf()}
		})
		requireRefused(t, cascade, mop("E", "deleteContact").on("cP"), classForbidden, ownerOrAdminRequireText)
		requireRefused(t, cascade, mop("E", "setStatus").status("archived", "cP"), classForbidden, ownerOrAdminRequireText)
		requireRefused(t, fx(), mop("E", "setStatus").status("archived", "cC", "cB"), classForbidden, ownerOrAdminRequireText)
	})
	t.Run("a role edit that would drop member from an admin's brief", func(t *testing.T) {
		requireRefused(t, fxRoleDrift(), setRolesOp("E", "cB", []string{"adult"}, nil), classForbidden, ownerOrAdminRequireText)
	})
	t.Run("a contributor still ends ordinary members, and leaves", func(t *testing.T) {
		for _, op := range append(endingOps("E", "cC"), endingOps("E", "cE")...) {
			requireAllowed(t, fx(), op)
		}
	})
	t.Run("owners and admins keep their authority over each other", func(t *testing.T) {
		for _, op := range append(endingOps("B", "cA"), endingOps("A2", "cB")...) {
			requireAllowed(t, fx(), op)
		}
	})
}

func TestOwnerProtection_LastOwnerStays(t *testing.T) {
	stepDown := func(caller string) mOp { return setRolesOp(caller, "cA", nil, []string{"owner"}) }
	t.Run("whoever asks", func(t *testing.T) {
		for _, caller := range []string{"A", "B"} {
			for _, op := range append(endingOps(caller, "cA"), stepDown(caller)) {
				requireRefused(t, oneOwner(), op, classBadRequest, lastOwnerText)
			}
		}
	})
	t.Run("one of two owners may go", func(t *testing.T) {
		for _, op := range append(endingOps("A", "cA"), stepDown("A")) {
			requireAllowed(t, fx(), op)
		}
	})
	t.Run("the last owner may go once someone else is an owner", func(t *testing.T) {
		w := runFixOps(t, oneOwner(),
			expect(setRolesOp("A", "cC", []string{"owner"}, nil), classOK),
			expect(mop("A", "removeMember").on("cA"), classOK))
		requireSpaceUser(t, w.project(), "A", false)
	})
	t.Run("both owners at once", func(t *testing.T) {
		requireRefused(t, fx(), mop("B", "setStatus").status("archived", "cA", "cA2"), classBadRequest, lastOwnerText)
		cascade := fxWith(func(s *mState) {
			s.Docs["cP"] = mDoc{Roles: rolesOf(), Status: "active", Children: []string{"cA", "cA2"}}
			s.Briefs["cP"] = mBrief{Roles: rolesOf()}
		})
		requireRefused(t, cascade, mop("B", "deleteContact").on("cP"), classBadRequest, lastOwnerText)
		requireRefused(t, cascade, mop("B", "setStatus").status("deleted", "cP"), classBadRequest, lastOwnerText)
	})
	t.Run("a role edit whose copy strips owner from the brief", func(t *testing.T) {
		drift := func(s *mState) {
			s.Docs["cA"] = mDoc{UserID: sp("A"), Roles: rolesOf("member", "creator", "contributor"), Status: "active"}
		}
		fixture := oneOwner()
		drift(&fixture)
		requireRefused(t, fixture.normalized(), setRolesOp("B", "cA", []string{"adult"}, nil), classBadRequest, lastOwnerText)
		requireAllowed(t, fxWith(drift), setRolesOp("B", "cA", []string{"adult"}, nil))
	})
	t.Run("a duplicate that alone carries the owner's role", func(t *testing.T) {
		// Ending cDup ends nobody's access: A's record names cA.
		fixture := oneOwner()
		withContact("cA", sp("A"), rolesOf("member"), rolesOf("member"))(&fixture)
		withContact("cDup", sp("A"), rolesOf("owner"), rolesOf("owner"))(&fixture)
		for _, op := range []mOp{
			mop("B", "setStatus").status("archived", "cDup"),
			mop("B", "deleteContact").on("cDup"),
			mop("B", "removeMember").on("cDup"),
		} {
			requireRefused(t, fixture.normalized(), op, classBadRequest, lastOwnerText)
		}
	})
	t.Run("the contact the owner's record names, without its brief", func(t *testing.T) {
		// A stays an owner through cDup's brief until cA's ending ends A's access.
		fixture := oneOwner()
		delete(fixture.Briefs, "cA")
		withContact("cDup", sp("A"), rolesOf("owner"), rolesOf("owner"))(&fixture)
		for _, op := range []mOp{
			mop("B", "archiveContact").on("cA"),
			mop("B", "setStatus").status("archived", "cA"),
			mop("B", "deleteContact").on("cA"),
		} {
			requireRefused(t, fixture.normalized(), op, classBadRequest, lastOwnerText)
		}
	})
	t.Run("an owner's brief that binds nobody in the space is no owner", func(t *testing.T) {
		fixture := oneOwner()
		withContact("cOut", sp("D"), rolesOf("owner"), rolesOf("owner"))(&fixture)
		withContact("cNobody", nil, rolesOf("owner"), rolesOf("owner"))(&fixture)
		requireRefused(t, fixture.normalized(), mop("A", "removeMember").on("cA"), classBadRequest, lastOwnerText)
	})
	t.Run("a space without an owner is not frozen", func(t *testing.T) {
		fixture := oneOwner()
		withContact("cA", sp("A"), rolesOf("member", "admin"), rolesOf("member", "admin"))(&fixture)
		for _, op := range append(endingOps("B", "cA"), endingOps("C", "cC")...) {
			requireAllowed(t, fixture.normalized(), op)
		}
		requireAllowed(t, fixture.normalized(), setRolesOp("B", "cC", []string{"owner"}, nil))
	})
	t.Run("the very last user keeps their own refusal", func(t *testing.T) {
		fixture := fxWith(func(s *mState) {
			s.SpaceUsers, s.ModuleUsers = []string{"A"}, []string{"A"}
			for id := range s.Briefs {
				if id != "cA" {
					delete(s.Briefs, id)
				}
			}
			for user, rec := range s.UserRecords {
				if user != "A" {
					rec.SpaceIDs = slices.Clone(rec.SpaceIDs[:0])
					rec.Spaces = nil
					s.UserRecords[user] = rec
				}
			}
		})
		for _, op := range endingOps("A", "cA") {
			requireRefused(t, fixture, op, classBadRequest, "the last member cannot leave the space; delete the space instead")
		}
	})
}
