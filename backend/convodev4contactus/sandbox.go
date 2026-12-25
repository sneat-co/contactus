// Package convodev4contactus seeds a DB with a family space and its member
// contacts, for development sandboxes and tests of the conversational runtime.
//
// It lives in the Contactus backend because the member contacts it seeds are
// Contactus records. It only writes to the DB it is given: choosing that DB and
// resolving it through facade.GetSneatDB is up to the caller.
// sneat-cli imports it for its `sneat convo` sandbox; server code must not.
package convodev4contactus

import (
	"context"
	"fmt"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/strongoapp/person"
)

// SeedSpace inserts an active family space with the given member users,
// including their member contact briefs in the contactus space module —
// the shape contactus facades expect for membership checks.
func SeedSpace(db dal.DB, spaceID coretypes.SpaceID, userIDs ...string) error {
	now := time.Now()
	space := dbo4spaceus.NewSpaceEntry(spaceID)
	space.Data.Type = coretypes.SpaceTypeFamily
	space.Data.Title = "Sandbox family space"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = "sandbox"
	space.Data.IncreaseVersion(now, "sandbox")
	space.Data.UserIDs = userIDs
	if err := space.Data.Validate(); err != nil {
		return fmt.Errorf("sandbox space is invalid: %w", err)
	}

	contactusModule := new(dbo4contactus.ContactusSpaceDbo)
	records := []record.Record{space.Record}
	for i, userID := range userIDs {
		contactID := fmt.Sprintf("member%d", i+1)
		brief := &briefs4contactus.ContactBrief{
			Type:     briefs4contactus.ContactTypePerson,
			Gender:   dbmodels.GenderUnknown,
			AgeGroup: dbmodels.AgeGroupUnknown,
			Names:    &person.NameFields{FirstName: fmt.Sprintf("Member%d", i+1)},
		}
		brief.UserID = userID
		brief.Roles = []string{const4contactus.SpaceMemberRoleMember}
		contactusModule.AddContact(contactID, brief)
		contactDbo := &dbo4contactus.ContactDbo{
			ContactBase: briefs4contactus.ContactBase{
				ContactBrief: *brief,
				Status:       dbmodels.StatusActive,
			},
		}
		// CreatedAt/CreatedBy are required by the embedded with.CreatedFields,
		// exactly as they are on the space record above. Omitting them made
		// every seeded member contact invalid, which went unnoticed only
		// because dalgo did not run BeforeSave validation on writes before
		// v0.64.
		contactDbo.CreatedAt = now
		contactDbo.CreatedBy = "sandbox"
		// A record with no related items must still carry the explicit
		// "no relations" sentinel; an empty relatedIDs is invalid rather than
		// merely absent.
		contactDbo.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		// Validate every record we insert, not just the space above. Without
		// this the seam is only as strict as whatever DALgo happens to check
		// on write, which is what let the missing CreatedAt/CreatedBy sit here
		// unnoticed until v0.64 started enforcing it.
		if err := contactDbo.Validate(); err != nil {
			return fmt.Errorf("sandbox contact %s is invalid: %w", contactID, err)
		}
		contact := dal4contactus.NewContactEntryWithData(spaceID, contactID, contactDbo)
		records = append(records, contact.Record)
	}
	contactusModuleRecord := record.NewRecordWithData(
		dbo4spaceus.NewSpaceModuleKey(spaceID, const4contactus.ExtensionID),
		contactusModule,
	)
	records = append(records, contactusModuleRecord)

	return db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.InsertMulti(ctx, records)
	})
}
