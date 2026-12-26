package facade4contactus

// A role change on the brief of a Space user is written to their user record
// too (REQ user-record-mirrors-roles of spec/features/space-membership), so
// core-modules' owner check sees it.

import (
	"context"
	"strings"
	"testing"

	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/require"
)

func recordRoles(t *testing.T, w *membershipWorld, user string) []string {
	t.Helper()
	entry, ok := w.project().UserRecords[user].Spaces[modelSpaceID]
	require.True(t, ok, "%s's record does not list the space", user)
	return entry.Roles
}

func requireCoreOwner(t *testing.T, w *membershipWorld, user string, want bool) {
	t.Helper()
	_, _, err := dal4spaceus.ReadSpaceOwnerInSession(context.Background(), w.db, w.spaceID, user)
	if want {
		require.NoError(t, err, user)
		return
	}
	require.ErrorIs(t, err, dal4spaceus.ErrNotSpaceOwner, user)
}

func wroteUserRecord(g goStep, user string) bool {
	for _, write := range g.committed {
		if strings.Contains(write, "users/"+user) {
			return true
		}
	}
	return false
}

func TestUserSpaceRoles_CoreSeesTheCurrentOwner(t *testing.T) {
	w := runFixOps(t, fx())
	requireCoreOwner(t, w, "A", true)
	requireCoreOwner(t, w, "C", false)

	require.Equal(t, classOK, w.runOp(setRolesOp("A", "cC", []string{"owner"}, nil)).class)
	requireCoreOwner(t, w, "C", true)

	require.Equal(t, classOK, w.runOp(setRolesOp("C", "cA", nil, []string{"owner"})).class)
	requireCoreOwner(t, w, "A", false)
	require.Equal(t, rolesOf("contributor", "creator", "member"), recordRoles(t, w, "A"))
	requireConsistent(t, w.project())
}

func TestUserSpaceRoles_EveryWriterOfABrief(t *testing.T) {
	withoutBriefC := func(s *mState) {
		delete(s.Briefs, "cC") // C still has access
		s.Docs["cC"] = mDoc{UserID: sp("C"), Roles: rolesOf("member", "child"), Status: "active"}
	}
	for name, c := range map[string]struct {
		fixture mState
		op      mOp
		user    string
		want    []string
	}{
		"a role edit":                              {fx(), setRolesOp("A", "cC", []string{"admin"}, nil), "C", rolesOf("admin", "member")},
		"a product string is copied as it is":      {fx(), setRolesOp("C", "cC", []string{"group:x"}, nil), "C", rolesOf("group:x", "member")},
		"a document copied onto a drifted brief":   {fxRoleDrift(), setRolesOp("B", "cC", []string{"adult"}, nil), "C", rolesOf("adult")},
		"a brief re-created by a restore":          {fxWith(withoutBriefC), mop("B", "setStatus").status("active", "cC"), "C", rolesOf("child", "member")},
		"a brief re-created by a role edit":        {fxWith(withoutBriefC), setRolesOp("B", "cC", []string{"adult"}, nil), "C", rolesOf("adult", "child", "member")},
		"a brief re-created by a name edit":        {fxWith(withoutBriefC), mop("B", "editContact").on("cC"), "C", rolesOf("child", "member")},
		"a user bound to a contact that has roles": {fxWith(withContact("cG", nil, rolesOf("admin"), rolesOf("admin"))), mop("B", "ensureMember").on("cG").withUser("D").by("manager"), "D", rolesOf("admin", "member")},
		"member put back without naming the user":  {withoutMemberA(), mop("B", "ensureMember").on("cA").by("manager"), "A", rolesOf("contributor", "creator", "member", "owner")},
		"an ensured member whose record has too much": {fxWith(func(s *mState) {
			s.UserRecords["C"].Spaces[modelSpaceID] = mSpaceEntry{ContactID: "cC", Roles: rolesOf("admin", "member")}
		}), mop("B", "ensureMember").on("cC").withUser("C").by("manager"), "C", rolesOf("member")},
	} {
		t.Run(name, func(t *testing.T) {
			w := runFixOps(t, c.fixture, expect(c.op, classOK))
			require.Equal(t, c.want, recordRoles(t, w, c.user))
			user := dbo4userus.NewUserEntry(c.user)
			require.NoError(t, w.db.Get(context.Background(), user.Record))
			require.NoError(t, user.Data.Spaces[string(w.spaceID)].Validate())
		})
	}
	t.Run("a brief left without roles gives member", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			s.Docs["cC"] = mDoc{UserID: sp("C"), Roles: rolesOf("adult"), Status: "active"}
		}), expect(setRolesOp("C", "cC", nil, []string{"adult"}), classOK))
		require.Empty(t, w.project().Briefs["cC"].Roles)
		require.Equal(t, rolesOf("member"), recordRoles(t, w, "C"))
	})
}

func TestUserSpaceRoles_LeavesOtherRecordsAlone(t *testing.T) {
	for name, c := range map[string]struct {
		fixture mState
		op      mOp
		user    string
	}{
		"the roles already match": {fxWith(func(s *mState) {
			s.UserRecords["C"].Spaces[modelSpaceID] = mSpaceEntry{ContactID: "cC", Roles: rolesOf("adult", "member")}
		}), setRolesOp("C", "cC", []string{"adult"}, nil), "C"},
		"the record names another contact": {fxWith(withContact("cDup", sp("C"), rolesOf(), rolesOf())), setRolesOp("A", "cDup", []string{"admin"}, nil), "C"},
		"the user has no access":           {fxWith(withContact("cOut", sp("D"), rolesOf("customer"), rolesOf("customer"))), setRolesOp("A", "cOut", []string{"admin"}, nil), "D"},
		"the record does not list the space": {fxWith(func(s *mState) {
			s.UserRecords["C"] = mUserRecord{}
		}), setRolesOp("A", "cC", []string{"admin"}, nil), "C"},
		"the record is missing": {fxWith(func(s *mState) { delete(s.UserRecords, "C") }), setRolesOp("A", "cC", []string{"admin"}, nil), "C"},
	} {
		t.Run(name, func(t *testing.T) {
			w := seedMembershipDB(t, c.fixture)
			defer w.close()
			before, had := w.project().UserRecords[c.user]
			g := w.runOp(c.op)
			require.Equal(t, classOK, g.class, g.err)
			require.NotEmpty(t, g.committed)
			require.False(t, wroteUserRecord(g, c.user), "%v", g.committed)
			after, has := w.project().UserRecords[c.user]
			require.Equal(t, had, has)
			require.Equal(t, before, after)
		})
	}
	// The probe above does see a user-record write.
	w := seedMembershipDB(t, fx())
	defer w.close()
	require.True(t, wroteUserRecord(w.runOp(setRolesOp("A", "cC", []string{"admin"}, nil)), "C"))
}

// Without the user record nothing is known about its roles, so the change
// fails and writes nothing.
func TestUserSpaceRoles_ReadFailureFailsTheChange(t *testing.T) {
	withoutBriefC := fxWith(func(s *mState) { delete(s.Briefs, "cC") })
	for name, c := range map[string]struct {
		fixture mState
		run     func(ctx facade.ContextWithUser, w *membershipWorld) error
	}{
		"role edit": {fx(), func(ctx facade.ContextWithUser, w *membershipWorld) error {
			_, _, _, err := UpdateContact(ctx, dto4contactus.UpdateContactRequest{ContactRequest: w.contactRequest("cC"), Roles: &dto4contactus.SetRolesRequest{Add: []string{"admin"}}})
			return err
		}},
		"edit that re-creates the brief": {withoutBriefC, func(ctx facade.ContextWithUser, w *membershipWorld) error {
			_, _, _, err := UpdateContact(ctx, dto4contactus.UpdateContactRequest{ContactRequest: w.contactRequest("cC"), Roles: &dto4contactus.SetRolesRequest{Add: []string{"adult"}}})
			return err
		}},
		"restore": {withoutBriefC, func(ctx facade.ContextWithUser, w *membershipWorld) error {
			return SetContactsStatus(ctx, dto4contactus.SetContactsStatusRequest{
				ContactsRequest: dto4contactus.ContactsRequest{SpaceRequest: w.spaceRequest(), ContactIDs: []string{"cC"}}, Status: "active"})
		}},
		"ensured member": {withoutMemberA(), func(ctx facade.ContextWithUser, w *membershipWorld) error {
			return EnsureSpaceMember(ctx, dto4contactus.EnsureSpaceMemberRequest{ContactRequest: w.contactRequest("cA"), RequestID: "r1", Authorisation: dto4contactus.SpaceMembershipByManager})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := seedMembershipDB(t, c.fixture)
			defer w.close()
			before := w.project()
			ctx := userCtx(facade.WithSneatDB(w.ctx, failingUserReadsDB{DB: w.db}), "A")
			require.ErrorContains(t, c.run(ctx, w), "user records unavailable")
			require.Equal(t, before, w.project())
		})
	}
}
