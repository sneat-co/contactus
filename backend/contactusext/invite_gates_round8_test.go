package contactusext

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
)

func TestInviteGatesRound8_MassInviteChecksCurrentInviter(t *testing.T) {
	for _, ended := range []bool{false, true} {
		t.Run(map[bool]string{false: "active", true: "excluded"}[ended], func(t *testing.T) {
			ctx, db := seedInviteGateSpace(t, "student")
			if ended {
				require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					return tx.Update(ctx, dal4contactus.NewContactusSpaceEntry(invitusSpaceID).Key, []update.Update{
						update.ByFieldPath([]string{"contacts", gateOwnerContact, "roles"}, []string{"member", "owner", "excluded"}),
					})
				}))
			}
			service := facade4invitus.NewService(db, facade4invitus.WithContactusAccess(invitusContactusAccess{}))
			_, err := service.CreateMassInvite(facade.NewContextWithUserID(ctx, gateOwner), facade4invitus.CreateMassInviteRequest{
				Invite: dbo4invitus.InviteDbo{InviteBase: dbo4invitus.InviteBase{Type: dbo4invitus.InviteTypeMass, Channel: "link"},
					SpaceID: invitusSpaceID, Pin: "123456", Status: dbo4invitus.InviteStatusPending, Roles: []string{"member"}, MemberRole: "owner"},
			}, func() dbmodels.RemoteClientInfo {
				return dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"}
			})
			if ended {
				require.ErrorIs(t, err, facade.ErrForbidden)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestInviteGatesRound8_SessionReadFailureAndMissingInvite(t *testing.T) {
	params := dal4contactus.NewContactusSpaceWorkerParams(facade.NewUserContext(gateOwner), invitusSpaceID)
	session := &spaceContactsSession{params: params, claiming: true}
	require.ErrorContains(t, session.GetRecords(context.Background(), failingReadSession{}), "simulated read failure")
	ctx, db := seedInviteGateSpace(t, "student")
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		session = &spaceContactsSession{params: dal4contactus.NewContactusSpaceWorkerParams(facade.NewUserContext(gateOwner), invitusSpaceID), claiming: true}
		missing := facade4invitus.NewInviteEntry("missing")
		if err := session.GetRecords(ctx, tx, missing.Record); err != nil {
			return err
		}
		require.False(t, missing.Record.Exists())
		require.Nil(t, session.inviterRefusal)
		return nil
	}))
}

// The requested invite grant must be checked even when the unbound target
// contact itself carries no elevated roles.
func TestInviteGatesRound8_ExcludedAdminCannotRequestOwnerOnPlainContact(t *testing.T) {
	ctx, db := seedInviteGateSpace(t, "excluded")
	roles := []string{"member", "admin", "excluded"}
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Update(ctx, dal4contactus.NewContactKey(invitusSpaceID, gateEvictedContact), []update.Update{update.ByFieldName("roles", roles)}); err != nil {
			return err
		}
		if err := tx.Update(ctx, dal4contactus.NewContactusSpaceEntry(invitusSpaceID).Key, []update.Update{
			update.ByFieldPath(update.FieldPath{"contacts", gateEvictedContact, "roles"}, roles),
			update.ByFieldName("userIDs", []string{gateOwner, gateMember, gateOther, gateEvicted}),
		}); err != nil {
			return err
		}
		return tx.Update(ctx, dbo4spaceus.NewSpaceEntry(invitusSpaceID).Key, []update.Update{
			update.ByFieldName("userIDs", []string{gateOwner, gateMember, gateOther, gateEvicted})})
	}))
	service := facade4invitus.NewService(db, facade4invitus.WithContactusAccess(invitusContactusAccess{}))
	_, err := service.CreateOrReuseInviteToContact(facade.NewContextWithUserID(ctx, gateEvicted), facade4invitus.InviteContactRequest{
		ContactRequest: facade4invitus.ContactRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: invitusSpaceID}, ContactID: gateFreeContact},
		To:             dbo4invitus.InviteTo{InviteContact: dbo4invitus.InviteContact{Channel: "link", ContactID: gateFreeContact}},
		MemberRole:     "owner",
	}, func() dbmodels.RemoteClientInfo {
		return dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"}
	})
	require.ErrorIs(t, err, facade.ErrForbidden)
}

func TestInviteGatesRound8_InviterRevocationBlocksReuseAndClaimAfterProof(t *testing.T) {
	facade4invitus.RegisterContactusAccess(invitusContactusAccess{})
	for _, state := range []string{"excluded", "ex-member", "split-binding"} {
		t.Run(state, func(t *testing.T) {
			ctx, db := seedInviteGateSpace(t, "student")
			response, err := inviteOnto(ctx, db, gateOwner, gateFreeContact)
			require.NoError(t, err)
			before := dal4contactus.NewContactEntry(invitusSpaceID, gateFreeContact)
			require.NoError(t, db.Get(ctx, before.Record))
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				if state == "split-binding" {
					return tx.Update(ctx, dal4contactus.NewContactKey(invitusSpaceID, gateOwnerContact), []update.Update{update.ByFieldName("userID", gateOther)})
				}
				roles := []string{"member", "owner", state}
				if err := tx.Update(ctx, dal4contactus.NewContactKey(invitusSpaceID, gateOwnerContact), []update.Update{update.ByFieldName("roles", roles)}); err != nil {
					return err
				}
				return tx.Update(ctx, dal4contactus.NewContactusSpaceEntry(invitusSpaceID).Key, []update.Update{update.ByFieldPath(update.FieldPath{"contacts", gateOwnerContact, "roles"}, roles)})
			}))
			_, err = inviteOnto(ctx, db, gateOwner, gateFreeContact)
			require.ErrorIs(t, err, facade.ErrForbidden, "existing invite reuse must recheck the inviter")
			for _, operation := range []facade4invitus.InviteClaimOperation{facade4invitus.InviteClaimOperationAccept, facade4invitus.InviteClaimOperationDecline} {
				err = claimIn(ctx, invitusSpaceID, gateEvicted, response.Invite.ID, "wrong-pin", operation)
				require.ErrorIs(t, err, facade4invitus.ErrInvitePinDoesNotMatch)
				err = claimIn(ctx, invitusSpaceID, gateEvicted, response.Invite.ID, response.Invite.Data.Pin, operation)
				require.ErrorIs(t, err, facade.ErrForbidden)
			}
			after := dal4contactus.NewContactEntry(invitusSpaceID, gateFreeContact)
			require.NoError(t, db.Get(ctx, after.Record))
			require.Equal(t, before.Data, after.Data, "refused claim must roll back contact binding and roles")
			user := dbo4userus.NewUserEntry(gateEvicted)
			require.NoError(t, db.Get(ctx, user.Record))
			require.Nil(t, user.Data.GetUserSpaceInfoByID(invitusSpaceID))
			space := dbo4spaceus.NewSpaceEntry(invitusSpaceID)
			require.NoError(t, db.Get(ctx, space.Record))
			require.NotContains(t, space.Data.UserIDs, gateEvicted)
			module := dal4contactus.NewContactusSpaceEntry(invitusSpaceID)
			require.NoError(t, db.Get(ctx, module.Record))
			require.NotContains(t, module.Data.UserIDs, gateEvicted)
			require.Empty(t, module.Data.Contacts[gateFreeContact].UserID)
			storedInvite := facade4invitus.NewInviteEntry(response.Invite.ID)
			require.NoError(t, db.Get(ctx, storedInvite.Record))
			require.Equal(t, response.Invite.Data.Status, storedInvite.Data.Status)
		})
	}
}
