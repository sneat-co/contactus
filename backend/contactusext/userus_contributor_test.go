package contactusext

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-core-modules/userus/facade4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// TestSetUserCountry_MultiSpace_AllReadsBeforeAnyWrite is the regression test
// for the production 500: "firestore: read after write in transaction".
//
// facade4userus.SetUserCountry loops over every space a user belongs to
// inside ONE Firestore transaction. Before the fix, the contactus updater did
// its reads AND writes for a space in a single call
// (UpdateUserContactCountryInSpace), so with 2+ spaces the second space's
// reads landed after the first space's writes - exactly what Firestore
// rejects. dalgo2memory.WithNoReadsAfterWritesInTransaction (wired in by
// sneatcoretesting.NewMemoryDB) enforces the identical ordering rule in
// memory and returns the byte-identical error message, so this test can
// catch the bug WITHOUT a Firestore emulator.
//
// This exercises the REAL contactus implementation end to end (not a test
// double), with 3 spaces, which is required to reproduce the bug - a
// single-space fixture cannot trigger read-after-write.
func TestSetUserCountry_MultiSpace_AllReadsBeforeAnyWrite(t *testing.T) {
	const userID = "usermultispace"
	spaceIDs := []coretypes.SpaceID{"space1", "space2", "space3"}

	db := sneatcoretesting.NewMemoryDB()
	now := time.Now()

	userData := &dbo4userus.UserDbo{
		ContactBase: briefs4contactus.ContactBase{
			ContactBrief: briefs4contactus.ContactBrief{
				Type:     briefs4contactus.ContactTypePerson,
				Gender:   dbmodels.GenderMale,
				AgeGroup: dbmodels.AgeGroupAdult,
				Names:    &person.NameFields{FirstName: "Multi"},
			},
			Status: dbmodels.StatusActive,
		},
		Created: dbmodels.CreatedInfo{
			Client: dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"},
		},
		Spaces: make(map[string]*dbo4userus.UserSpaceBrief, len(spaceIDs)),
	}
	userData.CountryID = with.UnknownCountryID

	var records []record.Record
	for _, spaceID := range spaceIDs {
		contactID := "contact" + string(spaceID)

		space := dbo4spaceus.NewSpaceEntry(spaceID)
		space.Data.Type = coretypes.SpaceTypeGroup
		space.Data.Title = "Space " + string(spaceID)
		space.Data.Status = dbmodels.StatusActive
		space.Data.CreatedAt = now
		space.Data.CreatedBy = userID
		space.Data.IncreaseVersion(now, userID)
		space.Data.UserIDs = []string{userID}
		require.NoError(t, space.Data.Validate())

		brief := &briefs4contactus.ContactBrief{
			Type:     briefs4contactus.ContactTypePerson,
			Gender:   dbmodels.GenderMale,
			AgeGroup: dbmodels.AgeGroupAdult,
			Names:    &person.NameFields{FirstName: "Multi"},
		}
		brief.UserID = userID

		module := dal4contactus.NewContactusSpaceEntry(spaceID)
		module.Data.AddContact(contactID, brief)
		module.Data.UserIDs = []string{userID}
		require.NoError(t, module.Data.Validate())

		contact := dal4contactus.NewContactEntry(spaceID, contactID)
		contact.Data.ContactBrief = *brief
		contact.Data.Status = dbmodels.StatusActive
		contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		contact.Data.CreatedAt = now
		contact.Data.CreatedBy = userID
		require.NoError(t, contact.Data.Validate())

		records = append(records, space.Record, module.Record, contact.Record)

		userData.SpaceIDs = append(userData.SpaceIDs, string(spaceID))
		userData.Spaces[string(spaceID)] = &dbo4userus.UserSpaceBrief{
			SpaceBrief: dbo4spaceus.SpaceBrief{
				Type:   coretypes.SpaceTypeGroup,
				Status: dbmodels.StatusActive,
			},
			UserContactID: contactID,
			Roles:         []string{"member"},
		}
	}

	user := dbo4userus.NewUserEntryWithDbo(userID, userData)
	records = append(records, user.Record)

	require.NoError(t, db.RunReadwriteTransaction(
		context.Background(),
		func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.InsertMulti(ctx, records)
		},
	))

	// Wire the REAL contactus implementation, exactly as contactusext.Extension() does.
	facade4userus.RegisterContactusCountryUpdater(userusContactusContributor{})

	ctx := facade.NewContextWithUserID(facade.WithSneatDB(context.Background(), db), userID)
	err := facade4userus.SetUserCountry(ctx, facade4userus.SetUserCountryRequest{CountryID: "GB"})
	require.NoError(t, err, "set_user_country must succeed for a user with 3+ spaces "+
		"(production regression: 'firestore: read after write in transaction')")

	updatedUser := dbo4userus.NewUserEntry(userID)
	require.NoError(t, db.Get(context.Background(), updatedUser.Record))
	require.Equal(t, "GB", updatedUser.Data.CountryID)

	for _, spaceID := range spaceIDs {
		contactID := "contact" + string(spaceID)

		space := dbo4spaceus.NewSpaceEntry(spaceID)
		require.NoError(t, db.Get(context.Background(), space.Record))
		require.Equal(t, "GB", space.Data.CountryID, "space %s must get the country", spaceID)

		module := dal4contactus.NewContactusSpaceEntry(spaceID)
		require.NoError(t, db.Get(context.Background(), module.Record))
		brief := module.Data.GetContactBriefByContactID(contactID)
		require.NotNil(t, brief)
		require.Equal(t, "GB", brief.CountryID, "space module contact brief for %s must get the country", spaceID)

		contact := dal4contactus.NewContactEntry(spaceID, contactID)
		require.NoError(t, db.Get(context.Background(), contact.Record))
		require.Equal(t, "GB", contact.Data.CountryID, "contact record for %s must get the country", spaceID)
	}
}

func TestUserusContactusContributor_Errors(t *testing.T) {
	contributor := userusContactusContributor{}
	db := sneatcoretesting.NewMemoryDB()
	spaceID := coretypes.SpaceID("space_err")
	userID := "user_err"

	t.Run("collect_get_records_error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		facadeCtx := facade.NewContextWithUserID(facade.WithSneatDB(ctx, db), userID)
		_ = db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_, err := contributor.CollectUserContactCountryUpdates(facadeCtx, tx, spaceID, userID, "US")
			require.Error(t, err)
			return nil
		})
	})

	t.Run("collect_contact_get_error", func(t *testing.T) {
		space := dbo4spaceus.NewSpaceEntry(spaceID)
		space.Data.Type = coretypes.SpaceTypeGroup
		space.Data.Status = dbmodels.StatusActive
		space.Data.CountryID = "US"
		space.Data.UserIDs = []string{userID}
		space.Data.CreatedAt = time.Now()
		space.Data.CreatedBy = userID
		space.Data.IncreaseVersion(time.Now(), userID)
		require.NoError(t, space.Data.Validate())

		module := dal4contactus.NewContactusSpaceEntry(spaceID)
		brief := &briefs4contactus.ContactBrief{
			Type:  briefs4contactus.ContactTypePerson,
			Names: &person.NameFields{FirstName: "Test"},
		}
		brief.CountryID = with.UnknownCountryID
		brief.UserID = userID
		module.Data.AddContact("contact_missing", brief)
		module.Data.UserIDs = []string{userID}
		require.NoError(t, module.Data.Validate())

		require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.InsertMulti(ctx, []record.Record{space.Record, module.Record})
		}))

		facadeCtx := facade.NewContextWithUserID(facade.WithSneatDB(context.Background(), db), userID)
		_ = db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_, err := contributor.CollectUserContactCountryUpdates(facadeCtx, tx, spaceID, userID, "US")
			require.Error(t, err)
			return nil
		})
	})

	t.Run("apply_update_error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		facadeCtx := facade.NewContextWithUserID(facade.WithSneatDB(ctx, db), userID)
		_ = db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			key := dal4contactus.NewContactKey(spaceID, "contact1")
			updates := []facade4userus.ContactusCountryPendingUpdate{
				{
					Key:     key,
					Updates: []update.Update{update.ByFieldName("countryID", "US")},
				},
			}
			err := contributor.ApplyUserContactCountryUpdates(facadeCtx, tx, updates)
			require.Error(t, err)
			require.Contains(t, err.Error(), "failed to update record")
			return nil
		})
	})
}
