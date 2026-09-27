package botservice4contactus

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	dalrecord "github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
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

func TestServiceRequiresUserContext(t *testing.T) {
	service := New()
	ctx := context.Background()

	if _, err := service.CreateContact(ctx, contract4contactus.CreateContactRequest{}); err == nil || !strings.Contains(err.Error(), "user context") {
		t.Fatalf("CreateContact() error = %v, want user-context error", err)
	}
	if _, err := service.ListContacts(ctx, "space1"); err == nil || !strings.Contains(err.Error(), "user context") {
		t.Fatalf("ListContacts() error = %v, want user-context error", err)
	}
	if err := service.DeleteContact(ctx, "space1", "contact1"); err == nil || !strings.Contains(err.Error(), "user context") {
		t.Fatalf("DeleteContact() error = %v, want user-context error", err)
	}
}

func TestServiceCreatesListsAndDeletes(t *testing.T) {
	ctx, db := newTestContext(t)
	service := New()

	created, err := service.CreateContact(ctx, contract4contactus.CreateContactRequest{
		SpaceID: string(testSpaceID), Name: "Jane Doe", Email: "jane@example.com", Phone: "+353871234567",
	})
	if err != nil {
		t.Fatalf("CreateContact: %v", err)
	}
	if created.ID == "" || created.Name != "Jane Doe" {
		t.Fatalf("created = %#v", created)
	}
	contacts, err := service.ListContacts(ctx, string(testSpaceID))
	if err != nil {
		t.Fatalf("ListContacts: %v", err)
	}
	if !hasContact(contacts, created) {
		t.Fatalf("ListContacts = %#v, want %#v", contacts, created)
	}
	if err := service.DeleteContact(ctx, string(testSpaceID), created.ID); err != nil {
		t.Fatalf("DeleteContact: %v", err)
	}
	stored := dal4contactus.NewContactEntry(testSpaceID, created.ID)
	if err := db.Get(context.Background(), stored.Record); err != nil {
		t.Fatalf("read deleted contact: %v", err)
	}
	if stored.Data.Status != dbmodels.StatusDeleted {
		t.Fatalf("stored contact status = %q, want %q", stored.Data.Status, dbmodels.StatusDeleted)
	}
}

func hasContact(contacts []contract4contactus.Contact, want contract4contactus.Contact) bool {
	for _, contact := range contacts {
		if contact == want {
			return true
		}
	}
	return false
}

func newTestContext(t *testing.T) (facade.ContextWithUser, dal.DB) {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()
	now := time.Now()
	space := dbo4spaceus.NewSpaceEntry(testSpaceID)
	space.Data.Type = coretypes.SpaceTypeFamily
	space.Data.Title = "Test family"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = "seed"
	space.Data.IncreaseVersion(now, "seed")
	space.Data.UserIDs = []string{testUserID}
	if err := space.Data.Validate(); err != nil {
		t.Fatalf("seed space invalid: %v", err)
	}

	creatorBrief := &briefs4contactus.ContactBrief{
		WithUserID: dbmodels.WithUserID{UserID: testUserID},
		Type:       briefs4contactus.ContactTypePerson,
		Gender:     dbmodels.GenderTypeOther,
		Names:      &person.NameFields{FirstName: "Test", LastName: "User"},
	}
	_ = creatorBrief.AddRole(const4contactus.SpaceMemberRoleMember)
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	module.Data.AddContact(testUserID, creatorBrief)
	creator := dal4contactus.NewContactEntry(testSpaceID, testUserID)
	creator.Data.ContactBrief = *creatorBrief
	creator.Data.Status = dbmodels.StatusActive
	creator.Data.AgeGroup = dbmodels.AgeGroupUnknown
	creator.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	creator.Data.CreatedAt = now
	creator.Data.CreatedBy = testUserID
	if err := creator.Data.Validate(); err != nil {
		t.Fatalf("seed creator invalid: %v", err)
	}
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Insert(ctx, space.Record); err != nil {
			return err
		}
		if err := tx.Insert(ctx, module.Record); err != nil {
			return err
		}
		return tx.Insert(ctx, creator.Record)
	}); err != nil {
		t.Fatalf("seed Contactus data: %v", err)
	}
	return facade.NewContextWithUserID(facade.WithSneatDB(context.Background(), db), testUserID), db
}

func TestConvoServiceMoreBranches(t *testing.T) {
	ctx, db := newTestContext(t)
	service := New()

	// 1. Single name (no space)
	c1, err := service.CreateContact(ctx, contract4contactus.CreateContactRequest{
		SpaceID: string(testSpaceID),
		Name:    "Alice",
	})
	if err != nil {
		t.Fatalf("CreateContact single name: %v", err)
	}
	if c1.Name != "Alice" {
		t.Fatalf("expected Alice, got %q", c1.Name)
	}

	// 2. CreateContact error (space not found)
	_, err = service.CreateContact(ctx, contract4contactus.CreateContactRequest{
		SpaceID: "nonexistent_space",
		Name:    "Bob",
	})
	if err == nil {
		t.Fatal("expected error for nonexistent space")
	}

	// 3. contactName(nil)
	if n := contactName(nil); n != "" {
		t.Fatalf("expected empty string for nil name, got %q", n)
	}

	// 4. ListContacts error (space not found)
	_, err = service.ListContacts(ctx, "nonexistent_space")
	if err == nil {
		t.Fatal("expected error for nonexistent space in ListContacts")
	}

	// 5. ListContacts with nil brief in module space
	err = db.RunReadwriteTransaction(context.Background(), func(c context.Context, tx dal.ReadwriteTransaction) error {
		type unvalidatedSpaceDbo struct {
			Contacts map[string]*briefs4contactus.ContactBrief `firestore:"contacts"`
		}
		mod := dal4contactus.NewContactusSpaceEntry(testSpaceID)
		raw := dalrecord.NewDataWithID(mod.ID, mod.Key, &unvalidatedSpaceDbo{
			Contacts: map[string]*briefs4contactus.ContactBrief{
				"null_brief": nil,
			},
		})
		return tx.Set(c, raw.Record)
	})
	if err != nil {
		t.Fatalf("insert nil brief: %v", err)
	}
	list, err := service.ListContacts(ctx, string(testSpaceID))
	if err != nil {
		t.Fatalf("ListContacts with nil brief: %v", err)
	}
	for _, c := range list {
		if c.ID == "null_brief" {
			t.Fatal("expected null_brief to be skipped")
		}
	}
}

