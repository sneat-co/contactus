package facade4contactus

import (
	"testing"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// TestContactIDCharsetExcludesDots documents why converting
// updateContactBriefField from
//
//	update.ByFieldName(fmt.Sprintf("contacts.%s.%s", request.ContactID, field), value)
//
// to the explicit
//
//	update.ByFieldPath([]string{"contacts", request.ContactID, field}, value)
//
// is a hardening change rather than a fix for a reachable bug.
// update.ByFieldName SPLITS its argument on "." to build a nested field path
// whenever it contains one (github.com/dal-go/record/update: `if
// strings.Contains(fieldName, ".") { ... strings.Split(fieldName, ".") ...
// }`), which would misroute a dotted ID's write. But every contact key
// construction in this repo -- dal4contactus.NewContactKey, used to load or
// write the contact both here and everywhere else a contact is looked up --
// panics unless the ID is alphanumeric-or-underscore, before any brief
// field-path write is attempted. A dotted contact ID can therefore never
// reach updateContactBriefField in the first place: this test pins that
// invariant so the ByFieldPath conversion stays understood as defense in
// depth (matching the pattern already used in
// sneat-core-modules/invitus/facade4invitus/claim_personal_invite.go's own
// update.ByFieldPath([]string{"contacts", contactID, "userID"}, uid) calls),
// not as the fix for an exploitable corruption.
func TestContactIDCharsetExcludesDots(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewContactKey(testSpaceID, \"a.b\") did not panic; a dotted contact ID would now reach brief field-path writes unguarded")
		}
	}()
	dal4contactus.NewContactKey(testSpaceID, "a.b")
}

// TestUpdateContact_PreservesExtensionOwnedBriefFieldOnExistingBrief is a
// confirmatory (not regression) test: it proves that updating a field on a
// contact whose brief already exists never touches sibling brief data an
// extension owns, because updateContactBriefField already writes only the
// single leaf field being changed (contacts.<id>.<field>), never replacing
// the whole contacts.<id> value the way the create_contact.go and
// set_contact_status.go bugs did. It is expected to pass both before and
// after this change; it exists so the "narrower, per-contact" class of bug
// named in the audit is verified, not merely assumed, for this file.
func TestUpdateContact_PreservesExtensionOwnedBriefFieldOnExistingBrief(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "A")
	writeExtensionOwnedBriefField(t, db, "A", map[string]any{"flag": true})

	_, _, _, err := UpdateContact(userCtx(ctx, testUserID), dto4contactus.UpdateContactRequest{
		ContactRequest: dto4contactus.ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			ContactID:    "A",
		},
		Gender: dbmodels.GenderTypeOther,
	})
	if err != nil {
		t.Fatalf("UpdateContact() error: %v", err)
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
		t.Fatalf("contact A's extension-owned brief field (contacts.A.ext) was erased by an ordinary field update; contacts.A = %#v", aRaw)
	}
	if got := aRaw["gender"]; got != string(dbmodels.GenderTypeOther) {
		t.Errorf("contacts[\"A\"].gender = %v, want %q", got, dbmodels.GenderTypeOther)
	}
}
