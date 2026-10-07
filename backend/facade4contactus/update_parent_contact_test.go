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
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

type mockUpdateTx struct {
	dal.ReadwriteTransaction
	updateErr error
}

func (m mockUpdateTx) Update(ctx context.Context, key *record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	return nil
}

func TestUpdateParentContact(t *testing.T) {
	ctx := context.Background()

	contact := dal4contactus.NewContactEntry(testSpaceID, "child1")
	contact.Data.Type = briefs4contactus.ContactTypePerson
	contact.Data.Gender = dbmodels.GenderMale
	contact.Data.Names = &person.NameFields{FirstName: "Child"}

	validParent := dal4contactus.NewContactEntry(testSpaceID, "parent1")
	validParent.Data.Type = briefs4contactus.ContactTypePerson
	validParent.Data.Status = dbmodels.StatusActive
	validParent.Data.Gender = dbmodels.GenderFemale
	validParent.Data.AgeGroup = dbmodels.AgeGroupAdult
	validParent.Data.Names = &person.NameFields{FirstName: "Parent"}
	validParent.Data.CountryID = with.UnknownCountryID
	validParent.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	validParent.Data.CreatedAt = time.Now()
	validParent.Data.CreatedBy = "seed"

	t.Run("success", func(t *testing.T) {
		tx := mockUpdateTx{}
		err := updateParentContact(ctx, tx, testSpaceID, contact, validParent)
		require.NoError(t, err)
	})

	t.Run("parent validation error", func(t *testing.T) {
		invalidParent := dal4contactus.NewContactEntry(testSpaceID, "parent_invalid")
		// uninitialized Data will fail Data.Validate()
		tx := mockUpdateTx{}
		err := updateParentContact(ctx, tx, testSpaceID, contact, invalidParent)
		require.Error(t, err)
		require.Contains(t, err.Error(), "parent contact DBO validation error")
	})

	t.Run("tx update error", func(t *testing.T) {
		tx := mockUpdateTx{updateErr: errors.New("write failure")}
		err := updateParentContact(ctx, tx, testSpaceID, contact, validParent)
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to update parent contact record")
	})
}
