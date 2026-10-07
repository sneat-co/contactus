package facade4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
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

type mockFailUpdateTx struct {
	dal.ReadwriteTransaction
}

func (m mockFailUpdateTx) Update(ctx context.Context, key *record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	return errors.New("tx update failed")
}

func helperContactWorkerParams(spaceID coretypes.SpaceID, contactID string, userID ...string) *dal4contactus.ContactWorkerParams {
	uid := roleGateOwnerUserID
	if len(userID) > 0 {
		uid = userID[0]
	}
	uCtx := facade.NewUserContext(uid)
	moduleParams := dal4contactus.NewContactusSpaceWorkerParams(uCtx, spaceID)
	return dal4contactus.NewContactWorkerParams(moduleParams, contactID)
}

func TestUpdateContactTx_ValidationAndNormalization(t *testing.T) {
	t.Run("invalid_request", func(t *testing.T) {
		err := UpdateContactTx(context.Background(), nil, dto4contactus.UpdateContactRequest{}, nil)
		require.Error(t, err)
	})

	t.Run("names_fullname_matches", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		req := dto4contactus.UpdateContactRequest{
			ContactRequest: dto4contactus.ContactRequest{
				SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
				ContactID:    roleGateOtherContactID,
			},
			Names: &person.NameFields{
				FirstName: "John",
				LastName:  "Doe",
				FullName:  "John Doe",
			},
		}
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := helperContactWorkerParams(testSpaceID, roleGateOtherContactID)
			return UpdateContactTx(ctx, tx, req, params)
		}))
		assert.Equal(t, "", req.Names.FullName)
	})

	t.Run("names_fullname_does_not_match", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		req := dto4contactus.UpdateContactRequest{
			ContactRequest: dto4contactus.ContactRequest{
				SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
				ContactID:    roleGateOtherContactID,
			},
			Names: &person.NameFields{
				FirstName: "John",
				LastName:  "Doe",
				FullName:  "Johnny",
			},
		}
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := helperContactWorkerParams(testSpaceID, roleGateOtherContactID)
			return UpdateContactTx(ctx, tx, req, params)
		}))
		assert.Equal(t, "Johnny", req.Names.FullName)
	})
}

func TestUpdateContactTx_WorkerErrors(t *testing.T) {
	t.Run("get_records_error", func(t *testing.T) {
		db := sneatcoretesting.NewMemoryDB()
		ctx := context.Background()
		req := dto4contactus.UpdateContactRequest{
			ContactRequest: dto4contactus.ContactRequest{
				SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
				ContactID:    "c1",
			},
			Gender: dbmodels.GenderMale,
		}
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := helperContactWorkerParams(testSpaceID, "c1")
			// Records are not in DB, so GetRecords fails with record not found
			err := UpdateContactTx(ctx, tx, req, params)
			require.Error(t, err)
			return nil
		}))
	})

	t.Run("contact_invalid_after_loading", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		// Modify contact in DB to have an invalid status
		c := dal4contactus.NewContactEntry(testSpaceID, roleGateOtherContactID)
		require.NoError(t, db.Get(ctx, c.Record))
		c.Data.Status = "INVALID_STATUS"
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return dal.WithoutValidation(tx).Set(ctx, c.Record)
		}))

		req := dto4contactus.UpdateContactRequest{
			ContactRequest: dto4contactus.ContactRequest{
				SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
				ContactID:    roleGateOtherContactID,
			},
			Gender: dbmodels.GenderMale,
		}
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := helperContactWorkerParams(testSpaceID, roleGateOtherContactID)
			err := UpdateContactTx(ctx, tx, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "contact DBO is not valid after loading from DB")
			return nil
		}))
	})

	t.Run("contact_invalid_after_updating_fields", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		vat := "VAT12345"
		req := dto4contactus.UpdateContactRequest{
			ContactRequest: dto4contactus.ContactRequest{
				SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
				ContactID:    roleGateOtherContactID,
			},
			VatNumber: &vat,
		}
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := helperContactWorkerParams(testSpaceID, roleGateOtherContactID)
			err := UpdateContactTx(ctx, tx, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "contact DBO is not valid after updating")
			return nil
		}))
	})

	t.Run("tx_update_fails", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		req := dto4contactus.UpdateContactRequest{
			ContactRequest: dto4contactus.ContactRequest{
				SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
				ContactID:    roleGateOtherContactID,
			},
			Gender: dbmodels.GenderMale,
		}
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := helperContactWorkerParams(testSpaceID, roleGateOtherContactID)
			mockTx := mockFailUpdateTx{ReadwriteTransaction: tx}
			err := UpdateContactTx(ctx, mockTx, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "tx update failed")
			return nil
		}))
	})
}

func TestUpdateContactTx_UpdateAllFields(t *testing.T) {
	ctx, db := newRoleGateFixture(t)
	dob := "1990-05-15"
	vat := "VAT987"
	addr := &dbmodels.Address{City: "London", CountryID: "GB"}

	// Change contact type in DB to company so that VAT number doesn't violate Person validation
	c := dal4contactus.NewContactEntry(testSpaceID, roleGateOtherContactID)
	require.NoError(t, db.Get(ctx, c.Record))
	c.Data.Type = briefs4contactus.ContactTypeCompany
	c.Data.CountryID = "GB"
	c.Data.Gender = ""
	c.Data.AgeGroup = ""
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, c.Record)
	}))

	req := dto4contactus.UpdateContactRequest{
		ContactRequest: dto4contactus.ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			ContactID:    roleGateOtherContactID,
		},
		Address:     addr,
		VatNumber:   &vat,
		DateOfBirth: &dob,
	}

	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		params := helperContactWorkerParams(testSpaceID, roleGateOtherContactID)
		return UpdateContactTx(ctx, tx, req, params)
	}))

	updated := readRoleGateContact(t, db, roleGateOtherContactID)
	assert.Equal(t, "London", updated.Data.Address.City)
	assert.Equal(t, vat, updated.Data.VATNumber)
	assert.Equal(t, dob, updated.Data.DoB)

	// Now test Gender and AgeGroup on a person contact
	c2 := dal4contactus.NewContactEntry(testSpaceID, roleGateMemberContactID)
	require.NoError(t, db.Get(ctx, c2.Record))
	assert.Equal(t, string(briefs4contactus.ContactTypePerson), string(c2.Data.Type))

	reqPerson := dto4contactus.UpdateContactRequest{
		ContactRequest: dto4contactus.ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			ContactID:    roleGateMemberContactID,
		},
		Gender:   dbmodels.GenderFemale,
		AgeGroup: dbmodels.AgeGroupSenior,
	}

	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		params := helperContactWorkerParams(testSpaceID, roleGateMemberContactID)
		return UpdateContactTx(ctx, tx, reqPerson, params)
	}))

	updatedPerson := readRoleGateContact(t, db, roleGateMemberContactID)
	assert.Equal(t, dbmodels.GenderFemale, updatedPerson.Data.Gender)
	assert.Equal(t, dbmodels.AgeGroupSenior, updatedPerson.Data.AgeGroup)
}
