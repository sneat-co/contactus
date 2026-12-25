package convodev4contactus

import (
	"testing"

	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

// TestSeedSpaceWritesValidRecords pins that every record SeedSpace inserts
// satisfies its own Validate().
//
// This is the check that was missing. The seeded member contacts never set
// CreatedAt/CreatedBy — required by the embedded with.CreatedFields — so they
// had always been invalid. It stayed invisible because DALgo did not run
// BeforeSave validation on any write path before v0.64: the validator existed
// but was never called, so an invalid record inserted cleanly.
//
// Upgrading DALgo to v0.64 turned that validation on, and the latent bug
// surfaced downstream as a red sneat-cli build rather than as a failure here.
// Asserting it at the seam that produces the records keeps the next such bug
// in this repo, where it belongs.
//
// Note this test only fails once the DALgo in use actually validates on write;
// it is written against that behaviour deliberately, so it cannot pass by
// silently skipping validation the way the old code path did.
func TestSeedSpaceWritesValidRecords(t *testing.T) {
	db := sneatcoretesting.NewInMemoryTestDB()
	const spaceID = coretypes.SpaceID("sandbox")

	if err := SeedSpace(db, spaceID, "user1", "user2"); err != nil {
		t.Fatalf("SeedSpace() inserted a record that does not validate: %v", err)
	}
}

// TestSeedSpaceWithoutMembers covers the degenerate case: a space seeded with
// no member users writes only the space and the (empty) contactus module, and
// must still validate.
func TestSeedSpaceWithoutMembers(t *testing.T) {
	db := sneatcoretesting.NewInMemoryTestDB()
	const spaceID = coretypes.SpaceID("sandboxempty")

	if err := SeedSpace(db, spaceID); err != nil {
		t.Fatalf("SeedSpace() with no members: %v", err)
	}
}

func TestSeedSpaceRejectsInvalidRecords(t *testing.T) {
	db := sneatcoretesting.NewInMemoryTestDB()

	// space.Data.Validate fails (empty userID)
	if err := SeedSpace(db, coretypes.SpaceID("badspace"), ""); err == nil {
		t.Fatal("expected error from SeedSpace with empty userID")
	}
	// contactDbo.Validate fails (non-alphanumeric userID)
	if err := SeedSpace(db, coretypes.SpaceID("badcontact"), "user@invalid!"); err == nil {
		t.Fatal("expected error from SeedSpace with non-alphanumeric userID")
	}
}
