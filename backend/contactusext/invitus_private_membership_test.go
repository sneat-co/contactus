package contactusext

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
)

func TestInvitusPrivateMembershipWriterRefusalAndReadonly(t *testing.T) {
	brief := newInvitusTestBrief("Private")
	brief.UserID = invitusUserID
	brief.Roles = []string{"member"}
	ctx, db, moduleKey := newInvitusFixture(t, brief)
	contact := dal4contactus.NewContactEntry(invitusSpaceID, "A")
	contact.Data.ContactBrief = *brief
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.CreatedAt = time.Now()
	contact.Data.CreatedBy = invitusUserID
	contact.Data.IncreaseVersion(time.Now(), invitusUserID)
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if e := tx.Insert(ctx, contact.Record); e != nil {
			return e
		}
		return tx.Update(ctx, moduleKey, []update.Update{update.ByFieldName("privateMembershipGate", "private_invite_test")})
	}))
	before := readRawContacts(t, db, moduleKey)
	access := invitusContactusAccess{}
	request := dto4spaceus.SpaceRequest{SpaceID: invitusSpaceID}
	called := false
	require.ErrorIs(t, access.RunSpaceContactsTx(ctx, request, func(facade.ContextWithUser, dal.ReadwriteTransaction, facade4invitus.SpaceContactsSession) error {
		called = true
		return nil
	}), facade.ErrForbidden)
	require.False(t, called)
	require.ErrorIs(t, access.RunContactTx(ctx, facade4invitus.ContactRequest{SpaceRequest: request, ContactID: "A"}, func(facade.ContextWithUser, dal.ReadwriteTransaction, facade4invitus.ContactSession) error {
		called = true
		return nil
	}), facade.ErrForbidden)
	require.False(t, called)
	require.Equal(t, before, readRawContacts(t, db, moduleKey))
	require.NoError(t, access.RunReadonlySpaceContactsTx(ctx, ctx.User(), request, func(ctx context.Context, tx dal.ReadTransaction, s facade4invitus.SpaceContactsSession) error {
		if e := s.GetRecords(ctx, tx); e != nil {
			return e
		}
		require.Empty(t, s.Contacts()["A"].Accounts)
		return nil
	}))
	// An unavailable canonical contact also refuses before an invitation worker.
	require.Error(t, access.RunContactTx(ctx, facade4invitus.ContactRequest{SpaceRequest: request, ContactID: "missing"}, func(facade.ContextWithUser, dal.ReadwriteTransaction, facade4invitus.ContactSession) error {
		called = true
		return nil
	}))
	require.False(t, called)
}
