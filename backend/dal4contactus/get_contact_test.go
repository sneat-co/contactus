package dal4contactus

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
)

func TestGetContact(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	const spaceID coretypes.SpaceID = "space_gc"
	const contactID = "contact_gc"

	entry := NewContactEntry(spaceID, contactID)
	entry.Data.Type = briefs4contactus.ContactTypePerson
	entry.Data.Gender = dbmodels.GenderFemale
	entry.Data.AgeGroup = dbmodels.AgeGroupAdult
	entry.Data.Status = dbmodels.StatusActive
	entry.Data.Names = &person.NameFields{FirstName: "ContactTest"}
	entry.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	now := time.Now()
	entry.Data.CreatedAt = now
	entry.Data.CreatedBy = "user1"
	entry.Data.IncreaseVersion(now, "user1")
	require.NoError(t, entry.Data.Validate())

	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, entry.Record)
	}))

	t.Run("GetContact", func(t *testing.T) {
		target := NewContactEntry(spaceID, contactID)
		err := GetContact(context.Background(), db, target)
		assert.NoError(t, err)
	})

	t.Run("GetContactByID", func(t *testing.T) {
		target, err := GetContactByID(context.Background(), db, spaceID, contactID)
		assert.NoError(t, err)
		assert.Equal(t, contactID, target.ID)
	})
}
