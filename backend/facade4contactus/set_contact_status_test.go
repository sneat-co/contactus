package facade4contactus

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

type mockStatusTx struct {
	dal.ReadwriteTransaction
	getErr         error
	getMultiErr    error
	getMultiCalls  *int
	failOnGetMulti int
	updateMultiErr error
	populateChild  bool
}

func (m mockStatusTx) Get(ctx context.Context, rec record.Record) error {
	if m.getErr != nil {
		return m.getErr
	}
	if m.populateChild {
		if data, ok := rec.Data().(*dbo4contactus.ContactDbo); ok {
			data.Type = briefs4contactus.ContactTypePerson
			data.Status = dbmodels.StatusActive
			childBrief := &briefs4contactus.ContactBrief{}
			childBrief.RelatedAs = RelatedAsChild
			data.Contacts = map[string]*briefs4contactus.ContactBrief{
				"child1": childBrief,
			}
		}
	}
	if m.ReadwriteTransaction != nil {
		return m.ReadwriteTransaction.Get(ctx, rec)
	}
	return nil
}

func (m mockStatusTx) GetMulti(ctx context.Context, records []record.Record) error {
	if m.getMultiCalls != nil {
		*m.getMultiCalls++
		if *m.getMultiCalls == m.failOnGetMulti {
			return m.getMultiErr
		}
		if m.populateChild && *m.getMultiCalls == m.failOnGetMulti-1 {
			for _, rec := range records {
				if err := m.Get(ctx, rec); err != nil {
					return err
				}
				rec.SetError(nil)
			}
			return nil
		}
		return nil
	}
	if m.getMultiErr != nil {
		return m.getMultiErr
	}
	if m.ReadwriteTransaction != nil {
		return m.ReadwriteTransaction.GetMulti(ctx, records)
	}
	return nil
}

func (m mockStatusTx) UpdateMulti(ctx context.Context, keys []*record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	if m.updateMultiErr != nil {
		return m.updateMultiErr
	}
	if m.ReadwriteTransaction != nil {
		return m.ReadwriteTransaction.UpdateMulti(ctx, keys, updates, preconditions...)
	}
	return nil
}

func TestSetContactsStatus_Errors(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testUserID)

	t.Run("invalid request fails validation", func(t *testing.T) {
		err := SetContactsStatus(userCtx(ctx, testUserID), dto4contactus.SetContactsStatusRequest{})
		require.Error(t, err)
	})

	t.Run("space worker failure wrapped", func(t *testing.T) {
		req := dto4contactus.SetContactsStatusRequest{
			ContactsRequest: dto4contactus.ContactsRequest{
				SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
				ContactIDs:   []string{"c1"},
			},
			Status: dbmodels.StatusActive,
		}
		err := SetContactsStatus(userCtx(ctx, "non-member"), req)
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to set contact status")
	})
}

func TestSetContactsStatusTxWorker_Errors(t *testing.T) {
	ctx := context.Background()
	params := newValidSpaceParams(testUserID, testSpaceID)

	t.Run("params GetRecords error", func(t *testing.T) {
		p := newValidSpaceParams(testUserID, testSpaceID)
		tx := mockStatusTx{getMultiErr: errors.New("fail module read")}
		err := setContactsStatusTxWorker(ctx, tx, p, []string{"c1"}, dbmodels.StatusActive)
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to get space contacts brief record")
	})

	t.Run("collect contacts read error", func(t *testing.T) {
		p := newValidSpaceParams(testUserID, testSpaceID)
		calls := 0
		tx := mockStatusTx{getMultiCalls: &calls, failOnGetMulti: 2, getMultiErr: errors.New("contact read fail")}
		err := setContactsStatusTxWorker(ctx, tx, p, []string{"c1"}, dbmodels.StatusActive)
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to get contact records")
	})

	t.Run("collect contacts GetRelatedContacts error", func(t *testing.T) {
		p := newValidSpaceParams(testUserID, testSpaceID)
		calls := 0
		tx := mockStatusTx{
			populateChild:  true,
			getMultiCalls:  &calls,
			failOnGetMulti: 3,
			getMultiErr:    errors.New("child fetch fail"),
		}
		err := setContactsStatusTxWorker(ctx, tx, p, []string{"c1"}, dbmodels.StatusActive)
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to get descendant contacts")
	})

	t.Run("applyContactsStatusChange validation error", func(t *testing.T) {
		invalidContact := dal4contactus.NewContactEntry(testSpaceID, "invalid")
		invalidContact.Data.Status = dbmodels.StatusActive // different from new status
		// Missing Type, Names, etc. will fail Data.Validate()
		err := applyContactsStatusChange(ctx, mockStatusTx{}, params, nil, []dal4contactus.ContactEntry{invalidContact}, dbmodels.StatusArchived)
		require.Error(t, err)
	})

	t.Run("applyContactsStatusChange UpdateMulti error", func(t *testing.T) {
		validContact := dal4contactus.NewContactEntry(testSpaceID, "c1")
		validContact.Data.Type = briefs4contactus.ContactTypePerson
		validContact.Data.Status = dbmodels.StatusActive
		validContact.Data.Gender = dbmodels.GenderUnknown
		validContact.Data.AgeGroup = dbmodels.AgeGroupAdult
		validContact.Data.Names = &person.NameFields{FirstName: "Valid"}
		validContact.Data.CountryID = with.UnknownCountryID
		validContact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		validContact.Data.CreatedAt = time.Now()
		validContact.Data.CreatedBy = "seed"
		validContact.Data.IncreaseVersion(time.Now(), "seed")

		tx := mockStatusTx{updateMultiErr: errors.New("update multi failed")}
		err := applyContactsStatusChange(ctx, tx, params, nil, []dal4contactus.ContactEntry{validContact}, dbmodels.StatusArchived)
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to update contact records to set status to")
	})
}

func (m mockStatusTx) Insert(ctx context.Context, r record.Record, conditions ...dal.InsertOption) error {
	event := r.Data().(*contract4contactus.ContactAuthorityEvent)
	if err := event.Validate(); err != nil {
		return err
	}
	if m.ReadwriteTransaction != nil {
		return m.ReadwriteTransaction.Insert(ctx, r, conditions...)
	}
	return nil
}
