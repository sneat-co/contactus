package dal4contactus

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
)

func seedContactTestSpace(t *testing.T, db dal.DB, spaceID coretypes.SpaceID, userID, contactID string) {
	t.Helper()
	seedTestSpace(t, db, spaceID, userID)

	contact := NewContactEntry(spaceID, contactID)
	contact.Data.ContactBrief = briefs4contactus.ContactBrief{
		Type:     briefs4contactus.ContactTypePerson,
		Gender:   dbmodels.GenderFemale,
		AgeGroup: dbmodels.AgeGroupAdult,
		Names:    &person.NameFields{FirstName: "ContactTest"},
	}
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.CreatedAt = time.Now()
	contact.Data.CreatedBy = userID
	contact.Data.IncreaseVersion(time.Now(), userID)
	require.NoError(t, contact.Data.Validate())

	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, contact.Record)
	}))
}

func TestContactWorker(t *testing.T) {
	const (
		spaceID   coretypes.SpaceID = "space_cw"
		userID                      = "user_cw"
		contactID                   = "contact_cw"
	)

	db := sneatcoretesting.NewMemoryDB()
	seedContactTestSpace(t, db, spaceID, userID, contactID)

	ctxWithUser := facade.NewContextWithUserID(facade.WithSneatDB(context.Background(), db), userID)
	req := dto4contactus.ContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: spaceID},
		ContactID:    contactID,
	}

	t.Run("success_with_updates_and_get_records", func(t *testing.T) {
		err := RunContactWorker(ctxWithUser, req, func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ContactWorkerParams) error {
			assert.Equal(t, contactID, params.Contact.ID)
			err := params.GetRecords(ctx, tx)
			require.NoError(t, err)

			params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("title", "NewTitle"))
			return nil
		})
		assert.NoError(t, err)
	})

	t.Run("worker_error", func(t *testing.T) {
		expectedErr := errors.New("worker failed")
		err := RunContactWorker(ctxWithUser, req, func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ContactWorkerParams) error {
			return expectedErr
		})
		assert.ErrorIs(t, err, expectedErr)
	})

	t.Run("apply_contact_updates_error", func(t *testing.T) {
		err := RunContactWorker(ctxWithUser, req, func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ContactWorkerParams) error {
			// Change key to non-existent so update fails in transaction
			params.Contact = NewContactEntry(spaceID, "non_existent")
			params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("title", "NewTitle"))
			return nil
		})
		assert.Error(t, err)
	})

	t.Run("applyContactUpdates_no_updates", func(t *testing.T) {
		moduleParams := NewContactusSpaceWorkerParams(facade.NewUserContext(userID), spaceID)
		params := NewContactWorkerParams(moduleParams, contactID)
		err := applyContactUpdates(context.Background(), nil, params)
		assert.NoError(t, err)
	})
}
