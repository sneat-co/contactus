package facade4contactus

import (
	"context"
	"slices"
	"testing"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/require"
)

// create_contact copies request.person's whole ContactBase onto the new
// contact (contactDbo.ContactBase = request.Person.ContactBase), so
// person.userID and person.roles reach the document and its brief in the
// contactus module record verbatim. The role gate checked only the top-level
// roles, and nothing checked the binding.

// createPersonRequest is a create_contact body carrying person.userID and
// person.roles, and no top-level roles.
func createPersonRequest(userID string, personRoles ...string) dto4contactus.CreateContactRequest {
	request := createContactRequestWithRoles()
	request.Person.UserID = userID
	request.Person.Roles = personRoles
	return request
}

// A plain member may neither bind a new contact to another user nor give it
// an authority-conferring role through person.roles; the refusal writes
// nothing.
func TestCreateContact_RefusesCallerSuppliedBindingOrAuthority(t *testing.T) {
	cases := map[string]dto4contactus.CreateContactRequest{
		"person.roles owner, unbound":       createPersonRequest("", const4contactus.SpaceMemberRoleOwner),
		"person.roles admin, bound to self": createPersonRequest(roleGateMemberUserID, roleAdmin),
		"bound to another member":           createPersonRequest(member2User, const4contactus.SpaceMemberRoleMember),
		"bound to the owner":                createPersonRequest(roleGateOwnerUserID),
		"bound to a non-member":             createPersonRequest("strangeruser"),
	}
	for name, request := range cases {
		t.Run(name, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			seedBoundContact(t, db, member2User, member2Contact, []string{const4contactus.SpaceMemberRoleMember}, []string{const4contactus.SpaceMemberRoleMember})
			writes := new(int)
			ctx := facade.WithSneatDB(context.Background(), writeCountingDB{DB: db, writes: writes})
			_, err := CreateContact(userCtx(ctx, roleGateMemberUserID), false, request)
			require.ErrorIs(t, err, facade.ErrForbidden)
			require.Zero(t, *writes)
		})
	}
}

// What the existing rules allow keeps working: binding a contact to yourself
// without authority (Sportius creates a user's own contact this way), and a
// membership manager binding another user's contact (Sportius' staff flow,
// followed by ensure_space_member) with any role.
func TestCreateContact_AllowsPermittedBinding(t *testing.T) {
	t.Run("member binds a contact to self", func(t *testing.T) {
		ctx, _ := newRoleGateFixture(t)
		contact, err := CreateContact(userCtx(ctx, roleGateMemberUserID), false,
			createPersonRequest(roleGateMemberUserID, const4contactus.SpaceMemberRoleMember))
		require.NoError(t, err)
		require.Equal(t, roleGateMemberUserID, contact.Data.UserID)
	})
	t.Run("owner binds a contact to another user with admin", func(t *testing.T) {
		ctx, _ := newRoleGateFixture(t)
		contact, err := CreateContact(userCtx(ctx, roleGateOwnerUserID), false,
			createPersonRequest(member2User, roleAdmin))
		require.NoError(t, err)
		require.Equal(t, member2User, contact.Data.UserID)
		require.Equal(t, []string{roleAdmin}, contact.Data.Roles)
	})
}

// The concrete harm of the unchecked copy, after this PR's sync. A plain
// member mints a second contact bound to their OWN uid carrying owner. Every
// gate resolves the caller with GetContactBriefByUserID, which ranges over the
// contacts map, so the member is now an owner in a random share of requests.
// Self-elevation stays refused (ErrCannotElevateOwnContact), but they can make
// their second account (member2) an admin, and this PR's sync then writes admin
// onto users/{member2}.spaces[spaceID].roles, which several readers authorise
// from.
func TestCreateContact_ForgedElevatedSelfBindingDoesNotEscalate(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)
	member := []string{const4contactus.SpaceMemberRoleMember}
	seedBoundContact(t, db, member2User, member2Contact, member, member)
	_, err := CreateContact(userCtx(ctx, roleGateMemberUserID), false,
		createPersonRequest(roleGateMemberUserID, const4contactus.SpaceMemberRoleOwner, const4contactus.SpaceMemberRoleMember))
	require.ErrorIs(t, err, facade.ErrForbidden, "a plain member must not mint an owner contact bound to themselves")

	for range 64 {
		_, _, _, _ = UpdateContact(userCtx(ctx, roleGateMemberUserID),
			setRolesRequest(member2Contact, []string{roleAdmin}, nil))
	}
	require.NotContains(t, readRoleGateContact(t, db, member2Contact).Data.Roles, roleAdmin)
	require.NotContains(t, userBriefOf(t, db, member2User).Roles, roleAdmin)
}

// The other harm: a contact bound to the OWNER's uid without authority. The
// invite-claim re-check (facade4invitus contactBriefByUserID) answers with the
// least-authority brief bound to the inviter, so the owner's elevated invites
// stop being claimable, and the owner's own requests are refused at random.
func TestCreateContact_ForgedBindingToOwnerDoesNotDisarmThem(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)
	_, err := CreateContact(userCtx(ctx, roleGateMemberUserID), false, createPersonRequest(roleGateOwnerUserID))
	require.ErrorIs(t, err, facade.ErrForbidden)

	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(context.Background(), module.Record))
	var bound []string
	for id, brief := range module.Data.Contacts {
		if brief.UserID == roleGateOwnerUserID {
			bound = append(bound, id)
		}
	}
	require.Equal(t, []string{roleGateOwnerContactID}, bound, "only the owner's own contact is bound to the owner")
	for range 64 {
		_, _, _, err = UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(roleGateMemberContactID, []string{roleAdmin}, nil))
		require.NoError(t, err, "the owner keeps their authority")
	}
	require.True(t, slices.Contains(readRoleGateContact(t, db, roleGateMemberContactID).Data.Roles, roleAdmin))
}
