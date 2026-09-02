package facade4contactus

import (
	"context"
	"sync"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/strongoapp/person"
)

// writeExtensionOwnedBriefField simulates what an extension module does
// today: it writes a field the contactus Go types (ContactBrief,
// ContactusSpaceDbo) do not model at all, directly into a contact's brief
// sub-document via a raw dalgo field-path update -- bypassing
// dbo4contactus.ContactusSpaceDbo entirely, the same way a real extension
// would through its own package. This never goes through AddContact/
// SetContactBrief, so it proves the field is invisible to contactus's own
// in-memory Data.Contacts map yet still physically present in storage.
func writeExtensionOwnedBriefField(t *testing.T, db dal.DB, contactID string, value any) {
	t.Helper()
	moduleKey := dbo4spaceus.NewSpaceModuleKey(testSpaceID, const4contactus.ExtensionID)
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, moduleKey, []update.Update{
			update.ByFieldPath([]string{"contacts", contactID, "ext", "someExtensionModule"}, value),
		})
	}); err != nil {
		t.Fatalf("failed to seed extension-owned brief field for contact %q: %v", contactID, err)
	}
}

// readRawContactusSpaceModule reads the contactus space-module record as a
// generic map, so the test can see fields no registered Go type in this repo
// knows about (like the "ext" field writeExtensionOwnedBriefField plants) --
// decoding into *dbo4contactus.ContactusSpaceDbo would silently drop them,
// hiding exactly the loss this test exists to catch.
func readRawContactusSpaceModule(t *testing.T, db dal.DB) map[string]any {
	t.Helper()
	moduleKey := dbo4spaceus.NewSpaceModuleKey(testSpaceID, const4contactus.ExtensionID)
	var raw map[string]any
	rec := record.NewRecordWithData(moduleKey, &raw)
	if err := db.Get(context.Background(), rec); err != nil {
		t.Fatalf("failed to read raw contactus space module record: %v", err)
	}
	return raw
}

func newContactRequest(names *person.NameFields) dto4contactus.CreateContactRequest {
	return dto4contactus.CreateContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		Status:       dbmodels.StatusActive,
		Type:         briefs4contactus.ContactTypePerson,
		Person: &dto4contactus.CreatePersonRequest{
			ContactBase: briefs4contactus.ContactBase{
				Status: dbmodels.StatusActive,
				ContactBrief: briefs4contactus.ContactBrief{
					Type:     briefs4contactus.ContactTypePerson,
					Gender:   dbmodels.GenderTypeOther,
					AgeGroup: dbmodels.AgeGroupUnknown,
					Names:    names,
				},
			},
		},
	}
}

// TestCreateContact_PreservesOtherContactsExtensionOwnedBriefFields is the
// regression test for the reported data-loss defect: CreateContactTx used to
// rebuild the space-level contactus module document's WHOLE `contacts` map
// from its in-memory copy on every contact creation (create_contact.go, the
// update.ByFieldName(const4contactus.ContactsField, ...Contacts) write). Any
// field an extension had written into ANOTHER contact's brief by field path
// -- invisible to dbo4contactus.ContactusSpaceDbo, since it is not a modeled
// Go field and is therefore silently dropped when the module record is
// decoded into that struct -- was erased for that contact (and, by the same
// mechanism, for EVERY existing contact in the space) the instant a new
// contact was created.
//
// The fix scopes the DB write to only the new contact's own key
// (`contacts.<newID>`), never the whole map, so an untouched sibling key's
// storage is never even read back through the lossy Go struct, let alone
// rewritten.
func TestCreateContact_PreservesOtherContactsExtensionOwnedBriefFields(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "A")

	// Simulate an extension writing into contact A's brief, by field path,
	// before the contact-creation request below runs.
	writeExtensionOwnedBriefField(t, db, "A", map[string]any{"flag": true})

	request := newContactRequest(&person.NameFields{FirstName: "New", LastName: "Contact"})

	// userCanBeNonSpaceMember=true: this test seeds only contact A (not a
	// contact for testUserID), and the membership check itself is orthogonal
	// to the brief field-path write this test exercises.
	contact, err := CreateContact(userCtx(ctx, testUserID), true, request)
	if err != nil {
		t.Fatalf("CreateContact() error: %v", err)
	}
	if contact.ID == "" {
		t.Fatalf("CreateContact() returned empty contact ID")
	}

	raw := readRawContactusSpaceModule(t, db)
	contactsRaw, ok := raw["contacts"].(map[string]any)
	if !ok {
		t.Fatalf("raw module record has no usable \"contacts\" map: %#v", raw["contacts"])
	}

	aRaw, ok := contactsRaw["A"].(map[string]any)
	if !ok {
		t.Fatalf("contact A's brief is missing from the space module record after creating contact %q: %#v", contact.ID, contactsRaw["A"])
	}
	if _, ok := aRaw["ext"]; !ok {
		t.Fatalf("contact A's extension-owned brief field (contacts.A.ext) was erased by creating contact %q; contacts.A = %#v", contact.ID, aRaw)
	}

	if _, ok := contactsRaw[contact.ID]; !ok {
		t.Fatalf("new contact %q's own brief is missing from the space module record: %#v", contact.ID, contactsRaw)
	}
}

// TestCreateContact_ConcurrentBriefUpdateNotClobbered proves the read inside
// CreateContactTx is genuinely transactional and that a real, concurrently
// committed write to another contact's brief -- landing strictly between
// CreateContactTx's read of the space module record and its own write -- is
// never reverted. It drives the exact interleaving using dalgo2memory's
// WithOptimisticConcurrency machinery (see dal-go/dalgo's
// TestOptimisticConcurrencyReadWriteConflict for the same pattern): a
// goroutine runs the real dal4spaceus.CreateSpaceItem/CreateContactTx worker,
// pausing right after params.GetRecords (its transactional read) and before
// any write, while this goroutine commits a fully separate, already-finished
// transaction that plants an extension-owned field on contact A's brief.
func TestCreateContact_ConcurrentBriefUpdateNotClobbered(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "A")

	readDone := make(chan struct{})
	var closeOnce sync.Once
	proceed := make(chan struct{})
	resultCh := make(chan error, 1)
	var created dal4contactus.ContactEntry

	request := newContactRequest(&person.NameFields{FirstName: "New", LastName: "Contact"})

	worker := func(workerCtx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4spaceus.ModuleSpaceWorkerParams[*dbo4contactus.ContactusSpaceDbo]) (err error) {
		if err = params.GetRecords(workerCtx, tx); err != nil {
			return err
		}
		closeOnce.Do(func() { close(readDone) })
		<-proceed
		created, err = CreateContactTx(workerCtx, tx, true, request, params)
		return err
	}

	go func() {
		resultCh <- dal4spaceus.CreateSpaceItem(
			userCtx(ctx, testUserID), request.SpaceRequest, const4contactus.ExtensionID,
			new(dbo4contactus.ContactusSpaceDbo), worker)
	}()

	<-readDone // the create-contact transaction has read the module record and is paused, holding no lock

	// A fully separate, already-committed transaction plants an
	// extension-owned field on contact A's brief while the create-contact
	// transaction above is paused between its read and its write.
	writeExtensionOwnedBriefField(t, db, "A", map[string]any{"flag": true})

	close(proceed)
	if err := <-resultCh; err != nil {
		t.Fatalf("CreateSpaceItem() error: %v", err)
	}
	if created.ID == "" {
		t.Fatalf("CreateContactTx returned empty contact ID")
	}

	raw := readRawContactusSpaceModule(t, db)
	contactsRaw, ok := raw["contacts"].(map[string]any)
	if !ok {
		t.Fatalf("raw module record has no usable \"contacts\" map: %#v", raw["contacts"])
	}
	aRaw, ok := contactsRaw["A"].(map[string]any)
	if !ok {
		t.Fatalf("contact A's brief is missing after the concurrent create: %#v", contactsRaw["A"])
	}
	if _, ok := aRaw["ext"]; !ok {
		t.Fatalf("concurrent write to contact A's brief was clobbered by contact creation; contacts.A = %#v", aRaw)
	}
	if _, ok := contactsRaw[created.ID]; !ok {
		t.Fatalf("new contact %q's own brief is missing from the space module record: %#v", created.ID, contactsRaw)
	}
}
