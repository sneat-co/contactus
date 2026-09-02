package contactusext

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
)

// TestInvitusSpaceContactsSession_AddContact_PreservesSiblingExtensionOwnedBriefField
// is the regression test for invitus_contributor.go's spaceContactsSession.AddContact:
// it used to call dbo4contactus's Data.AddContact and silently discard the
// update.Update (a field-path update scoped to just `contacts.<contactID>`)
// that call returns. facade4invitus.SpaceContactsSession.AddContact has a void
// signature (fixed by sneat-core-modules, outside this repo), so the discarded
// update could not reach the caller via a return value -- it had to be queued
// explicitly.
//
// Discarding it left params.SpaceModuleUpdates empty while the record was
// still marked changed (MarkAsChanged is called elsewhere in the same invitus
// flow, e.g. AppendSpaceModuleUserID / AppendSpaceModuleUpdates for the
// invite). dal4spaceus.applySpaceModuleUpdates falls back to a whole-record
// tx.Set whenever SpaceModuleUpdates is empty but the record has changed --
// which rebuilds the WHOLE "contacts" map from the lossy in-memory
// Data.Contacts snapshot (dbo4contactus.ContactusSpaceDbo does not model
// fields an extension writes into a brief by raw field path), erasing them
// for every existing contact in the space.
//
// This test proves the fix: adding a NEW contact ("B") via the invitus
// adapter must not disturb an unrelated contact's ("A") extension-owned brief
// field, because the write it queues is scoped to just contacts.B.
func TestInvitusSpaceContactsSession_AddContact_PreservesSiblingExtensionOwnedBriefField(t *testing.T) {
	const (
		userID                    = "invitususer"
		spaceID coretypes.SpaceID = "invitusspace"
	)
	db := sneatcoretesting.NewMemoryDB()
	now := time.Now()

	space := dbo4spaceus.NewSpaceEntry(spaceID)
	space.Data.Type = coretypes.SpaceTypeFamily
	space.Data.Title = "Invitus test space"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = userID
	space.Data.IncreaseVersion(now, userID)
	space.Data.UserIDs = []string{userID}
	require.NoError(t, space.Data.Validate())

	briefA := &briefs4contactus.ContactBrief{
		Type:     briefs4contactus.ContactTypePerson,
		Gender:   dbmodels.GenderTypeOther,
		AgeGroup: dbmodels.AgeGroupUnknown,
		Names:    &person.NameFields{FirstName: "Sibling"},
	}
	module := dal4contactus.NewContactusSpaceEntry(spaceID)
	module.Data.AddContact("A", briefA)
	require.NoError(t, module.Data.Validate())

	require.NoError(t, db.RunReadwriteTransaction(context.Background(),
		func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.InsertMulti(ctx, []record.Record{space.Record, module.Record})
		}))

	// Simulate an extension having written a field into contact A's brief by
	// raw field path -- invisible to dbo4contactus.ContactusSpaceDbo, and
	// therefore dropped whenever the module record is decoded into that
	// struct and re-serialized wholesale.
	moduleKey := dal4contactus.NewContactusSpaceKey(spaceID)
	require.NoError(t, db.RunReadwriteTransaction(context.Background(),
		func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, moduleKey, []update.Update{
				update.ByFieldPath([]string{"contacts", "A", "ext", "someExtensionModule"}, map[string]any{"flag": true}),
			})
		}))

	ctx := facade.NewContextWithUserID(facade.WithSneatDB(context.Background(), db), userID)

	briefB := &briefs4contactus.ContactBrief{
		Type:     briefs4contactus.ContactTypePerson,
		Gender:   dbmodels.GenderTypeOther,
		AgeGroup: dbmodels.AgeGroupUnknown,
		Names:    &person.NameFields{FirstName: "New"},
	}
	worker := func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, session facade4invitus.SpaceContactsSession) error {
		if err := session.GetRecords(ctx, tx); err != nil {
			return err
		}
		session.AddContact("B", briefB)
		return nil
	}
	err := invitusContactusAccess{}.RunSpaceContactsTx(ctx, dto4spaceus.SpaceRequest{SpaceID: spaceID}, worker)
	require.NoError(t, err, "RunSpaceContactsTx/AddContact must succeed")

	var raw map[string]any
	rawRec := record.NewRecordWithData(moduleKey, &raw)
	require.NoError(t, db.Get(context.Background(), rawRec))

	contactsRaw, ok := raw["contacts"].(map[string]any)
	require.True(t, ok, "raw module record has no usable \"contacts\" map: %#v", raw["contacts"])

	aRaw, ok := contactsRaw["A"].(map[string]any)
	require.True(t, ok, "contacts[\"A\"] is missing or not an object: %#v", contactsRaw["A"])
	_, ok = aRaw["ext"]
	require.True(t, ok, "contact A's extension-owned brief field (contacts.A.ext) was erased by adding contact B; contacts.A = %#v", aRaw)

	_, ok = contactsRaw["B"]
	require.True(t, ok, "new contact B's own brief is missing from the space module record: %#v", contactsRaw)
}
