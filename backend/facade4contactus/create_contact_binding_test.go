package facade4contactus

import (
	"context"
	"slices"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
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

// What the rules allow keeps working: a user with no contact in the Space
// yet binding one to themselves (create_contact with userCanBeNonSpaceMember,
// as Sportius' self-join does), and a membership manager binding a contact to
// a user who has none (Sportius' staff flow, followed by ensure_space_member)
// with any role.
func TestCreateContact_AllowsPermittedBinding(t *testing.T) {
	t.Run("a user with no contact binds one to self", func(t *testing.T) {
		_, db := newRemoveMemberFixture(t)
		ctx := withCheckingDB(t, db, true)
		admitUserWithoutContact(t, db, newcomerUserID)
		contact, err := CreateContact(userCtx(ctx, newcomerUserID), true,
			createPersonRequest(newcomerUserID, const4contactus.SpaceMemberRoleMember))
		require.NoError(t, err)
		require.Equal(t, newcomerUserID, contact.Data.UserID)
		require.Equal(t, []string{contact.ID}, contactsBoundTo(t, db, newcomerUserID))
	})
	t.Run("owner binds a contact to another user with admin", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		contact, err := CreateContact(userCtx(ctx, roleGateOwnerUserID), false,
			createPersonRequest(member2User, roleAdmin))
		require.NoError(t, err)
		require.Equal(t, member2User, contact.Data.UserID)
		require.Equal(t, []string{roleAdmin}, contact.Data.Roles)
		require.Equal(t, []string{contact.ID}, contactsBoundTo(t, db, member2User))
	})
}

const newcomerUserID = "newcomeruser"

// admitUserWithoutContact puts userID in space.userIDs without any contact:
// it passes the space gate, and create_contact's userCanBeNonSpaceMember path
// lets it create its own first contact.
func admitUserWithoutContact(t *testing.T, db dal.DB, userID string) {
	t.Helper()
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		space := dbo4spaceus.NewSpaceEntry(testSpaceID)
		if err := tx.Get(ctx, space.Record); err != nil {
			return err
		}
		return tx.Update(ctx, space.Key, []update.Update{
			update.ByFieldName("userIDs", append(space.Data.UserIDs, userID)),
		})
	}))
}

// contactsBoundTo lists the contacts whose brief in the contactus module
// record is bound to userID.
func contactsBoundTo(t *testing.T, db dal.DB, userID string) (ids []string) {
	t.Helper()
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(context.Background(), module.Record))
	for id, brief := range module.Data.Contacts {
		if brief.UserID == userID {
			ids = append(ids, id)
		}
	}
	return ids
}

// Owner rule 2026-11-16: "a user can be linked only to a single contact in a
// space". create_contact refuses a second binding whoever asks -- the user
// themselves included, a membership manager included -- and writes nothing.
func TestCreateContact_RefusesSecondBinding(t *testing.T) {
	cases := map[string]struct {
		callerUserID            string
		userCanBeNonSpaceMember bool
		request                 dto4contactus.CreateContactRequest
	}{
		"owner binds a second contact to self":     {roleGateOwnerUserID, false, createPersonRequest(roleGateOwnerUserID, const4contactus.SpaceMemberRoleMember)},
		"member binds a second contact to self":    {roleGateMemberUserID, false, createPersonRequest(roleGateMemberUserID, const4contactus.SpaceMemberRoleMember)},
		"member binds a second roleless contact":   {roleGateMemberUserID, true, createPersonRequest(roleGateMemberUserID)},
		"owner binds a contact to a bound member":  {roleGateOwnerUserID, false, createPersonRequest(roleGateMemberUserID)},
		"contributor binds a contact to the owner": {member2User, false, createPersonRequest(roleGateOwnerUserID)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			seedBoundContact(t, db, member2User, member2Contact,
				[]string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor},
				[]string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor})
			before := contactsBoundTo(t, db, c.request.Person.UserID)
			writes := new(int)
			ctx := facade.WithSneatDB(context.Background(), writeCountingDB{DB: db, writes: writes})
			_, err := CreateContact(userCtx(ctx, c.callerUserID), c.userCanBeNonSpaceMember, c.request)
			require.ErrorIs(t, err, facade.ErrBadRequest)
			require.ErrorContains(t, err, "a user can be linked only to a single contact in a space")
			require.Zero(t, *writes)
			require.ElementsMatch(t, before, contactsBoundTo(t, db, c.request.Person.UserID))
		})
	}
}

// Carbon review B1 (round 2): an admin binding a new contact to their OWN uid
// is writing roles onto their own contact, so the self-elevation rule applies:
// owner is refused as it is on update_contact.
func TestCreateContact_SelfBoundContactIsTheCallersOwn(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedBoundContact(t, db, member2User, member2Contact, memberAdmin, memberAdmin)
	ctx := facade.WithSneatDB(context.Background(), db)
	_, err := CreateContact(userCtx(ctx, member2User), false,
		createPersonRequest(member2User, const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner))
	require.ErrorIs(t, err, facade4invitus.ErrCannotElevateOwnContact)
	require.Equal(t, []string{member2Contact}, contactsBoundTo(t, db, member2User))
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
