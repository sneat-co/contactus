package contactusext

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/contactus/backend/facade4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// Regression test of the Fable review of round 5, blocker 2. An admin
// excluded in old data ([member admin excluded] on both copies, still listed
// in space.userIDs) creates an unbound contact carrying owner, invites onto
// it, and a second account claims the invite. Each step is now refused; the
// chain stops at the first refusal, which must be a 403, and the second
// account never becomes owner.
func TestInviteGatesRound6_ExcludedAdminCannotMintAnOwner(t *testing.T) {
	facade4invitus.RegisterContactusAccess(invitusContactusAccess{})
	ctx, db := seedInviteGateSpace(t, const4contactus.SpaceMemberRoleExcluded)
	oldRoles := []string{"member", "admin", "excluded"}
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Update(ctx, dal4contactus.NewContactKey(invitusSpaceID, gateEvictedContact), []update.Update{update.ByFieldName("roles", oldRoles)}); err != nil {
			return err
		}
		if err := tx.Update(ctx, dal4contactus.NewContactusSpaceEntry(invitusSpaceID).Key, []update.Update{
			update.ByFieldPath(update.FieldPath{"contacts", gateEvictedContact, "roles"}, oldRoles),
			update.ByFieldPath(update.FieldPath{"contacts", gateEvictedContact, "userID"}, gateEvicted),
			update.ByFieldName("userIDs", []string{gateOwner, gateMember, gateOther, gateEvicted}),
		}); err != nil {
			return err
		}
		return tx.Update(ctx, dbo4spaceus.NewSpaceEntry(invitusSpaceID).Key, []update.Update{
			update.ByFieldName("userIDs", []string{gateOwner, gateMember, gateOther, gateEvicted})})
	}))

	_, err := facade4contactus.CreateContact(facade.NewContextWithUserID(ctx, gateEvicted), false, dto4contactus.CreateContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: invitusSpaceID},
		Type:         briefs4contactus.ContactTypePerson,
		Status:       "active",
		Person: &dto4contactus.CreatePersonRequest{ContactBase: briefs4contactus.ContactBase{
			ContactBrief: briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson,
				Names: &person.NameFields{FirstName: "Puppet"}, Gender: "unknown", AgeGroup: "adult",
				RolesField: with.RolesField{Roles: []string{"member", "owner"}}},
			Status: "active"}},
	})
	t.Logf("1. create_contact roles=[member owner] by the excluded admin: err=%v", err)
	require.ErrorIs(t, err, facade.ErrForbidden, "the attack's first step is refused: good")
	excludedAdminMintsAnOwnerFrom(t, ctx, db)
}

// excludedAdminMintsAnOwnerFrom runs the rest of the chain (invite, claim)
// onto an owner contact the excluded admin could not create: one seeded
// directly, so the defence in depth of AuthorizeInviteToContact is pinned
// on its own.
func excludedAdminMintsAnOwnerFrom(t *testing.T, ctx context.Context, db dal.DB) {
	t.Helper()
	const puppet = "puppetc"
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		contact := dal4contactus.NewContactEntry(invitusSpaceID, gateMemberContact)
		if err := tx.Get(ctx, contact.Record); err != nil {
			return err
		}
		contact.Data.UserID, contact.Data.Roles = "", []string{"member", "owner"}
		brief := contact.Data.ContactBrief
		puppetContact := dal4contactus.NewContactEntryWithData(invitusSpaceID, puppet, contact.Data)
		if err := tx.Set(ctx, puppetContact.Record); err != nil {
			return err
		}
		return tx.Update(ctx, dal4contactus.NewContactusSpaceEntry(invitusSpaceID).Key, []update.Update{
			update.ByFieldPath(update.FieldPath{"contacts", puppet}, &brief)})
	}))
	response, err := inviteOnto(ctx, db, gateEvicted, puppet)
	t.Logf("2. invite onto %s by the excluded admin: err=%v", puppet, err)
	if err != nil {
		require.ErrorIs(t, err, facade.ErrForbidden, "the attack's second step is refused: good")
		requireStrangerIsNotOwner(t, ctx, db)
		return
	}
	t.Error("the excluded admin's invite onto an owner contact must be refused (AuthorizeInviteToContact)")

	seedClaimant(t, db, strangerUser)
	err = claimIn(ctx, invitusSpaceID, strangerUser, response.Invite.ID, response.Invite.Data.Pin, facade4invitus.InviteClaimOperationAccept)
	t.Logf("3. claim by a second account: err=%v", err)
	if err != nil {
		require.ErrorIs(t, err, facade.ErrForbidden, "the attack's third step is refused: good")
	}
	requireStrangerIsNotOwner(t, ctx, db)
}

// requireStrangerIsNotOwner: the second account holds no owner role in the
// space, whether or not it has a user record.
func requireStrangerIsNotOwner(t *testing.T, ctx context.Context, db dal.DB) {
	t.Helper()

	user := dbo4userus.NewUserEntry(strangerUser)
	if err := db.Get(ctx, user.Record); err != nil {
		require.True(t, record.IsNotFound(err), "%v", err)
		return
	}
	space := dbo4spaceus.NewSpaceEntry(invitusSpaceID)
	require.NoError(t, db.Get(ctx, space.Record))
	var roles []string
	if brief := user.Data.GetUserSpaceInfoByID(invitusSpaceID); brief != nil {
		roles = brief.Roles
	}
	t.Logf("RESULT: users/%s.spaces[s].roles=%v; in space.userIDs=%v", strangerUser, roles, space.Data.UserIDs)
	require.NotContains(t, roles, const4contactus.SpaceMemberRoleOwner,
		"an evicted admin's puppet account must not become owner")
}

// Fable review round 5, minor 5: a stranger claiming an invite of their own
// Space against the victim Space is told "the invite does not belong to that
// space" whether or not the victim Space has a contact with the invite's
// contact id.
func TestInviteGatesRound6_CrossSpaceClaimDoesNotRevealContactExistence(t *testing.T) {
	facade4invitus.RegisterContactusAccess(invitusContactusAccess{})
	for _, contactID := range []string{gateEvictedContact, "strangerc"} {
		t.Run(contactID, func(t *testing.T) {
			ctx, db := seedInviteGateSpace(t, "student")
			seedStrangerSpace(t, db)
			response, err := inviteOntoIn(ctx, db, strangerSpace, strangerUser, contactID)
			require.NoError(t, err)
			for _, pin := range []string{"0000", response.Invite.Data.Pin} {
				err = claimIn(ctx, invitusSpaceID, strangerUser, response.Invite.ID, pin, facade4invitus.InviteClaimOperationAccept)
				require.ErrorIs(t, err, facade4invitus.ErrInviteSpaceDoesNotMatch)
			}
		})
	}
}
