package facade4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
)

func readContactsModule(t *testing.T, db dal.DB) dal4contactus.ContactusSpaceEntry {
	t.Helper()
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(context.Background(), module.Record))
	return module
}

// TestCreateContact_AuthorityEventInsertFailureRollsBack proves that the
// contact, its brief and its immutable authority event commit atomically: a
// producer insert failure must leave no contact behind.
func TestCreateContact_AuthorityEventInsertFailureRollsBack(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	helperSeedMember(t, db, testUserID, "member1")
	before := len(readContactsModule(t, db).Data.Contacts)

	failure := errors.New("authority event insert failed")
	failing := &failingAuthorityEventDB{DB: db, failure: failure}
	request := dto4contactus.CreateContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		Status:       dbmodels.StatusActive,
		Type:         briefs4contactus.ContactTypeCompany,
		Company:      &dto4contactus.CreateCompanyRequest{Title: "Rollback Co", CountryID: "US"},
	}

	_, err := CreateContact(userCtx(facade.WithSneatDB(ctx, failing), testUserID), false, request)
	require.ErrorIs(t, err, failure)
	require.NotNil(t, failing.event, "the failure must come from the authority event insert")
	require.Len(t, readContactsModule(t, db).Data.Contacts, before, "failed creation must roll back the space brief")
}

// TestDeleteContact_AuthorityEventInsertFailureRollsBack proves that a delete
// does not persist its contact mutation without the immutable event that
// records the transition.
func TestDeleteContact_AuthorityEventInsertFailureRollsBack(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "delete_event_fail")

	failure := errors.New("authority event insert failed")
	failing := &failingAuthorityEventDB{DB: db, failure: failure}
	request := dto4contactus.ContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		ContactID:    "delete_event_fail",
	}

	err := DeleteContact(userCtx(facade.WithSneatDB(ctx, failing), testUserID), request)
	require.ErrorIs(t, err, failure)
	require.NotNil(t, failing.event, "the failure must come from the authority event insert")
	require.Equal(t, dbmodels.StatusActive, readContactStatus(t, db, "delete_event_fail"))
	require.True(t, readContactsModule(t, db).Data.HasContact("delete_event_fail"))
}

// TestSetContactsStatus_AuthorityEventInsertFailureRollsBack proves status
// transitions are equally atomic with their authority evidence.
func TestSetContactsStatus_AuthorityEventInsertFailureRollsBack(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "status_event_fail")

	failure := errors.New("authority event insert failed")
	failing := &failingAuthorityEventDB{DB: db, failure: failure}
	request := dto4contactus.SetContactsStatusRequest{
		ContactsRequest: dto4contactus.ContactsRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			ContactIDs:   []string{"status_event_fail"},
		},
		Status: dbmodels.StatusArchived,
	}

	err := SetContactsStatus(userCtx(facade.WithSneatDB(ctx, failing), testUserID), request)
	require.ErrorIs(t, err, failure)
	require.NotNil(t, failing.event, "the failure must come from the authority event insert")
	require.Equal(t, dbmodels.StatusActive, readContactStatus(t, db, "status_event_fail"))
	require.True(t, readContactsModule(t, db).Data.HasContact("status_event_fail"))
}
