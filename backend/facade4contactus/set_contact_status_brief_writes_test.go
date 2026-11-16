package facade4contactus

import (
	"testing"

	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// TestSetContactsStatus_ActiveNoOpPreservesExtensionOwnedBriefField is the
// regression test for the "per-contact, narrower" sibling of the create_contact
// whole-map rebuild bug: applyContactsStatusChange's StatusActive case called
// AddContact for every requested contact ID unconditionally, even when that
// contact's brief already existed (e.g. setting Active on a contact that was
// already Active -- a request with no real status change to make). AddContact
// replaces the WHOLE contacts.<id> value with the freshly read
// briefs4contactus.ContactBrief, which -- like the map read in create_contact
// -- does not carry any field an extension wrote into that SAME contact's
// brief by field path (it isn't modeled on ContactBrief), so that field was
// erased by a request that, from the caller's perspective, changed nothing.
//
// The fix only calls AddContact when the brief does not already exist (i.e.
// only to recreate an entry a prior Archived/Deleted transition had removed
// via RemoveContact): if HasContact reports the key already present, nothing
// needs adding and the whole-value overwrite is skipped.
func TestSetContactsStatus_ActiveNoOpPreservesExtensionOwnedBriefField(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "A")
	writeExtensionOwnedBriefField(t, db, "A", map[string]any{"flag": true})

	err := SetContactsStatus(userCtx(ctx, testUserID), dto4contactus.SetContactsStatusRequest{
		ContactsRequest: dto4contactus.ContactsRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			ContactIDs:   []string{"A"},
		},
		Status: dbmodels.StatusActive,
	})
	if err != nil {
		t.Fatalf("SetContactsStatus() error: %v", err)
	}

	raw := readRawContactusSpaceModule(t, db)
	contactsRaw, ok := raw["contacts"].(map[string]any)
	if !ok {
		t.Fatalf("raw module record has no usable \"contacts\" map: %#v", raw["contacts"])
	}
	aRaw, ok := contactsRaw["A"].(map[string]any)
	if !ok {
		t.Fatalf("contacts[\"A\"] is missing or not an object: %#v", contactsRaw["A"])
	}
	if _, ok := aRaw["ext"]; !ok {
		t.Fatalf("contact A's extension-owned brief field (contacts.A.ext) was erased by a no-op SetContactsStatus(Active) call; contacts.A = %#v", aRaw)
	}
}

// TestSetContactsStatus_ArchiveRemovesBriefEntry asserts the removal half of
// the brief bookkeeping, which the note in write_workers_test.go used to claim
// could not be asserted against the in-memory adapter.
//
// It can: dalgo2memory applies field-PATH updates and the DeleteField sentinel,
// so archiving must delete the contacts.<id> KEY outright -- not leave a
// `contacts.<id>: {}` husk behind -- and must not touch any sibling entry.
func TestSetContactsStatus_ArchiveRemovesBriefEntry(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "A")
	seedActiveContact(t, db, "B")
	writeExtensionOwnedBriefField(t, db, "A", map[string]any{"flag": true})

	if err := SetContactsStatus(userCtx(ctx, testUserID), dto4contactus.SetContactsStatusRequest{
		ContactsRequest: dto4contactus.ContactsRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			ContactIDs:   []string{"A"},
		},
		Status: dbmodels.StatusArchived,
	}); err != nil {
		t.Fatalf("SetContactsStatus(Archived) error: %v", err)
	}

	raw := readRawContactusSpaceModule(t, db)
	contactsRaw, ok := raw["contacts"].(map[string]any)
	if !ok {
		t.Fatalf("raw module record has no usable \"contacts\" map: %#v", raw["contacts"])
	}
	if v, ok := contactsRaw["A"]; ok {
		t.Fatalf("contacts[\"A\"] survived archiving; want the key removed entirely, got %#v", v)
	}
	if _, ok := contactsRaw["B"]; !ok {
		t.Fatalf("archiving contact A removed the unrelated contact B's brief: %#v", contactsRaw)
	}
}

// TestSetContactsStatus_ReactivateAfterArchiveRestoresBrief proves the
// legitimate case the StatusActive branch exists for still works after the
// fix: reactivating a contact whose brief was removed by an earlier
// Archived/Deleted transition must recreate its contacts.<id> entry.
func TestSetContactsStatus_ReactivateAfterArchiveRestoresBrief(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "A")
	// Reactivating reverses an ended membership: a membership manager's job
	// (invariant 2 of user_binding.go).
	seedBriefBoundTo(t, db, testUserID, "managerc", const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner)

	req := func(status string) dto4contactus.SetContactsStatusRequest {
		return dto4contactus.SetContactsStatusRequest{
			ContactsRequest: dto4contactus.ContactsRequest{
				SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
				ContactIDs:   []string{"A"},
			},
			Status: status,
		}
	}

	if err := SetContactsStatus(userCtx(ctx, testUserID), req(dbmodels.StatusArchived)); err != nil {
		t.Fatalf("SetContactsStatus(Archived) error: %v", err)
	}
	if err := SetContactsStatus(userCtx(ctx, testUserID), req(dbmodels.StatusActive)); err != nil {
		t.Fatalf("SetContactsStatus(Active) error: %v", err)
	}

	raw := readRawContactusSpaceModule(t, db)
	contactsRaw, ok := raw["contacts"].(map[string]any)
	if !ok {
		t.Fatalf("raw module record has no usable \"contacts\" map: %#v", raw["contacts"])
	}
	if _, ok := contactsRaw["A"]; !ok {
		t.Fatalf("contacts[\"A\"] was not restored after reactivation: %#v", contactsRaw)
	}
}
