package contactusext

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// The invariant "no route answers differently to a non-member of the Space
// depending on a contact's state" and the round-5 invite findings (Carbon
// B4, M5; DeepSeek minor 2), through the real facade4invitus service.

const (
	strangerUser                    = "stranger"
	strangerSpace coretypes.SpaceID = "strangerspace"
)

// seedStrangerSpace gives strangerUser a space of their own holding an
// unbound contact with the same id as the victim space's evicted contact
// (contact ids derive from names, so anyone can pick one).
func seedStrangerSpace(t *testing.T, db dal.DB) {
	t.Helper()
	now := time.Now()
	space := dbo4spaceus.NewSpaceEntry(strangerSpace)
	space.Data.Type = coretypes.SpaceTypeFamily
	space.Data.Title = "Own space"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt, space.Data.CreatedBy = now, strangerUser
	space.Data.IncreaseVersion(now, strangerUser)
	space.Data.UserIDs = []string{strangerUser}
	require.NoError(t, space.Data.Validate())
	module := dal4contactus.NewContactusSpaceEntry(strangerSpace)
	records := []record.Record{space.Record, module.Record}
	for _, c := range []struct {
		id, user string
		roles    []string
	}{
		{"strangerc", strangerUser, []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner}},
		{gateEvictedContact, "", []string{const4contactus.SpaceMemberRoleMember}},
	} {
		contact := dal4contactus.NewContactEntry(strangerSpace, c.id)
		contact.Data.ContactBrief = *newInvitusTestBrief(c.id)
		contact.Data.UserID, contact.Data.Roles = c.user, c.roles
		contact.Data.Status = dbmodels.StatusActive
		contact.Data.CountryID = with.UnknownCountryID
		contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		contact.Data.CreatedAt, contact.Data.CreatedBy = now, strangerUser
		contact.Data.IncreaseVersion(now, strangerUser)
		require.NoError(t, contact.Data.Validate())
		brief := contact.Data.ContactBrief
		module.Data.AddContact(c.id, &brief)
		records = append(records, contact.Record)
	}
	module.Data.UserIDs = []string{strangerUser}
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.InsertMulti(ctx, records)
	}))
}

func inviteOntoIn(ctx context.Context, db dal.DB, spaceID coretypes.SpaceID, callerUserID, contactID string) (facade4invitus.CreateInviteResponse, error) {
	service := facade4invitus.NewService(db, facade4invitus.WithContactusAccess(invitusContactusAccess{}))
	request := facade4invitus.InviteContactRequest{
		ContactRequest: facade4invitus.ContactRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: spaceID}, ContactID: contactID},
	}
	request.To.Channel, request.To.ContactID = "link", contactID
	return service.CreateOrReuseInviteToContact(facade.NewContextWithUserID(ctx, callerUserID), request,
		func() dbmodels.RemoteClientInfo {
			return dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"}
		})
}

func claimIn(ctx context.Context, spaceID coretypes.SpaceID, userID, inviteID, pin string, operation facade4invitus.InviteClaimOperation) error {
	_, err := facade4invitus.ClaimPersonalInvite(facade.NewContextWithUserID(ctx, userID), facade4invitus.ClaimPersonalInviteRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: spaceID},
		ClaimInviteRequest: facade4invitus.ClaimInviteRequest{
			InviteRequest: facade4invitus.InviteRequest{InviteID: inviteID, Pin: pin},
			Operation:     operation,
			RemoteClient:  dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"},
		},
	})
	return err
}

// Carbon M5: a stranger mints an invite in their OWN space onto a contact id
// that also exists in the victim space, then claims it against the victim
// space. The answer must be "the invite does not belong to that space"
// whether or not the victim's contact was evicted.
func TestInviteGatesRound5_CrossSpaceClaimRevealsNothing(t *testing.T) {
	facade4invitus.RegisterContactusAccess(invitusContactusAccess{})
	for _, role := range []string{const4contactus.SpaceMemberRoleExcluded, "student"} {
		t.Run("victim contact holds "+role, func(t *testing.T) {
			ctx, db := seedInviteGateSpace(t, role)
			seedStrangerSpace(t, db)
			response, err := inviteOntoIn(ctx, db, strangerSpace, strangerUser, gateEvictedContact)
			require.NoError(t, err)
			for _, pin := range []string{"0000", response.Invite.Data.Pin} {
				err = claimIn(ctx, invitusSpaceID, strangerUser, response.Invite.ID, pin, facade4invitus.InviteClaimOperationAccept)
				require.ErrorIs(t, err, facade4invitus.ErrInviteSpaceDoesNotMatch)
			}
		})
	}
}

// Carbon M5 (same space) and DeepSeek minor 2: without the PIN, the claim
// answers "wrong pin" whether or not the invited contact was evicted.
func TestInviteGatesRound5_ClaimWithoutThePinRevealsNothing(t *testing.T) {
	facade4invitus.RegisterContactusAccess(invitusContactusAccess{})
	for _, role := range []string{const4contactus.SpaceMemberRoleExcluded, const4contactus.SpaceMemberRoleExMember, "student"} {
		t.Run(role, func(t *testing.T) {
			ctx, db := seedInviteGateSpace(t, role)
			response, err := inviteOntoIn(ctx, db, invitusSpaceID, gateOwner, gateEvictedContact)
			require.NoError(t, err)
			err = claimIn(ctx, invitusSpaceID, strangerUser, response.Invite.ID, "0000", facade4invitus.InviteClaimOperationAccept)
			require.ErrorIs(t, err, facade4invitus.ErrInvitePinDoesNotMatch)
		})
	}
}

// setContactState overwrites a victim-space contact's status and its document
// userID, leaving its brief in place (pre-PR leftover data).
func setContactState(t *testing.T, db dal.DB, contactID, status, docUserID string) {
	t.Helper()
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4contactus.NewContactKey(invitusSpaceID, contactID), []update.Update{
			update.ByFieldName("status", status), update.ByFieldName("userID", docUserID)})
	}))
}

// Carbon B4: an invite onto, and a claim onto, an archived or deleted contact
// whose brief was left behind.
func TestInviteGatesRound5_NoInviteOrClaimOntoAContactThatIsNotActive(t *testing.T) {
	facade4invitus.RegisterContactusAccess(invitusContactusAccess{})
	for _, status := range []string{dbmodels.StatusArchived, dbmodels.StatusDeleted} {
		t.Run(status, func(t *testing.T) {
			ctx, db := seedInviteGateSpace(t, "student")
			// Minted while the contact was active.
			response, err := inviteOntoIn(ctx, db, invitusSpaceID, gateOwner, gateEvictedContact)
			require.NoError(t, err)
			setContactState(t, db, gateFreeContact, status, "")
			setContactState(t, db, gateEvictedContact, status, gateEvicted)
			for _, caller := range []string{gateMember, gateOwner} {
				_, err = inviteOntoIn(ctx, db, invitusSpaceID, caller, gateFreeContact)
				require.ErrorIs(t, err, facade.ErrForbidden, "invite by %s", caller)
			}
			err = claimIn(ctx, invitusSpaceID, gateEvicted, response.Invite.ID, response.Invite.Data.Pin, facade4invitus.InviteClaimOperationAccept)
			require.ErrorIs(t, err, facade.ErrForbidden)
			space := dbo4spaceus.NewSpaceEntry(invitusSpaceID)
			require.NoError(t, db.Get(ctx, space.Record))
			require.NotContains(t, space.Data.UserIDs, gateEvicted)
		})
	}
}

// Invariant 4 on the claim: a contact whose document names another user is
// protected, even when its brief names nobody (invitus checks the brief only).
func TestInviteGatesRound5_NoClaimOntoAContactWhoseDocumentNamesAnotherUser(t *testing.T) {
	facade4invitus.RegisterContactusAccess(invitusContactusAccess{})
	ctx, db := seedInviteGateSpace(t, "student")
	response, err := inviteOntoIn(ctx, db, invitusSpaceID, gateOwner, gateFreeContact)
	require.NoError(t, err)
	setContactState(t, db, gateFreeContact, dbmodels.StatusActive, gateOther)
	seedClaimant(t, db, strangerUser)
	err = claimIn(ctx, invitusSpaceID, strangerUser, response.Invite.ID, response.Invite.Data.Pin, facade4invitus.InviteClaimOperationAccept)
	require.ErrorIs(t, err, facade.ErrForbidden)
	space := dbo4spaceus.NewSpaceEntry(invitusSpaceID)
	require.NoError(t, db.Get(ctx, space.Record))
	require.NotContains(t, space.Data.UserIDs, strangerUser, "the refused claim committed nothing")
}

// seedClaimant inserts a valid users/{userID} record, so a claim reaches its
// end.
func seedClaimant(t *testing.T, db dal.DB, userID string) {
	t.Helper()
	user := dbo4userus.NewUserEntry(userID)
	user.Data.Type = briefs4contactus.ContactTypePerson
	user.Data.Gender = dbmodels.GenderUnknown
	user.Data.AgeGroup = dbmodels.AgeGroupAdult
	user.Data.Names = &person.NameFields{FirstName: "Claimant"}
	user.Data.Status = dbmodels.StatusActive
	user.Data.CountryID = with.UnknownCountryID
	user.Data.Created = dbmodels.CreatedInfo{Client: dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"}}
	require.NoError(t, user.Data.Validate())
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, user.Record)
	}))
}
