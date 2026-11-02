package facade4contactus

import (
	"context"
	"testing"
	"time"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/strongoapp/person"
)

// TestCreateContact_SpouseRelationWithParentContactID is the regression test
// for a read-after-write ordering bug in CreateContactTx: when a request
// carries both (a) a Related item marking the new contact as a Spouse/Child
// of a contact whose AgeGroup is unknown — which promotes that contact's
// AgeGroup to adult with a tx.Update — and (b) a non-empty ParentContactID —
// which reads the parent contact with tx.Get — the parent-contact read used
// to run AFTER the AgeGroup-promotion write. Firestore always rejects a read
// that happens after a write in the same transaction.
//
// This combination is not something any shipped frontend flow currently
// constructs, but it is reachable in production regardless: the public HTTP
// endpoint (httpPostCreateContact) JSON-decodes the request body directly
// into CreateContactRequest, and neither CreateContactRequest.Validate() nor
// CreateContactTx rules the combination out. Any authenticated caller of that
// endpoint can trigger it today.
func TestCreateContact_SpouseRelationWithParentContactID(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)

	// The creating user's own contact, with an unknown AgeGroup: this is the
	// exact condition ("", AgeGroupUnknown) that reaches the AgeGroup-promotion
	// write when the new contact is related as Spouse/Child.
	selfContact := dal4contactus.NewContactEntry(testSpaceID, "self1")
	selfContact.Data.Type = briefs4contactus.ContactTypePerson
	selfContact.Data.Status = dbmodels.StatusActive
	selfContact.Data.Gender = dbmodels.GenderTypeOther
	selfContact.Data.AgeGroup = dbmodels.AgeGroupUnknown
	selfContact.Data.Names = &person.NameFields{FirstName: "Self"}
	selfContact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	selfContact.Data.UserID = testUserID
	selfContact.Data.Roles = []string{const4contactus.SpaceMemberRoleMember}
	selfContact.Data.CreatedAt = time.Now()
	selfContact.Data.CreatedBy = testUserID
	if err := selfContact.Data.Validate(); err != nil {
		t.Fatalf("seed self contact invalid: %v", err)
	}
	insertContactAndBrief(t, db, selfContact, &selfContact.Data.ContactBrief)

	// The parent contact referenced by ParentContactID: must already exist so
	// CreateContactTx's tx.Get(parent.Record) succeeds.
	parentContact := dal4contactus.NewContactEntry(testSpaceID, "parent1")
	parentContact.Data.Type = briefs4contactus.ContactTypePerson
	parentContact.Data.Status = dbmodels.StatusActive
	parentContact.Data.Gender = dbmodels.GenderTypeOther
	parentContact.Data.AgeGroup = dbmodels.AgeGroupAdult
	parentContact.Data.Names = &person.NameFields{FirstName: "Parent"}
	parentContact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	parentContact.Data.CreatedAt = time.Now()
	parentContact.Data.CreatedBy = testUserID
	// updateParentContact's SetContactBrief writes into this map without a
	// nil-check (github.com/sneat-co/sneat-ext-contracts/contactus v0.12.3,
	// briefs4contactus/with_contacts.go:110) — a pre-existing bug in that
	// published dependency, out of this repo's scope to fix. An empty map
	// does not survive the record's `omitempty` round-trip through storage
	// (it comes back nil), so seed one placeholder entry to keep the map
	// non-nil after tx.Get re-loads it — purely so this test can isolate and
	// prove the read-after-write fix in CreateContactTx without tripping over
	// that unrelated crash.
	parentContact.Data.ContactIDs = []string{"*", "placeholder"}
	parentContact.Data.Contacts = map[string]*briefs4contactus.ContactBrief{
		"placeholder": {
			Type:  briefs4contactus.ContactTypePerson,
			Names: &person.NameFields{FirstName: "Placeholder"},
		},
	}
	if err := parentContact.Data.Validate(); err != nil {
		t.Fatalf("seed parent contact invalid: %v", err)
	}
	insertContactAndBrief(t, db, parentContact, &parentContact.Data.ContactBrief)

	request := dto4contactus.CreateContactRequest{
		SpaceRequest:    dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		Status:          dbmodels.StatusActive,
		Type:            briefs4contactus.ContactTypePerson,
		ParentContactID: "parent1",
		Person: &dto4contactus.CreatePersonRequest{
			ContactBase: briefs4contactus.ContactBase{
				MembershipGeneration: "client_forged_membership", BindingGeneration: "client_forged_binding",
				Status: dbmodels.StatusActive,
				ContactBrief: briefs4contactus.ContactBrief{
					Type:     briefs4contactus.ContactTypePerson,
					Gender:   dbmodels.GenderTypeOther,
					AgeGroup: dbmodels.AgeGroupUnknown,
					Names:    &person.NameFields{FirstName: "New", LastName: "Baby"},
				},
			},
		},
		WithRelated: dbo4linkage.WithRelated{
			Related: dbo4linkage.RelatedModules{
				string(const4contactus.ExtensionID): dbo4linkage.RelatedCollections{
					const4contactus.ContactsCollection: dbo4linkage.RelatedItems{
						"self1": &dbo4linkage.RelatedItem{
							RolesOfItem: dbo4linkage.RelationshipRoles{
								dbmodels.RelationshipChild: &dbo4linkage.RelationshipRole{},
							},
						},
					},
				},
			},
		},
	}

	contact, err := CreateContact(userCtx(ctx, testUserID), false, request)
	if err != nil {
		t.Fatalf("CreateContact() error: %v", err)
	}
	if len(contact.Data.MembershipGeneration) != 32 || len(contact.Data.BindingGeneration) != 32 || contact.Data.MembershipGeneration == "client_forged_membership" || contact.Data.BindingGeneration == "client_forged_binding" {
		t.Fatal("create accepted client epochs instead of generating authority")
	}
	if contact.ID == "" {
		t.Fatalf("CreateContact() returned empty contact ID")
	}

	self := dal4contactus.NewContactEntry(testSpaceID, "self1")
	if err := db.Get(context.Background(), self.Record); err != nil {
		t.Fatalf("failed to re-read self contact: %v", err)
	}
	if self.Data.AgeGroup != dbmodels.AgeGroupAdult {
		t.Errorf("self contact AgeGroup = %q, want %q", self.Data.AgeGroup, dbmodels.AgeGroupAdult)
	}
}

func TestCreateCompanyWithoutPersonPersistsIdentityAndCountry(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	self := dal4contactus.NewContactEntry(testSpaceID, "selfcompanytest")
	self.Data.Type = briefs4contactus.ContactTypePerson
	self.Data.Status = dbmodels.StatusActive
	self.Data.Gender = dbmodels.GenderTypeOther
	self.Data.AgeGroup = dbmodels.AgeGroupAdult
	self.Data.Names = &person.NameFields{FirstName: "Owner"}
	self.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	self.Data.UserID = testUserID
	self.Data.Roles = []string{const4contactus.SpaceMemberRoleMember}
	self.Data.CreatedAt, self.Data.CreatedBy = time.Now(), testUserID
	insertContactAndBrief(t, db, self, &self.Data.ContactBrief)
	request := dto4contactus.CreateContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		Status:       dbmodels.StatusActive,
		Type:         briefs4contactus.ContactTypeCompany,
		Company:      &dto4contactus.CreateCompanyRequest{Title: "Electric Ireland", CountryID: "IE"},
	}
	contact, err := CreateContact(userCtx(ctx, testUserID), false, request)
	if err != nil {
		t.Fatalf("CreateContact(company): %v", err)
	}
	if contact.ID == "" {
		t.Fatal("company ID was not generated")
	}
	stored := dal4contactus.NewContactEntry(testSpaceID, contact.ID)
	if err := db.Get(context.Background(), stored.Record); err != nil {
		t.Fatal(err)
	}
	if stored.Data.Type != briefs4contactus.ContactTypeCompany || stored.Data.Title != "Electric Ireland" || stored.Data.ShortTitle != "Electric Ireland" || stored.Data.CountryID != "IE" || stored.Data.Names != nil {
		t.Fatalf("company fields were not preserved: %#v", stored.Data.ContactBrief)
	}
}
