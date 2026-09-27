package dal4contactus

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
)

func TestNewContacts(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		contacts := NewContacts("space1", "c1", "c2")
		require.Len(t, contacts, 2)
		assert.Equal(t, "c1", contacts[0].ID)
		assert.Equal(t, "c2", contacts[1].ID)
	})

	t.Run("empty_id_panics", func(t *testing.T) {
		assert.Panics(t, func() {
			_ = NewContacts("space1", "c1", "")
		})
	})
}

func TestContactRecords(t *testing.T) {
	contacts := NewContacts("space1", "c1", "c2")
	records := ContactRecords(contacts)
	require.Len(t, records, 2)
	assert.Same(t, contacts[0].Record, records[0])
	assert.Same(t, contacts[1].Record, records[1])
}

func TestGetContactsByIDs(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	const spaceID coretypes.SpaceID = "space_mult"
	c1 := NewContactEntry(spaceID, "c1")
	c2 := NewContactEntry(spaceID, "c2")

	now := time.Now()
	for _, c := range []ContactEntry{c1, c2} {
		c.Data.Type = briefs4contactus.ContactTypePerson
		c.Data.Gender = dbmodels.GenderFemale
		c.Data.AgeGroup = dbmodels.AgeGroupAdult
		c.Data.Status = dbmodels.StatusActive
		c.Data.Names = &person.NameFields{FirstName: "Test"}
		c.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		c.Data.CreatedAt = now
		c.Data.CreatedBy = "user1"
		c.Data.IncreaseVersion(now, "user1")
		require.NoError(t, c.Data.Validate())
	}

	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.InsertMulti(ctx, ContactRecords([]ContactEntry{c1, c2}))
	}))

	t.Run("with_non_nil_tx", func(t *testing.T) {
		contacts, err := GetContactsByIDs(context.Background(), db, spaceID, []string{"c1", "c2"})
		assert.NoError(t, err)
		assert.Len(t, contacts, 2)
	})

	t.Run("with_nil_tx_and_db_in_context", func(t *testing.T) {
		ctx := facade.WithSneatDB(context.Background(), db)
		contacts, err := GetContactsByIDs(ctx, nil, spaceID, []string{"c1", "c2"})
		assert.NoError(t, err)
		assert.Len(t, contacts, 2)
	})

	t.Run("with_nil_tx_and_no_db_in_context", func(t *testing.T) {
		expectedErr := errors.New("db provider error")
		facade.SetDefaultSneatDBProvider(func(ctx context.Context) (dal.DB, error) {
			return nil, expectedErr
		})
		_, err := GetContactsByIDs(context.Background(), nil, spaceID, []string{"c1", "c2"})
		assert.ErrorIs(t, err, expectedErr)
	})
}
