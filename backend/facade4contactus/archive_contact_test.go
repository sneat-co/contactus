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
	// archiveRolelessContactID holds no roles at all.
	archiveRolelessContactID = "archiveroleless"
	// archiveSoleMemberContactID's ONLY role is "member" -- the majority
	// production shape, and the one whose roles array ends up empty.
	archiveSoleMemberContactID = "archivesolemember"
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
	seedContactWithRoles(t, db, archiveSoleMemberContactID, const4contactus.SpaceMemberRoleMember)
	writeExtensionOwnedBriefField(t, db, archiveSiblingContactID, map[string]any{"flag": true})
	return ctx, db
}

// readRawContactBrief returns one contact's brief out of the space-module
// record as a generic map, so an assertion can see fields the Go types do not
// model.
func readRawContactBrief(t *testing.T, db dal.DB, contactID string) map[string]any {
	t.Helper()
	raw := readRawContactusSpaceModule(t, db)
	contacts, ok := raw["contacts"].(map[string]any)
	require.True(t, ok, "the contactus space-module record has no contacts map: %#v", raw)
	brief, ok := contacts[contactID].(map[string]any)
	require.True(t, ok, "contact %q is missing from the contacts map: %#v", contactID, contacts)
	return brief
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

// TestArchiveContact_SoleMemberRoleEmptiesTheRolesArray covers the majority
// production shape, which the multi-role fixture above cannot: a plain member
// whose ONLY role is "member", so archiving empties the array rather than
// shortening it.
//
// It pins the emitted path and the VALUE SHAPE on both sides, because "empty"
// has two distinct storage spellings. The queued value is a non-nil empty slice
// and the field-path write stores it as an empty array; it is not a
// DeleteField, and `firestore:"roles,omitempty"` does not apply to a field-path
// update. with.ValidateSetSliceField accepts a zero-length slice, so neither
// ContactBrief.Validate nor ContactusSpaceDbo.Validate rejects the result.
func TestArchiveContact_SoleMemberRoleEmptiesTheRolesArray(t *testing.T) {
	ctx, db := newArchiveFixture(t)

	moduleUpdates, contactUpdates, _, err := runArchiveWorker(t, ctx, archiveSoleMemberContactID)
	require.NoError(t, err)

	require.Equal(t,
		[][]string{{"contacts", archiveSoleMemberContactID, "roles"}},
		updateFieldPaths(moduleUpdates))
	require.Equal(t, []string{}, moduleUpdates[0].Value(),
		"the brief's roles must be written as an empty ARRAY, not deleted and not nil")
	require.Len(t, contactUpdates, 1)
	require.Equal(t, "roles", contactUpdates[0].FieldName())
	require.Equal(t, []string{}, contactUpdates[0].Value())

	require.NoError(t, ArchiveContact(userCtx(ctx, roleGateOwnerUserID),
		archiveRequest(archiveSoleMemberContactID)))

	require.Empty(t, readRoleGateBriefRoles(t, db, archiveSoleMemberContactID))
	require.Empty(t, readRoleGateContact(t, db, archiveSoleMemberContactID).Data.Roles)
	storedRoles, ok := readRawContactBrief(t, db, archiveSoleMemberContactID)["roles"]
	require.True(t, ok, "the roles key must remain present, spelled as an empty array")
	require.Empty(t, storedRoles)
	requireSiblingExtensionFieldSurvives(t, db)
}

// TestArchiveContact_RefusesCrossUserArchiveByOrdinaryMember is the
// authorisation regression.
//
// The only authorisation this route ever had is dal4spaceus.authorizeSpaceAccess
// -- "the caller is a member of the space". So an ordinary member could strip
// "member" from the space OWNER's brief and contact document. Before the write
// fix in this PR that call always failed for an unrelated reason (the
// space-module record was never marked as changed), which is why making archive
// work is also what would have made this hole live. The gate ships in the same
// commit.
func TestArchiveContact_RefusesCrossUserArchiveByOrdinaryMember(t *testing.T) {
	ctx, db := newArchiveFixture(t)

	err := ArchiveContact(userCtx(ctx, roleGateMemberUserID), archiveRequest(roleGateOwnerContactID))

	require.Error(t, err,
		"an ordinary member must not be able to archive the space owner's contact")
	require.ErrorIs(t, err, facade.ErrForbidden)

	// ... and nothing may have been written on the way to the refusal.
	require.Contains(t, readRoleGateBriefRoles(t, db, roleGateOwnerContactID),
		const4contactus.SpaceMemberRoleMember,
		"the owner's brief was modified by a refused archive")
	require.Contains(t, readRoleGateContact(t, db, roleGateOwnerContactID).Data.Roles,
		const4contactus.SpaceMemberRoleMember,
		"the owner's contact document was modified by a refused archive")
	require.Contains(t, readRawContactBrief(t, db, roleGateOwnerContactID)["roles"],
		const4contactus.SpaceMemberRoleMember)
}

// TestArchiveContact_AllowsMembershipManagerAndSelf pins the two ways past the
// gate, so it cannot be satisfied by refusing everything.
func TestArchiveContact_AllowsMembershipManagerAndSelf(t *testing.T) {
	t.Run("owner archives another member", func(t *testing.T) {
		ctx, db := newArchiveFixture(t)
		require.NoError(t, ArchiveContact(userCtx(ctx, roleGateOwnerUserID),
			archiveRequest(roleGateMemberContactID)))
		require.NotContains(t, readRoleGateBriefRoles(t, db, roleGateMemberContactID),
			const4contactus.SpaceMemberRoleMember)
	})

	// The gate reads the SHARED authority table (canManageMembership ->
	// facade4invitus.HasSpaceManagementAuthority), not a local list of one
	// role, so a member promoted to admin through the real UpdateContact
	// facade must pass it too.
	t.Run("admin archives another member", func(t *testing.T) {
		ctx, db := newArchiveFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(roleGateMemberContactID, []string{const4contactus.SpaceMemberRoleAdmin}, nil))
		require.NoError(t, err, "seeding: owner grants admin to the member contact")

		require.NoError(t, ArchiveContact(userCtx(ctx, roleGateMemberUserID),
			archiveRequest(archiveTargetContactID)))
		require.NotContains(t, readRoleGateBriefRoles(t, db, archiveTargetContactID),
			const4contactus.SpaceMemberRoleMember)
	})

	// `contributor` is in facade4invitus.AuthorityConferringSpaceMemberRoles --
	// the same table ensureSpaceMemberTx's by-manager branch consults -- so a
	// contributor manages membership on both the add and the remove side. The
	// union is deliberate upstream: contactus counts a contributor as a
	// membership manager, so `contributor` had to become authority-conferring
	// for writes or a member could self-appoint into membership management.
	t.Run("contributor archives another member", func(t *testing.T) {
		ctx, db := newArchiveFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(roleGateMemberContactID, []string{const4contactus.SpaceMemberRoleContributor}, nil))
		require.NoError(t, err, "seeding: owner grants contributor to the member contact")

		require.NoError(t, ArchiveContact(userCtx(ctx, roleGateMemberUserID),
			archiveRequest(archiveTargetContactID)))
		require.NotContains(t, readRoleGateBriefRoles(t, db, archiveTargetContactID),
			const4contactus.SpaceMemberRoleMember)
	})

	// DOCUMENTS TODAY'S POLICY, and it is not obviously the desired one: a
	// contributor may archive the space OWNER, because canManageMembership asks
	// only "does the caller hold an authority-conferring role?" and never
	// compares the caller's standing with the target's. There is no role
	// hierarchy in the gate.
	//
	// This is asserted rather than fixed on purpose. Narrowing it -- say, to
	// "only owner/creator may archive an owner" -- is a policy change that
	// would also have to be made on the ADD side (ensure_space_member.go's
	// by-manager branch has the same flat check) and in the shared
	// facade4invitus table, or the two surfaces would disagree. That is a
	// FOUNDER DECISION, not a call to make inside a test. If the answer is
	// "a contributor must not be able to demote an owner", this test is the
	// one to invert, together with the add side.
	t.Run("contributor archives the owner - today's policy", func(t *testing.T) {
		ctx, db := newArchiveFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(roleGateMemberContactID, []string{const4contactus.SpaceMemberRoleContributor}, nil))
		require.NoError(t, err, "seeding: owner grants contributor to the member contact")

		require.NoError(t, ArchiveContact(userCtx(ctx, roleGateMemberUserID),
			archiveRequest(roleGateOwnerContactID)),
			"today a contributor MAY strip the owner's member role; see the comment above")
		// Archiving a contact bound to a user ends that user's membership, so
		// the owner role leaves the contact and its brief too
		// (dropAuthorityRoles), even though this fixture's owner has no user
		// record to drop the space from. Whether the last owner may be
		// removed while members remain is the open owner decision above.
		ownerRoles := readRoleGateBriefRoles(t, db, roleGateOwnerContactID)
		require.NotContains(t, ownerRoles, const4contactus.SpaceMemberRoleMember)
		require.NotContains(t, ownerRoles, const4contactus.SpaceMemberRoleOwner)
		require.NotContains(t, readRoleGateContact(t, db, roleGateOwnerContactID).Data.Roles,
			const4contactus.SpaceMemberRoleOwner)
	})

	// Self-archive is deliberately allowed: dropping your OWN membership label
	// can only reduce your own standing, and it mirrors the targetIsCaller
	// exemption validateContactRoleWrite already grants.
	t.Run("ordinary member archives their own contact", func(t *testing.T) {
		ctx, db := newArchiveFixture(t)
		require.NoError(t, ArchiveContact(userCtx(ctx, roleGateMemberUserID),
			archiveRequest(roleGateMemberContactID)))
		require.NotContains(t, readRoleGateBriefRoles(t, db, roleGateMemberContactID),
			const4contactus.SpaceMemberRoleMember)
	})

	t.Run("invalid request fails validation", func(t *testing.T) {
		ctx, _ := newArchiveFixture(t)
		err := ArchiveContact(userCtx(ctx, roleGateMemberUserID), dto4contactus.ContactRequest{})
		require.Error(t, err)
	})

	t.Run("get records failure returns error", func(t *testing.T) {
		ctx, db := newArchiveFixture(t)
		errDB := failOnSecondGetMultiDB{DB: db}
		errCtx := userCtx(facade.WithSneatDB(ctx, errDB), roleGateOwnerUserID)
		err := ArchiveContact(errCtx, archiveRequest(roleGateMemberContactID))
		require.Error(t, err)
	})

	t.Run("removeContactRoles with missing contact brief returns early", func(t *testing.T) {
		moduleParams := dal4contactus.NewContactusSpaceWorkerParams(facade.NewUserContext("user1"), "space1")
		params := dal4contactus.NewContactWorkerParams(moduleParams, "c999")
		removeContactRoles(params)
	})
}
