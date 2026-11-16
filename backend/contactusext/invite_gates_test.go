package contactusext

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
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
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// Carbon review B1 (round 3): a manager evicts a user (excluded / ex-member)
// and the contact keeps its brief bound to that user. A PLAIN member then
// minted a link invite onto the contact and the evicted user claimed it,
// straight back into the space. The adapter now refuses both steps.
const (
	gateOwner, gateOwnerContact     = "gateowner", "gateownerc"
	gateMember, gateMemberContact   = "gatemember", "gatememberc"
	gateEvicted, gateEvictedContact = "gateevicted", "gateevictedc"
	gateOther, gateOtherContact     = "gateother", "gateotherc"
	gateFreeContact                 = "gatefreec"
)

func seedInviteGateSpace(t *testing.T, evictedRole string) (context.Context, dal.DB) {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()
	now := time.Now()
	space := dbo4spaceus.NewSpaceEntry(invitusSpaceID)
	space.Data.Type = coretypes.SpaceTypeFamily
	space.Data.Title = "Invite gates"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt, space.Data.CreatedBy = now, gateOwner
	space.Data.IncreaseVersion(now, gateOwner)
	space.Data.UserIDs = []string{gateOwner, gateMember, gateOther}
	require.NoError(t, space.Data.Validate())

	module := dal4contactus.NewContactusSpaceEntry(invitusSpaceID)
	records := []record.Record{space.Record, module.Record}
	seed := func(contactID, userID string, roles ...string) {
		contact := dal4contactus.NewContactEntry(invitusSpaceID, contactID)
		contact.Data.ContactBrief = *newInvitusTestBrief(contactID)
		contact.Data.UserID = userID
		contact.Data.Roles = roles
		contact.Data.Status = dbmodels.StatusActive
		contact.Data.CountryID = with.UnknownCountryID
		contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		contact.Data.CreatedAt, contact.Data.CreatedBy = now, gateOwner
		contact.Data.IncreaseVersion(now, gateOwner)
		require.NoError(t, contact.Data.Validate())
		brief := contact.Data.ContactBrief
		module.Data.AddContact(contactID, &brief)
		records = append(records, contact.Record)
	}
	seed(gateOwnerContact, gateOwner, const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner)
	seed(gateMemberContact, gateMember, const4contactus.SpaceMemberRoleMember)
	seed(gateEvictedContact, gateEvicted, const4contactus.SpaceMemberRoleMember, evictedRole)
	seed(gateOtherContact, gateOther, const4contactus.SpaceMemberRoleMember)
	seed(gateFreeContact, "", const4contactus.SpaceMemberRoleMember)
	module.Data.UserIDs = []string{gateOwner, gateMember, gateOther}
	require.NoError(t, module.Data.Validate())

	user := dbo4userus.NewUserEntry(gateEvicted)
	user.Data.Type = briefs4contactus.ContactTypePerson
	user.Data.Gender = dbmodels.GenderUnknown
	user.Data.AgeGroup = dbmodels.AgeGroupAdult
	user.Data.Names = &person.NameFields{FirstName: "Evicted"}
	user.Data.Status = dbmodels.StatusActive
	user.Data.CountryID = with.UnknownCountryID
	user.Data.Created = dbmodels.CreatedInfo{Client: dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"}}
	require.NoError(t, user.Data.Validate())
	records = append(records, user.Record)

	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.InsertMulti(ctx, records)
	}))
	return facade.WithSneatDB(context.Background(), db), db
}

func inviteOnto(ctx context.Context, db dal.DB, callerUserID, contactID string) (facade4invitus.CreateInviteResponse, error) {
	service := facade4invitus.NewService(db, facade4invitus.WithContactusAccess(invitusContactusAccess{}))
	request := facade4invitus.InviteContactRequest{
		ContactRequest: facade4invitus.ContactRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: invitusSpaceID}, ContactID: contactID},
		To:             dbo4invitus.InviteTo{InviteContact: dbo4invitus.InviteContact{Channel: "link", ContactID: contactID}},
	}
	return service.CreateOrReuseInviteToContact(facade.NewContextWithUserID(ctx, callerUserID), request,
		func() dbmodels.RemoteClientInfo {
			return dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"}
		})
}

func TestInviteGates_PlainMemberCannotInviteOntoAnEvictedOrOtherUsersContact(t *testing.T) {
	for _, role := range []string{const4contactus.SpaceMemberRoleExcluded, const4contactus.SpaceMemberRoleExMember} {
		t.Run(role, func(t *testing.T) {
			ctx, db := seedInviteGateSpace(t, role)
			for _, contactID := range []string{gateEvictedContact, gateOtherContact} {
				_, err := inviteOnto(ctx, db, gateMember, contactID)
				require.ErrorIs(t, err, facade.ErrForbidden, contactID)
			}
			// Not a refusal of everything: an unbound contact, and a manager.
			_, err := inviteOnto(ctx, db, gateMember, gateFreeContact)
			require.NoError(t, err, "a plain member invites onto an unbound contact")
			_, err = inviteOnto(ctx, db, gateOwner, gateOtherContact)
			require.NoError(t, err, "a manager invites onto another user's contact")
		})
	}
}

func TestInviteGates_EvictedUserCannotClaimAnInviteOntoTheirContact(t *testing.T) {
	facade4invitus.RegisterContactusAccess(invitusContactusAccess{})
	for _, role := range []string{const4contactus.SpaceMemberRoleExcluded, const4contactus.SpaceMemberRoleExMember} {
		t.Run(role, func(t *testing.T) {
			ctx, db := seedInviteGateSpace(t, role)
			// A manager may mint it (e.g. before the eviction).
			response, err := inviteOnto(ctx, db, gateOwner, gateEvictedContact)
			require.NoError(t, err)
			for _, operation := range []facade4invitus.InviteClaimOperation{facade4invitus.InviteClaimOperationAccept, facade4invitus.InviteClaimOperationDecline} {
				_, err = facade4invitus.ClaimPersonalInvite(facade.NewContextWithUserID(ctx, gateEvicted), facade4invitus.ClaimPersonalInviteRequest{
					SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: invitusSpaceID},
					ClaimInviteRequest: facade4invitus.ClaimInviteRequest{
						InviteRequest: facade4invitus.InviteRequest{InviteID: response.Invite.ID, Pin: response.Invite.Data.Pin},
						Operation:     operation,
						RemoteClient:  dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"},
					},
				})
				require.ErrorIs(t, err, facade.ErrForbidden, operation)
			}
			space := dbo4spaceus.NewSpaceEntry(invitusSpaceID)
			require.NoError(t, db.Get(ctx, space.Record))
			require.NotContains(t, space.Data.UserIDs, gateEvicted)
		})
	}
}

// Viewing an invite (the read-only session) still loads the contact as it is.
func TestInviteGates_ReadonlySessionLoadsAnEvictedContact(t *testing.T) {
	ctx, _ := seedInviteGateSpace(t, const4contactus.SpaceMemberRoleExcluded)
	err := invitusContactusAccess{}.RunReadonlySpaceContactsTx(ctx, facade.NewUserContext(gateOwner), dto4spaceus.SpaceRequest{SpaceID: invitusSpaceID},
		func(ctx context.Context, tx dal.ReadTransaction, session facade4invitus.SpaceContactsSession) error {
			if err := session.GetRecords(ctx, tx); err != nil {
				return err
			}
			_, err := session.LoadMemberContact(ctx, tx, gateEvictedContact)
			return err
		})
	require.NoError(t, err)
}

type failingReadSession struct{ dal.ReadSession }

func (failingReadSession) GetMulti(context.Context, []record.Record) error {
	return errors.New("simulated read failure")
}

// A failed read of the invite-creation records fails before the gate runs.
func TestInviteGates_ContactSessionReadError(t *testing.T) {
	params := dal4contactus.NewContactWorkerParams(
		dal4contactus.NewContactusSpaceWorkerParams(facade.NewUserContext(gateMember), invitusSpaceID), gateEvictedContact)
	session := &contactSession{spaceContactsSession: spaceContactsSession{params: params.ContactusSpaceWorkerParams}, params: params}
	require.ErrorContains(t, session.GetRecords(context.Background(), failingReadSession{}), "simulated read failure")
}
