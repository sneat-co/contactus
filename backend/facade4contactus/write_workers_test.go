package facade4contactus

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/strongo/strongoapp/person"
)

const (
	testUserID                    = "user1"
	testSpaceID coretypes.SpaceID = "space1"
)

// userCtx returns a ContextWithUser for the given user.
func userCtx(ctx context.Context, userID string) facade.ContextWithUser {
	return facade.NewContextWithUserID(ctx, userID)
}

// newTestDBWithSpace builds an in-memory dalgo DB seeded with one active family
// Space (members = userIDs) and wires facade.GetSneatDB to it.
func newTestDBWithSpace(t *testing.T, userIDs ...string) (context.Context, dal.DB) {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()

	now := time.Now()
	space := dbo4spaceus.NewSpaceEntry(testSpaceID)
	space.Data.Type = coretypes.SpaceTypeFamily
	space.Data.Title = "Test family space"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = "seed"
	space.Data.IncreaseVersion(now, "seed")
	space.Data.UserIDs = userIDs
	if err := space.Data.Validate(); err != nil {
		t.Fatalf("seed space invalid: %v", err)
	}
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, space.Record)
	}); err != nil {
		t.Fatalf("failed to seed space: %v", err)
	}
	return facade.WithSneatDB(context.Background(), db), db
}

// seedActiveContact inserts an active contact record and adds it to the
// contactus space-module brief (the Contacts map), the way create_contact does.
func seedActiveContact(t *testing.T, db dal.DB, contactID string) {
	t.Helper()

	brief := &briefs4contactus.ContactBrief{
		Type:   briefs4contactus.ContactTypePerson,
		Gender: dbmodels.GenderTypeOther,
		Names:  &person.NameFields{FirstName: "Test"},
	}

	now := time.Now()
	contact := dal4contactus.NewContactEntry(testSpaceID, contactID)
	contact.Data.Type = briefs4contactus.ContactTypePerson
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.Gender = dbmodels.GenderTypeOther
	contact.Data.AgeGroup = dbmodels.AgeGroupUnknown
	contact.Data.Names = &person.NameFields{FirstName: "Test"}
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.CreatedAt = now
	contact.Data.CreatedBy = "seed"
	if err := contact.Data.Validate(); err != nil {
		t.Fatalf("seed contact invalid: %v", err)
	}

	moduleData := new(dbo4contactus.ContactusSpaceDbo)
	moduleData.AddContact(contactID, brief)
	moduleKey := dbo4spaceus.NewSpaceModuleKey(testSpaceID, const4contactus.ExtensionID)

	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Insert(ctx, contact.Record); err != nil {
			return err
		}
		return tx.Insert(ctx, record.NewRecordWithData(moduleKey, moduleData))
	}); err != nil {
		t.Fatalf("failed to seed contact: %v", err)
	}
}

// readContactStatus reads a contact's stored status straight from the DB.
func readContactStatus(t *testing.T, db dal.DB, contactID string) string {
	t.Helper()
	c := dal4contactus.NewContactEntry(testSpaceID, contactID)
	if err := db.Get(context.Background(), c.Record); err != nil {
		t.Fatalf("failed to read contact %q: %v", contactID, err)
	}
	return c.Data.Status
}

// Note on brief-map coverage: both workers drop the contact from the space
// module brief via a RemoveContact update, which is an update.ByFieldPath(...,
// DeleteField). The in-memory adapter (dalgo2memory) only applies field-NAME
// updates and ignores field-PATH / DeleteField ones, so the brief-map removal
// cannot be asserted here — it is covered by the live Firestore round-trip.
// These tests still regress both production bugs: before the fixes DeleteContact
// returned the "space module record should be marked as changed" error and
// SetContactsStatus panicked ("check if record exists before it was retrieved"),
// so reaching the status assertions at all is the regression guard.

// TestDeleteContact verifies delete completes without the space-module guard
// error and marks the contact deleted. It regresses the missing MarkAsChanged()
// that made applySpaceModuleUpdates reject the update.
func TestDeleteContact(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "c1")

	err := DeleteContact(userCtx(ctx, testUserID), dto4contactus.ContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		ContactID:    "c1",
	})
	if err != nil {
		t.Fatalf("DeleteContact() error: %v", err)
	}
	if status := readContactStatus(t, db, "c1"); status != dbmodels.StatusDeleted {
		t.Errorf("contact status = %q, want %q", status, dbmodels.StatusDeleted)
	}
}

// TestSetContactsStatus_Archived verifies status changes complete without a
// panic and are persisted. It regresses the panic from calling
// SpaceModuleEntry.Record.Exists() before the module record was retrieved.
func TestSetContactsStatus_Archived(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "c1")

	err := SetContactsStatus(userCtx(ctx, testUserID), dto4contactus.SetContactsStatusRequest{
		ContactsRequest: dto4contactus.ContactsRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			ContactIDs:   []string{"c1"},
		},
		Status: dbmodels.StatusArchived,
	})
	if err != nil {
		t.Fatalf("SetContactsStatus() error: %v", err)
	}
	if status := readContactStatus(t, db, "c1"); status != dbmodels.StatusArchived {
		t.Errorf("contact status = %q, want %q", status, dbmodels.StatusArchived)
	}
}
