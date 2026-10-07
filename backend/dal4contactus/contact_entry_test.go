package dal4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewContactEntry(t *testing.T) {
	entry := NewContactEntry("space1", "c1")
	assert.Equal(t, "c1", entry.ID)
	assert.Equal(t, "space1:c1", entry.FullID)
	assert.NotNil(t, entry.Key)
	assert.NotNil(t, entry.Data)
	assert.NotNil(t, entry.Record)
}

func TestNewContactEntryWithData(t *testing.T) {
	data := &dbo4contactus.ContactDbo{}
	entry := NewContactEntryWithData("space1", "c1", data)
	assert.Equal(t, "c1", entry.ID)
	assert.Same(t, data, entry.Data)
}

func TestFindContactEntryByContactID(t *testing.T) {
	contacts := []ContactEntry{
		NewContactEntry("space1", "c1"),
		NewContactEntry("space1", "c2"),
	}

	t.Run("found", func(t *testing.T) {
		entry, found := FindContactEntryByContactID(contacts, "c2")
		assert.True(t, found)
		assert.Equal(t, "c2", entry.ID)
	})

	t.Run("not_found", func(t *testing.T) {
		entry, found := FindContactEntryByContactID(contacts, "c3")
		assert.False(t, found)
		assert.Empty(t, entry.ID)
	})
}

func TestGetContactusSpace(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	const spaceID coretypes.SpaceID = "space_test"
	spaceEntry := NewContactusSpaceEntry(spaceID)

	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, spaceEntry.Record)
	}))

	t.Run("with_non_nil_tx", func(t *testing.T) {
		target := NewContactusSpaceEntry(spaceID)
		err := GetContactusSpace(context.Background(), db, target)
		assert.NoError(t, err)
	})

	t.Run("with_nil_tx_and_db_in_context", func(t *testing.T) {
		ctx := facade.WithSneatDB(context.Background(), db)
		target := NewContactusSpaceEntry(spaceID)
		err := GetContactusSpace(ctx, nil, target)
		assert.NoError(t, err)
	})

	t.Run("with_nil_tx_and_no_db_in_context", func(t *testing.T) {
		expectedErr := errors.New("db provider error")
		facade.SetDefaultSneatDBProvider(func(ctx context.Context) (dal.DB, error) {
			return nil, expectedErr
		})
		target := NewContactusSpaceEntry(spaceID)
		err := GetContactusSpace(context.Background(), nil, target)
		assert.ErrorIs(t, err, expectedErr)
	})
}
