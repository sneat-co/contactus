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
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

type mockDeleteTx struct {
	dal.ReadwriteTransaction
	getMultiErr    error
	updateMultiErr error
}

func (m mockDeleteTx) GetMulti(ctx context.Context, records []record.Record) error {
	if m.getMultiErr != nil {
		return m.getMultiErr
	}
	if m.ReadwriteTransaction != nil {
		return m.ReadwriteTransaction.GetMulti(ctx, records)
	}
	for _, r := range records {
		r.SetError(nil)
		if data, ok := r.Data().(*dbo4contactus.ContactDbo); ok {
			fillValidContact(data)
		}
	}
	return nil
}

// fillValidContact makes data a valid active person contact, as a stored one
// is: the status writers validate each contact they write.
func fillValidContact(data *dbo4contactus.ContactDbo) {
	data.Type = briefs4contactus.ContactTypePerson
	data.Status = dbmodels.StatusActive
	data.Gender = dbmodels.GenderUnknown
	data.AgeGroup = dbmodels.AgeGroupAdult
	data.Names = &person.NameFields{FirstName: "Valid"}
	data.CountryID = with.UnknownCountryID
	data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	data.CreatedAt = time.Now()
	data.CreatedBy = "seed"
	data.IncreaseVersion(time.Now(), "seed")
}

// Get reads one record the way GetMulti does: the status routes read each
// requested contact with Get.
func (m mockDeleteTx) Get(ctx context.Context, r record.Record) error {
	return m.GetMulti(ctx, []record.Record{r})
}

func (m mockDeleteTx) UpdateMulti(ctx context.Context, keys []*record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	if m.updateMultiErr != nil {
		return m.updateMultiErr
	}
	if m.ReadwriteTransaction != nil {
		return m.ReadwriteTransaction.UpdateMulti(ctx, keys, updates, preconditions...)
	}
	return nil
}

func newValidSpaceParams(userID string, spaceID coretypes.SpaceID) *dal4contactus.ContactusSpaceWorkerParams {
	params := dal4contactus.NewContactusSpaceWorkerParams(facade.NewUserContext(userID), spaceID)
	params.Space.ID = spaceID
	now := time.Now()
	params.Space.Data.Type = coretypes.SpaceTypeFamily
	params.Space.Data.Title = "Test space"
	params.Space.Data.Status = dbmodels.StatusActive
	params.Space.Data.CreatedAt = now
	params.Space.Data.CreatedBy = "seed"
	params.Space.Data.IncreaseVersion(now, "seed")
	params.Space.Data.UserIDs = []string{userID}
	return params
}

func TestDeleteContact_Scenarios(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "contact_to_delete")

	t.Run("invalid request fails validation", func(t *testing.T) {
		err := DeleteContact(userCtx(ctx, testUserID), dto4contactus.ContactRequest{})
		require.Error(t, err)
	})

	t.Run("cannot delete contact representing space", func(t *testing.T) {
		params := newValidSpaceParams(testUserID, testSpaceID)
		err := deleteContactTxWorker(ctx, mockDeleteTx{}, params, string(testSpaceID))
		require.Error(t, err)
		require.Contains(t, err.Error(), "cannot delete contact that represents space/company itself")
	})

	t.Run("GetRecords failure", func(t *testing.T) {
		params := newValidSpaceParams(testUserID, testSpaceID)
		tx := mockDeleteTx{getMultiErr: errors.New("simulated GetMulti failure")}
		err := deleteContactTxWorker(ctx, tx, params, "contact1")
		require.Error(t, err)
		require.Contains(t, err.Error(), "simulated GetMulti failure")
	})

	t.Run("GetRelatedContacts failure", func(t *testing.T) {
		params := newValidSpaceParams(testUserID, testSpaceID)
		tx := &mockDeleteWithChildTx{failOnSecondGetMulti: true}
		err := deleteContactTxWorker(ctx, tx, params, "parent_contact")
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to get descendant contacts")
	})

	t.Run("deletion with subcontacts", func(t *testing.T) {
		params := newValidSpaceParams(testUserID, testSpaceID)
		tx := &mockDeleteWithChildTx{failOnSecondGetMulti: false}
		err := deleteContactTxWorker(ctx, tx, params, "parent_contact")
		require.NoError(t, err)
		require.Len(t, tx.events, 2, "delete must persist an event for parent and child")
		for _, event := range tx.events {
			require.Equal(t, "deleted", event.Status)
			require.NoError(t, event.Validate())
		}
	})

	t.Run("Space Data Validate failure", func(t *testing.T) {
		params := newValidSpaceParams(testUserID, testSpaceID)
		params.Space.Data.Type = "" // invalid type
		tx := mockDeleteTx{}
		err := deleteContactTxWorker(ctx, tx, params, "contact1")
		require.Error(t, err)
	})

	t.Run("tx UpdateMulti failure", func(t *testing.T) {
		params := newValidSpaceParams(testUserID, testSpaceID)
		tx := mockDeleteTx{updateMultiErr: errors.New("simulated UpdateMulti failure")}
		err := deleteContactTxWorker(ctx, tx, params, "contact1")
		require.Error(t, err)
		require.Contains(t, err.Error(), "simulated UpdateMulti failure")
	})

	t.Run("successful deletion via DeleteContact", func(t *testing.T) {
		req := dto4contactus.ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			ContactID:    "contact_to_delete",
		}
		err := DeleteContact(userCtx(ctx, testUserID), req)
		require.NoError(t, err)
	})
}

type mockDeleteWithChildTx struct {
	events []contract4contactus.ContactAuthorityEvent
	dal.ReadwriteTransaction
	failOnSecondGetMulti bool
	calls                int
}

// GetMulti fills parent_contact as a parent of child1, and any other contact
// as its child (or fails reading one, with failOnSecondGetMulti).
func (m *mockDeleteWithChildTx) GetMulti(ctx context.Context, records []record.Record) error {
	m.calls++
	for _, r := range records {
		data, ok := r.Data().(*dbo4contactus.ContactDbo)
		if !ok {
			continue
		}
		if r.Key().ID == "parent_contact" {
			fillValidContact(data)
			childBrief := &briefs4contactus.ContactBrief{}
			childBrief.RelatedAs = RelatedAsChild
			data.Contacts = map[string]*briefs4contactus.ContactBrief{
				string(testSpaceID) + "_child1": childBrief,
			}
			continue
		}
		if m.failOnSecondGetMulti {
			return errors.New("child GetMulti failed")
		}
		r.SetError(nil)
		fillValidContact(data)
		data.ParentID = "parent_contact"
	}
	return nil
}

// Get reads one record the way GetMulti does: the status routes read each
// requested contact with Get.
func (m *mockDeleteWithChildTx) Get(ctx context.Context, r record.Record) error {
	return m.GetMulti(ctx, []record.Record{r})
}

func (m *mockDeleteWithChildTx) UpdateMulti(ctx context.Context, keys []*record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	return nil
}

func (m *mockDeleteWithChildTx) Insert(_ context.Context, r record.Record, _ ...dal.InsertOption) error {
	event := r.Data().(*contract4contactus.ContactAuthorityEvent)
	if err := event.Validate(); err != nil {
		return err
	}
	m.events = append(m.events, *event)
	return nil
}
