package facade4contactus

// Archiving a contact ends its user's access to the Space (founder,
// 2026-12-26; REQ archive-ends-membership of spec/features/space-membership).
// These tests drive the facades on the membership harness, whose DB refuses a
// read after a write in a transaction, as Firestore does.

import (
	"context"
	"slices"
	"testing"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/stretchr/testify/require"
)

func TestArchiveContact_EndsAccess(t *testing.T) {
	for name, op := range map[string]mOp{
		"a manager archives a member":  mop("B", "archiveContact").on("cC"),
		"a member archives themselves": mop("C", "archiveContact").on("cC"),
	} {
		t.Run(name, func(t *testing.T) {
			w := seedMembershipDB(t, fxWith(withDefaultSpaceS))
			defer w.close()
			g := w.runOp(op)
			require.Equal(t, classOK, g.class, g.err)
			s := w.project()
			requireSpaceUser(t, s, "C", false)
			require.Nil(t, s.UserRecords["C"].DefaultSpace, "a default pointing at the Space is cleared")
			require.NotContains(t, s.Briefs, "cC")
			doc := s.Docs["cC"]
			require.Empty(t, doc.Roles)
			require.Equal(t, "active", doc.Status, "archive_contact does not change the status")
			require.Equal(t, "C", strOrEmpty(doc.UserID))
			require.Equal(t, []mNotice{notice("cC", "C")}, g.notices, "each registered extension is told once")
			requireConsistent(t, s)

			require.Equal(t, classUnauthorized, w.runOp(mop("C", "createMember").withRoles().withID("nafter")).class)
		})
	}
}

// archive_contact, remove_space_member and set_contacts_status "archived" end
// the same access.
func TestArchiveContact_SameAccessAsTheOtherWaysOfEnding(t *testing.T) {
	access := func(op mOp) (mState, []mNotice) {
		w := seedMembershipDB(t, fxWith(withDefaultSpaceS))
		defer w.close()
		g := w.runOp(op)
		require.Equal(t, classOK, g.class, g.err)
		s := w.project()
		s.Docs = nil // only the document differs: its status and its member role
		return s, g.notices
	}
	archived, archivedNotices := access(mop("B", "archiveContact").on("cC"))
	for _, op := range []mOp{mop("B", "removeMember").on("cC"), mop("B", "setStatus").status("archived", "cC")} {
		other, otherNotices := access(op)
		require.Equal(t, other, archived, "%s", op)
		require.Equal(t, otherNotices, archivedNotices, "%s", op)
	}
}

func TestArchiveContact_Refusals(t *testing.T) {
	t.Run("the last Space user", func(t *testing.T) {
		lonely := mState{
			Space: modelSpaceID, SpaceUsers: []string{"A"}, ModuleUsers: []string{"A"},
			Briefs:      map[string]mBrief{"cA": {UserID: sp("A"), Roles: rolesOf("member", "owner")}},
			Docs:        map[string]mDoc{"cA": {UserID: sp("A"), Roles: rolesOf("member", "owner"), Status: "active"}},
			UserRecords: map[string]mUserRecord{"A": {SpaceIDs: []string{modelSpaceID}, Spaces: map[string]mSpaceEntry{modelSpaceID: {ContactID: "cA", Roles: rolesOf("member", "owner")}}}},
		}.normalized()
		w := runFixOps(t, lonely, expect(mop("A", "archiveContact").on("cA"), classBadRequest))
		require.Equal(t, lonely, w.project().normalized())
	})
	t.Run("an ordinary member archiving someone else", func(t *testing.T) {
		w := runFixOps(t, fx(),
			expect(mop("C", "archiveContact").on("cB"), classForbidden),
			expect(mop("C", "archiveContact").on("cA"), classForbidden),
			// The gate is the one of remove_space_member, also for a contact
			// that binds no user.
			expect(mop("C", "archiveContact").on("cK"), classForbidden))
		require.Equal(t, fx(), w.project().normalized())
	})
}

// Restoring an archived contact brings the contact back, not the access: the
// person is added again on purpose.
func TestArchiveContact_RestoringGivesNoAccess(t *testing.T) {
	for name, archive := range map[string]mOp{
		"after archive_contact":              mop("B", "archiveContact").on("cC"),
		"after set_contacts_status archived": mop("B", "setStatus").status("archived", "cC"),
	} {
		t.Run(name, func(t *testing.T) {
			w := runFixOps(t, fx(),
				expect(archive, classOK),
				expect(mop("B", "setStatus").status("active", "cC"), classOK))
			s := w.project()
			require.Contains(t, s.Briefs, "cC", "the contact is listed again")
			requireSpaceUser(t, s, "C", false)

			// Neither an edit nor the member label gives it back.
			require.Equal(t, classOK, w.runOp(setRolesOp("B", "cC", []string{"member"}, nil)).class)
			require.Equal(t, classOK, w.runOp(mop("B", "editContact").on("cC")).class)
			requireSpaceUser(t, w.project(), "C", false)
			require.Equal(t, classUnauthorized, w.runOp(mop("C", "editContact").on("cC")).class)

			g := w.runOp(mop("B", "ensureMember").on("cC").withUser("C").by("manager"))
			require.Equal(t, classOK, g.class, g.err)
			s = w.project()
			requireSpaceUser(t, s, "C", true)
			requireConsistent(t, s)
		})
	}
}

func TestArchiveContact_NobodyLosesAccess(t *testing.T) {
	sameUsers := func(t *testing.T, w *membershipWorld) {
		t.Helper()
		before, after := fx(), w.project()
		require.ElementsMatch(t, before.SpaceUsers, after.SpaceUsers)
		require.ElementsMatch(t, before.ModuleUsers, after.ModuleUsers)
		require.Equal(t, before.UserRecords, after.UserRecords)
	}
	t.Run("a member contact of no user loses only the label", func(t *testing.T) {
		w := runFixOps(t, fx(), expect(mop("B", "archiveContact").on("cK"), classOK))
		sameUsers(t, w)
		s := w.project()
		require.Contains(t, s.Briefs, "cK", "the contact stays in the list")
		require.Empty(t, s.Briefs["cK"].Roles)
		require.Empty(t, s.Docs["cK"].Roles)
	})
	t.Run("a customer who is not in the Space is unchanged", func(t *testing.T) {
		fixture := fxWith(func(s *mState) {
			s.Docs["cCust"] = mDoc{UserID: sp("D"), Roles: rolesOf("customer"), Status: "active"}
			s.Briefs["cCust"] = mBrief{UserID: sp("D"), Roles: rolesOf("customer")}
		})
		w := runFixOps(t, fixture, expect(mop("B", "archiveContact").on("cCust"), classOK))
		require.Equal(t, fixture, w.project().normalized())
	})
	t.Run("a stale duplicate of a member", func(t *testing.T) {
		w := seedMembershipDB(t, fxWith(func(s *mState) {
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cDup"] = mBrief{UserID: sp("C"), Roles: rolesOf("member")}
		}))
		defer w.close()
		g := w.runOp(mop("B", "archiveContact").on("cDup"))
		require.Equal(t, classOK, g.class, g.err)
		require.Empty(t, g.notices, "C is still a member through cC")
		sameUsers(t, w)
		require.NotContains(t, w.project().Briefs, "cDup")
	})
	// Only the brief changes, and nobody departs. The binding it held is gone
	// all the same, so the document's authority epochs must advance.
	t.Run("a stale duplicate whose document lacks member", func(t *testing.T) {
		w := seedMembershipDB(t, fxWith(func(s *mState) {
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf(), Status: "active"}
			s.Briefs["cDup"] = mBrief{UserID: sp("C"), Roles: rolesOf("member")}
		}))
		defer w.close()
		epochs := func() (membership, binding string) {
			contact := dal4contactus.NewContactEntry(w.spaceID, "cDup")
			require.NoError(t, w.db.Get(context.Background(), contact.Record))
			return contact.Data.MembershipGeneration, contact.Data.BindingGeneration
		}
		membershipBefore, bindingBefore := epochs()
		g := w.runOp(mop("B", "archiveContact").on("cDup"))
		require.Equal(t, classOK, g.class, g.err)
		require.Empty(t, g.notices)
		sameUsers(t, w)
		membershipAfter, bindingAfter := epochs()
		require.NotEqual(t, membershipBefore, membershipAfter)
		require.NotEqual(t, bindingBefore, bindingAfter)
	})
}

// Archiving ends the access also when the contact's records have drifted
// apart, or when its brief binds a Space user without member.
func TestArchiveContact_EndsAccessOfADriftedContact(t *testing.T) {
	for name, drift := range map[string]func(s *mState){
		"without member": func(s *mState) {
			s.Docs["cC"] = mDoc{UserID: sp("C"), Roles: rolesOf(), Status: "active"}
			s.Briefs["cC"] = mBrief{UserID: sp("C"), Roles: rolesOf()}
		},
		"no brief": func(s *mState) { delete(s.Briefs, "cC") },
		"no document": func(s *mState) {
			delete(s.Docs, "cC")
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := seedMembershipDB(t, fxWith(drift))
			defer w.close()
			g := w.runOp(mop("B", "archiveContact").on("cC"))
			require.Equal(t, classOK, g.class, g.err)
			s := w.project()
			requireSpaceUser(t, s, "C", false)
			require.NotContains(t, s.Briefs, "cC")
			require.Equal(t, []mNotice{notice("cC", "C")}, g.notices)
			require.False(t, slices.Contains(s.Docs["cC"].Roles, "member"))
		})
	}
}
