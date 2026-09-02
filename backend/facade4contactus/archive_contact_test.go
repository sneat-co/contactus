package facade4contactus

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// The archive fixture's own cast, seeded on top of newRoleGateFixture.
const (
	// archiveTargetContactID carries "member" plus a second role, so the tests
	// can tell "the member role was dropped" apart from "the roles array was
	// clobbered".
	archiveTargetContactID = "archivetarget"
	// archiveSiblingContactID is never touched by any archive call; it carries
	// the extension-owned brief field that a wholesale write would erase.
	archiveSiblingContactID = "archivesibling"
	// archiveRolelessContactID holds no roles at all -- the majority shape.
	archiveRolelessContactID = "archiveroleless"
)

func archiveRequest(contactID string) dto4contactus.ContactRequest {
	return dto4contactus.ContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		ContactID:    contactID,
	}
}

// seedContactWithRoles inserts an active contact DOCUMENT carrying the given
// roles and folds its brief -- roles included -- into the contactus
// space-module record, the way create_contact does.
func seedContactWithRoles(t *testing.T, db dal.DB, contactID string, roles ...string) {
	t.Helper()
	now := time.Now()
	contact := dal4contactus.NewContactEntry(testSpaceID, contactID)
	contact.Data.Type = briefs4contactus.ContactTypePerson
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.Gender = dbmodels.GenderUnknown
	contact.Data.AgeGroup = dbmodels.AgeGroupAdult
	contact.Data.Names = &person.NameFields{FirstName: "Archivable"}
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.CountryID = with.UnknownCountryID
	contact.Data.CreatedAt = now
	contact.Data.CreatedBy = roleGateOwnerUserID
	contact.Data.Roles = roles
	require.NoError(t, contact.Data.Validate())
	insertContactAndBrief(t, db, contact, &contact.Data.ContactBrief)
}

// newArchiveFixture is newRoleGateFixture plus the three contacts the archive
// tests drive. The extension-owned brief field is planted LAST, because
// insertContactAndBrief persists the module record with a whole-record tx.Set
// that would drop a field no Go type in this repo models.
func newArchiveFixture(t *testing.T) (context.Context, dal.DB) {
	t.Helper()
	ctx, db := newRoleGateFixture(t)
	seedContactWithRoles(t, db, archiveTargetContactID,
		const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor)
	seedContactWithRoles(t, db, archiveSiblingContactID, const4contactus.SpaceMemberRoleMember)
	seedContactWithRoles(t, db, archiveRolelessContactID)
	writeExtensionOwnedBriefField(t, db, archiveSiblingContactID, map[string]any{"flag": true})
	return ctx, db
}

// requireSiblingExtensionFieldSurvives asserts the extension-owned
// contacts.<sibling>.ext field -- invisible to dbo4contactus.ContactusSpaceDbo,
// so silently dropped by any whole-record or whole-map write -- is still in
// storage.
func requireSiblingExtensionFieldSurvives(t *testing.T, db dal.DB) {
	t.Helper()
	raw := readRawContactusSpaceModule(t, db)
	contacts, ok := raw["contacts"].(map[string]any)
	require.True(t, ok, "the contactus space-module record has no contacts map: %#v", raw)
	sibling, ok := contacts[archiveSiblingContactID].(map[string]any)
	require.True(t, ok, "sibling contact %q is missing from the contacts map: %#v",
		archiveSiblingContactID, contacts)
	require.Contains(t, sibling, "ext",
		"the untouched sibling's extension-owned brief field (contacts.%s.ext) was erased: %#v",
		archiveSiblingContactID, sibling)
}

// recordingTx counts the writes a worker performs DIRECTLY, so a test can tell
// a worker that queues its contact update (for the shared
// dal4contactus.applyContactUpdates to flush exactly once) apart from one that
// also writes the record itself.
type recordingTx struct {
	dal.ReadwriteTransaction
	updatedKeys []string
}

func (t *recordingTx) Update(
	ctx context.Context, key *record.Key, updates []update.Update, preconditions ...dal.Precondition,
) error {
	t.updatedKeys = append(t.updatedKeys, key.String())
	return t.ReadwriteTransaction.Update(ctx, key, updates, preconditions...)
}

// runArchiveWorker drives the REAL archive chain (ArchiveContact ->
// dal4contactus.RunContactWorker -> archiveContactTxWorker) and hands back both
// batches the worker queued plus the writes it made itself.
//
// The queued space-module batch is the exact list
// dal4spaceus.applySpaceModuleUpdates flushes as ONE tx.Update, and the queued
// contact batch is the exact list dal4contactus.applyContactUpdates flushes as
// one more; nothing appends to either after the worker returns.
func runArchiveWorker(t *testing.T, ctx context.Context, contactID string) (
	moduleUpdates, contactUpdates []update.Update, directWrites []string, err error,
) {
	t.Helper()
	err = dal4contactus.RunContactWorker(userCtx(ctx, roleGateOwnerUserID), archiveRequest(contactID),
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams) error {
			recorder := &recordingTx{ReadwriteTransaction: tx}
			if workerErr := archiveContactTxWorker(ctx, recorder, params); workerErr != nil {
				return workerErr
			}
			moduleUpdates = params.SpaceModuleUpdates
			contactUpdates = params.ContactUpdates
			directWrites = recorder.updatedKeys
			return nil
		})
	return moduleUpdates, contactUpdates, directWrites, err
}

// TestArchiveContact_QueuesOneLegalSpaceModuleUpdateBatch is the STRUCTURAL
// assertion, deliberately made before any behavioural one, because the
// in-memory DB is more permissive than Firestore about what a single update may
// carry (see fieldPathPrefixConflict's doc comment).
//
// It regresses removeContactRoles' dotted path
// fmt.Sprintf("contacts.%s.roles.%s", contactID, u.FieldName()). update.
// ByFieldName splits on ".", and RemoveRole's returned update is named "roles",
// so that produced the FOUR-segment field path
//
//	contacts.<id>.roles.roles
//
// i.e. it addressed "roles" -- an ARRAY of strings -- as if it were a map with
// a "roles" key. Firestore has no such field, so the write either creates a
// bogus nested object or fails; either way the member role is never actually
// dropped from the brief. The single legal shape is the three-segment leaf
// contacts.<id>.roles carrying the whole new array.
func TestArchiveContact_QueuesOneLegalSpaceModuleUpdateBatch(t *testing.T) {
	ctx, _ := newArchiveFixture(t)

	moduleUpdates, _, _, err := runArchiveWorker(t, ctx, archiveTargetContactID)

	require.NoError(t, fieldPathPrefixConflict(moduleUpdates),
		"the queued space-module update batch is not a legal single Firestore update")
	require.Equal(t,
		[][]string{{"contacts", archiveTargetContactID, "roles"}},
		updateFieldPaths(moduleUpdates),
		"archiving must write the brief's roles ARRAY at the contacts.<id>.roles leaf, "+
			"not index into it as if it were a map")
	require.NoError(t, err)
}

// TestArchiveContact_RemovesMemberRoleFromContactAndBrief is the headline
// regression: ArchiveContact has never worked for a contact that carries the
// "member" role.
//
// removeContactRoles appended to params.SpaceModuleUpdates directly instead of
// going through params.AddSpaceModuleUpdates, so the space-module record was
// never marked as changed and dal4spaceus.applySpaceModuleUpdates refused the
// whole transaction with
//
//	space module record should be marked as changed before applying updates
//
// A contact that holds no roles never reached that branch (RemoveRole queues
// nothing), which is why the endpoint looked fine and why there was no test.
func TestArchiveContact_RemovesMemberRoleFromContactAndBrief(t *testing.T) {
	ctx, db := newArchiveFixture(t)

	err := ArchiveContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(archiveTargetContactID))
	require.NoError(t, err, "archiving a contact that carries the %q role must succeed",
		const4contactus.SpaceMemberRoleMember)

	briefRoles := readRoleGateBriefRoles(t, db, archiveTargetContactID)
	require.NotContains(t, briefRoles, const4contactus.SpaceMemberRoleMember,
		"the space-module brief must no longer list the archived contact as a space member")
	require.Contains(t, briefRoles, const4contactus.SpaceMemberRoleContributor,
		"only the member role is dropped; every other role must survive")

	contactRoles := readRoleGateContact(t, db, archiveTargetContactID).Data.Roles
	require.NotContains(t, contactRoles, const4contactus.SpaceMemberRoleMember,
		"the contact document must agree with its brief -- facade4invitus reads the brief "+
			"as authority, other callers read the document")
	require.Contains(t, contactRoles, const4contactus.SpaceMemberRoleContributor)

	requireSiblingExtensionFieldSurvives(t, db)
}

// TestArchiveContact_WritesContactRecordOnce pins that the contact document is
// written by exactly one thing.
//
// archiveContactTxWorker used to do its own
//
//	tx.Update(ctx, params.Contact.Record.Key(), params.ContactUpdates)
//
// while dal4contactus.RunContactWorker unconditionally calls
// applyContactUpdates on the same params.ContactUpdates after every worker
// returns. That was harmless only for as long as removeContactRoles queued
// nothing into ContactUpdates -- which is also why the member role never left
// the contact document. The worker must queue and let the shared applier write.
func TestArchiveContact_WritesContactRecordOnce(t *testing.T) {
	ctx, _ := newArchiveFixture(t)

	_, contactUpdates, directWrites, err := runArchiveWorker(t, ctx, archiveTargetContactID)

	require.Len(t, contactUpdates, 1,
		"archiving must queue exactly one contact-record update (the new roles array)")
	require.Equal(t, "roles", contactUpdates[0].FieldName())
	require.Empty(t, directWrites,
		"archiveContactTxWorker must not write the contact record itself: "+
			"dal4contactus.applyContactUpdates already flushes params.ContactUpdates "+
			"after the worker, so a direct write here is a second write of the same record")
	require.NoError(t, err)
}

// TestArchiveContact_ContactWithoutRolesStillWorks is the inverse guard. When
// nothing is queued the space-module record must NOT be marked as changed
// either: dal4spaceus.applySpaceModuleUpdates turns "marked changed, nothing
// queued" into a wholesale tx.Set of the record decoded through
// dbo4contactus.ContactusSpaceDbo, which silently erases every field an
// extension owns -- the exact data loss backend/v0.3.1 exists to remove.
func TestArchiveContact_ContactWithoutRolesStillWorks(t *testing.T) {
	ctx, db := newArchiveFixture(t)

	moduleUpdates, contactUpdates, _, err := runArchiveWorker(t, ctx, archiveRolelessContactID)
	require.NoError(t, err, "archiving a contact that carries no roles must succeed")
	require.Empty(t, moduleUpdates, "nothing to remove means nothing queued for the space module")
	require.Empty(t, contactUpdates, "nothing to remove means nothing queued for the contact")

	require.NoError(t, ArchiveContact(userCtx(ctx, roleGateOwnerUserID),
		archiveRequest(archiveRolelessContactID)))
	requireSiblingExtensionFieldSurvives(t, db)
}
