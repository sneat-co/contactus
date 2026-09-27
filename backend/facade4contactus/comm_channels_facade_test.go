package facade4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/with"
)

type failOnSecondGetMultiTx struct {
	dal.ReadwriteTransaction
	calls *int
}

func (t failOnSecondGetMultiTx) GetMulti(ctx context.Context, records []record.Record) error {
	*t.calls++
	if *t.calls > 1 {
		return errors.New("getrecords error on second getmulti")
	}
	return t.ReadwriteTransaction.GetMulti(ctx, records)
}

type failOnSecondGetMultiDB struct {
	dal.DB
}

func (e failOnSecondGetMultiDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return e.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		calls := 0
		return f(ctx, failOnSecondGetMultiTx{ReadwriteTransaction: tx, calls: &calls})
	}, options...)
}

func TestCommChannelsFacade(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	uCtx := userCtx(ctx, testUserID)

	seedActiveContact(t, db, "contact_comm")

	baseContactReq := dto4contactus.ContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		ContactID:    "contact_comm",
	}

	errCtx := userCtx(facade.WithSneatDB(context.Background(), failOnSecondGetMultiDB{DB: db}), testUserID)

	t.Run("AddCommChannel", func(t *testing.T) {
		req := dto4contactus.AddCommChannelRequest{
			CommChannelRequest: dto4contactus.CommChannelRequest{
				ContactRequest: baseContactReq,
				ChannelType:    with.CommChannelTypeEmail,
				ChannelID:      "User@Example.COM",
			},
			Type: "work",
			Note: "Work email",
		}

		err := AddCommChannel(uCtx, req)
		require.NoError(t, err)

		// Adding the exact same channel again is a no-op and returns nil
		err = AddCommChannel(uCtx, req)
		assert.NoError(t, err)

		// Also add a second channel
		req2 := dto4contactus.AddCommChannelRequest{
			CommChannelRequest: dto4contactus.CommChannelRequest{
				ContactRequest: baseContactReq,
				ChannelType:    with.CommChannelTypeEmail,
				ChannelID:      "second@example.com",
			},
			Type: "personal",
		}
		err = AddCommChannel(uCtx, req2)
		require.NoError(t, err)

		// params.GetRecords error branch
		err = AddCommChannel(errCtx, req)
		assert.Error(t, err)
	})

	t.Run("UpdateCommChannel", func(t *testing.T) {
		// Non-existent channel returns error
		missingReq := dto4contactus.UpdateCommChannelRequest{
			CommChannelRequest: dto4contactus.CommChannelRequest{
				ContactRequest: baseContactReq,
				ChannelType:    with.CommChannelTypeEmail,
				ChannelID:      "missing@example.com",
			},
		}
		err := UpdateCommChannel(uCtx, missingReq)
		assert.Error(t, err)

		// Update type, note, and newChannelID
		newType := "personal"
		newNote := "Updated note"
		newID := "NewUser@Example.COM"
		updateReq := dto4contactus.UpdateCommChannelRequest{
			CommChannelRequest: dto4contactus.CommChannelRequest{
				ContactRequest: baseContactReq,
				ChannelType:    with.CommChannelTypeEmail,
				ChannelID:      "user@example.com",
			},
			Type:         &newType,
			Note:         &newNote,
			NewChannelID: &newID,
		}
		err = UpdateCommChannel(uCtx, updateReq)
		require.NoError(t, err)

		// params.GetRecords error branch
		err = UpdateCommChannel(errCtx, updateReq)
		assert.Error(t, err)
	})

	t.Run("DeleteCommChannel", func(t *testing.T) {
		// Deleting non-existent channel is a no-op
		nonExistentReq := dto4contactus.DeleteCommChannelRequest{
			ContactRequest: baseContactReq,
			ChannelType:    with.CommChannelTypeEmail,
			ChannelID:      "nonexistent@example.com",
		}
		err := DeleteCommChannel(uCtx, nonExistentReq)
		assert.NoError(t, err)

		// Delete one channel while another remains on contact_comm (len(channels) > 0 branch)
		// Note: "user@example.com" was updated to "newuser@example.com" earlier.
		delReq1 := dto4contactus.DeleteCommChannelRequest{
			ContactRequest: baseContactReq,
			ChannelType:    with.CommChannelTypeEmail,
			ChannelID:      "newuser@example.com",
		}
		err = DeleteCommChannel(uCtx, delReq1)
		require.NoError(t, err)

		// Delete the only channel on a contact to cover len(channels) == 0
		seedActiveContact(t, db, "single_del")
		addSingle := dto4contactus.AddCommChannelRequest{
			CommChannelRequest: dto4contactus.CommChannelRequest{
				ContactRequest: dto4contactus.ContactRequest{
					SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
					ContactID:    "single_del",
				},
				ChannelType: with.CommChannelTypeEmail,
				ChannelID:   "one@example.com",
			},
			Type: "work",
		}
		require.NoError(t, AddCommChannel(uCtx, addSingle))

		delSingle := dto4contactus.DeleteCommChannelRequest{
			ContactRequest: addSingle.ContactRequest,
			ChannelType:    with.CommChannelTypeEmail,
			ChannelID:      "one@example.com",
		}
		err = DeleteCommChannel(uCtx, delSingle)
		require.NoError(t, err)

		// params.GetRecords error branch
		err = DeleteCommChannel(errCtx, delReq1)
		assert.Error(t, err)
	})
}

func TestDeleteCommChannelWorker_MultipleChannels(t *testing.T) {
	entry := dal4contactus.NewContactEntry(testSpaceID, "c_multi")
	entry.Data.Emails = map[string]*with.CommunicationChannelProps{
		"a@example.com": {},
		"b@example.com": {},
	}
	moduleParams := dal4contactus.NewContactusSpaceWorkerParams(facade.NewUserContext(testUserID), testSpaceID)
	params := dal4contactus.NewContactWorkerParams(moduleParams, "c_multi")
	params.Contact = entry

	req := dto4contactus.DeleteCommChannelRequest{
		ChannelType: with.CommChannelTypeEmail,
		ChannelID:   "a@example.com",
	}
	err := deleteCommChannelWorker(params, req)
	assert.NoError(t, err)
	assert.Len(t, params.ContactUpdates, 1)
	assert.Len(t, entry.Data.Emails, 1)
}
