package facade4contactus

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

func removeMemberRequest(contactID string) dto4contactus.ContactRequest {
	return dto4contactus.ContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		ContactID:    contactID,
	}
}

// seedUserRecord inserts the user document RemoveSpaceMember reads and rewrites:
// a user belonging to testSpaceID through contactID, with the
// Spaces/SpaceIDs pair that dbo4userus.UserDbo.validateSpaces requires to agree.
func seedUserRecord(t *testing.T, db dal.DB, userID, contactID string) {
	t.Helper()
	user := dbo4userus.NewUserEntry(userID)
	user.Data.Type = briefs4contactus.ContactTypePerson
	user.Data.Gender = dbmodels.GenderUnknown
	user.Data.AgeGroup = dbmodels.AgeGroupAdult
	user.Data.Names = &person.NameFields{FirstName: "User " + userID}
	user.Data.Status = dbmodels.StatusActive
	user.Data.CountryID = with.UnknownCountryID
	user.Data.Spaces = map[string]*dbo4userus.UserSpaceBrief{
		string(testSpaceID): {
			SpaceBrief: dbo4spaceus.SpaceBrief{
				Type:   coretypes.SpaceTypeGroup,
				Status: dbmodels.StatusActive,
			},
			UserContactID: contactID,
			Roles:         []string{const4contactus.SpaceMemberRoleMember},
		},
	}
	user.Data.SpaceIDs = []string{string(testSpaceID)}
	// The space being removed is also this user's DEFAULT space. Without it the
	// Validate() assertion in TestRemoveSpaceMember_LeavesUserRecordSelfConsistent
	// is vacuous on the defaultSpaceID rule, and a user whose only space is the
	// one they are removed from is exactly the shape most likely to have it set.
	user.Data.DefaultSpaceID = string(testSpaceID)
	user.Data.Created = dbmodels.CreatedInfo{
		Client: dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"},
	}
	require.NoError(t, user.Data.Validate(), "seed user %q must be valid to begin with", userID)
	require.NoError(t, db.RunReadwriteTransaction(context.Background(),
		func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Insert(ctx, user.Record)
		}))
}

// newRemoveMemberFixture is newRoleGateFixture plus the user documents
// RemoveSpaceMember needs (it reads and rewrites the removed member's own user
// record) and an extension-owned field on a contact nothing removes, so a
// wholesale write of the space-module record would be visible.
func newRemoveMemberFixture(t *testing.T) (context.Context, dal.DB) {
	t.Helper()
	ctx, db := newRoleGateFixture(t)
	seedUserRecord(t, db, roleGateOwnerUserID, roleGateOwnerContactID)
	seedUserRecord(t, db, roleGateMemberUserID, roleGateMemberContactID)
	writeExtensionOwnedBriefField(t, db, roleGateOtherContactID, map[string]any{"flag": true})
	return ctx, db
}

// readUserRecord reads a user document straight from the DB.
func readUserRecord(t *testing.T, db dal.DB, userID string) dbo4userus.UserEntry {
	t.Helper()
	user := dbo4userus.NewUserEntry(userID)
	require.NoError(t, db.Get(context.Background(), user.Record))
	return user
}

// readSpaceUserIDs reads the space document's authoritative access list.
func readSpaceUserIDs(t *testing.T, db dal.DB) []string {
	t.Helper()
	space := dbo4spaceus.NewSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(context.Background(), space.Record))
	return space.Data.UserIDs
}

// readContactusModuleUserIDs reads the contactus space-module record's own copy
// of the member list.
func readContactusModuleUserIDs(t *testing.T, db dal.DB) []string {
	t.Helper()
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(context.Background(), module.Record))
	return module.Data.UserIDs
}

// runRemoveMemberWorker drives the REAL RemoveSpaceMember chain and returns the
// space-module batch the worker queued -- the exact list
// dal4spaceus.applySpaceModuleUpdates flushes as ONE tx.Update.
func runRemoveMemberWorker(t *testing.T, ctx context.Context, actorUserID, contactID string) (
	moduleUpdates, spaceUpdates []update.Update, err error,
) {
	t.Helper()
	err = dal4contactus.RunContactWorker(userCtx(ctx, actorUserID), removeMemberRequest(contactID),
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams) error {
			if workerErr := removeSpaceMemberTx(ctx, tx, params); workerErr != nil {
				return workerErr
			}
			moduleUpdates = params.SpaceModuleUpdates
			spaceUpdates = params.SpaceUpdates
			return nil
		})
	return moduleUpdates, spaceUpdates, err
}

// TestRemoveSpaceMember_QueuesOneLegalSpaceModuleUpdateBatch is the STRUCTURAL
// assertion, made before any behavioural one because the in-memory DB is more
// permissive than Firestore about what a single update may carry.
//
// Unlike the archive batch, this one really does carry TWO paths --
// contacts.<id> (a DeleteField) and the top-level userIDs -- so the
// prefix/duplicate check has something to check.
func TestRemoveSpaceMember_QueuesOneLegalSpaceModuleUpdateBatch(t *testing.T) {
	ctx, _ := newRemoveMemberFixture(t)

	moduleUpdates, _, err := runRemoveMemberWorker(t, ctx, roleGateOwnerUserID, roleGateMemberContactID)

	require.NoError(t, fieldPathPrefixConflict(moduleUpdates),
		"the queued space-module update batch is not a legal single Firestore update")
	require.ElementsMatch(t,
		[][]string{{"contacts", roleGateMemberContactID}, {"userIDs"}},
		updateFieldPaths(moduleUpdates),
		"removal drops the whole brief entry and rewrites the module's member list")
	require.NoError(t, err)
}

// TestRemoveSpaceMember_RemovesBriefAndAllAccess is the headline regression for
// sneat-co/contactus#81.
//
// removeContactBrief appended BOTH of its updates straight to
// params.SpaceModuleUpdates instead of going through
// params.AddSpaceModuleUpdates, so the space-module record was never marked as
// changed and dal4spaceus.applySpaceModuleUpdates refused the whole
// transaction:
//
//	space module record should be marked as changed before applying updates
//
// Same defect class as ArchiveContact (#80), on the LIVE route
// POST /v0/contactus/remove_space_member (api4contactus/routes.go:17). There
// was no RemoveSpaceMember test anywhere in the repo.
//
// The same omission exists on the SPACE record: removeMemberFromSpaceRecord
// appends to params.SpaceUpdates without marking params.Space.Record changed,
// and applySpaceUpdates has the identical guard. That one is invisible until
// the module one is fixed, because the module updates are applied first.
//
// Unlike archive_contact, this endpoint IS "remove from the space", so the
// test asserts every access surface, not just the role label.
func TestRemoveSpaceMember_RemovesBriefAndAllAccess(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)

	err := RemoveSpaceMember(userCtx(ctx, roleGateOwnerUserID),
		removeMemberRequest(roleGateMemberContactID))
	require.NoError(t, err, "removing a space member must succeed")

	// 1. The brief entry is gone from the contacts map -- removed outright,
	//    with no `contacts.<id>: {}` residue.
	raw := readRawContactusSpaceModule(t, db)
	contacts, ok := raw["contacts"].(map[string]any)
	require.True(t, ok, "the contactus space-module record has no contacts map: %#v", raw)
	require.NotContains(t, contacts, roleGateMemberContactID,
		"the removed member's brief key must be gone entirely, not left as an empty object")

	// 2. The contactus module's own member list.
	require.NotContains(t, readContactusModuleUserIDs(t, db), roleGateMemberUserID)

	// 3. The SPACE document's userIDs -- the list dal4spaceus.authorizeSpaceAccess
	//    actually consults. This is what makes the removal a loss of access
	//    rather than a loss of a label.
	require.NotContains(t, readSpaceUserIDs(t, db), roleGateMemberUserID,
		"the removed member must lose space access, not just their brief")
	require.Contains(t, readSpaceUserIDs(t, db), roleGateOwnerUserID,
		"the remaining member must keep access")

	// 4. The user's own mirror of their spaces.
	removedUser := readUserRecord(t, db, roleGateMemberUserID)
	require.NotContains(t, removedUser.Data.Spaces, string(testSpaceID))

	// 5. The contact document keeps existing but is no longer a space member.
	require.NotContains(t, readRoleGateContact(t, db, roleGateMemberContactID).Data.Roles,
		const4contactus.SpaceMemberRoleMember)

	// 6. A contact nobody removed keeps its extension-owned brief field, so the
	//    module record was updated by field path rather than rewritten whole.
	otherRaw, ok := contacts[roleGateOtherContactID].(map[string]any)
	require.True(t, ok, "untouched contact %q vanished: %#v", roleGateOtherContactID, contacts)
	require.Contains(t, otherRaw, "ext",
		"an untouched contact's extension-owned brief field was erased")
}

// TestRemoveSpaceMember_LeavesUserRecordSelfConsistent pins the third defect
// class from #80 -- a value computed from one copy and persisted from another.
//
// updateUserRecordOnSpaceMemberRemoved mutates BOTH halves of the user's
// space membership in memory:
//
//	delete(user.Spaces, spaceID)
//	user.SpaceIDs = slice.RemoveInPlaceByValue(user.SpaceIDs, spaceID)
//
// ...but returned only the `spaces` update, so `spaceIDs` was never written.
// dbo4userus.UserDbo.validateSpaces requires len(Spaces) == len(SpaceIDs) and
// that every key in Spaces appears in SpaceIDs, so the STORED record ended up
// failing its own validation -- and the stale spaceIDs entry kept advertising
// a space the user no longer belongs to.
func TestRemoveSpaceMember_LeavesUserRecordSelfConsistent(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)

	require.NoError(t, RemoveSpaceMember(userCtx(ctx, roleGateOwnerUserID),
		removeMemberRequest(roleGateMemberContactID)))

	removedUser := readUserRecord(t, db, roleGateMemberUserID)
	require.NotContains(t, removedUser.Data.SpaceIDs, string(testSpaceID),
		"spaceIDs is mutated in memory but was never persisted, so the stored user "+
			"record still lists a space they were removed from")
	require.Empty(t, removedUser.Data.DefaultSpaceID,
		"a default space pointing at the space the user was just removed from leaves "+
			"the stored record failing validateSpaces' defaultSpaceID rule")
	require.NoError(t, removedUser.Data.Validate(),
		"the stored user record must satisfy its own validateSpaces invariants after "+
			"a removal: len(Spaces) == len(SpaceIDs), every Spaces key present in "+
			"SpaceIDs, and defaultSpaceID either empty or present in SpaceIDs")
}

// TestRemoveSpaceMember_RefusesRemovalOfTheLastSpaceUser is the guard against
// permanently orphaning a space.
//
// dal4spaceus.authorizeSpaceAccess gates every write on membership in
// space.Data.UserIDs, so emptying that list makes the space unreachable
// forever -- by anyone, through any route in this repo, with no recovery path.
// Before this PR the call always failed the transaction; making the route work
// is what would have turned the shipped "Leave team" button into one-click
// permanent orphaning.
//
// The test drives the two-member case end to end, which also pins that the
// guard is narrow: the FIRST member can still leave, only the LAST cannot.
func TestRemoveSpaceMember_RefusesRemovalOfTheLastSpaceUser(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)

	// The first of two members may leave.
	require.NoError(t, RemoveSpaceMember(userCtx(ctx, roleGateMemberUserID),
		removeMemberRequest(roleGateMemberContactID)),
		"a member must still be able to leave while someone else remains")
	require.Equal(t, []string{roleGateOwnerUserID}, readSpaceUserIDs(t, db),
		"precondition: the space is now down to its last user")

	// The last one may not.
	err := RemoveSpaceMember(userCtx(ctx, roleGateOwnerUserID),
		removeMemberRequest(roleGateOwnerContactID))
	require.Error(t, err, "the last remaining user must not be able to empty the space")
	require.ErrorIs(t, err, facade.ErrBadRequest)
	require.Contains(t, err.Error(), "the last member cannot leave the space")

	// ... and nothing may have been written on the way to the refusal.
	require.Equal(t, []string{roleGateOwnerUserID}, readSpaceUserIDs(t, db),
		"the space lost its last user through a refused removal")
	require.Contains(t, readContactusModuleUserIDs(t, db), roleGateOwnerUserID)
	require.Contains(t, readRawContactusSpaceModule(t, db)["contacts"].(map[string]any),
		roleGateOwnerContactID, "the last user's brief was deleted by a refused removal")
	require.Contains(t, readRoleGateContact(t, db, roleGateOwnerContactID).Data.Roles,
		const4contactus.SpaceMemberRoleMember,
		"the last user's contact document was modified by a refused removal")
	lastUser := readUserRecord(t, db, roleGateOwnerUserID)
	require.Contains(t, lastUser.Data.SpaceIDs, string(testSpaceID))
	require.Contains(t, lastUser.Data.Spaces, string(testSpaceID))
	require.Equal(t, string(testSpaceID), lastUser.Data.DefaultSpaceID)
}

// TestRemoveSpaceMember_RefusesRemovalByOrdinaryMember is the authorisation
// regression.
//
// The only authorisation this route had is dal4spaceus.authorizeSpaceAccess --
// "the caller is a member of the space" -- so any authenticated member could
// evict any other member, the space owner included. That is strictly worse than
// the archive hole closed in #80, because this endpoint removes real access.
// Before the fix in this commit the call always failed for an unrelated reason,
// which is why fixing the write is also what makes the gate necessary.
func TestRemoveSpaceMember_RefusesRemovalByOrdinaryMember(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)

	err := RemoveSpaceMember(userCtx(ctx, roleGateMemberUserID),
		removeMemberRequest(roleGateOwnerContactID))

	require.Error(t, err, "an ordinary member must not be able to evict the space owner")
	require.ErrorIs(t, err, facade.ErrForbidden)

	// Nothing may have been written on the way to the refusal.
	require.Contains(t, readSpaceUserIDs(t, db), roleGateOwnerUserID,
		"the owner lost space access through a refused removal")
	require.Contains(t, readContactusModuleUserIDs(t, db), roleGateOwnerUserID)
	require.Contains(t, readRawContactusSpaceModule(t, db)["contacts"].(map[string]any),
		roleGateOwnerContactID, "the owner's brief was deleted by a refused removal")
	require.Contains(t, readUserRecord(t, db, roleGateOwnerUserID).Data.SpaceIDs,
		string(testSpaceID))
}

// TestRemoveSpaceMember_AllowsSelfRemovalAsLeaveSpace pins the deliberate
// self-service branch: a member removing their OWN contact is "leave the
// space", and unlike self-archive it really does drop their access.
func TestRemoveSpaceMember_AllowsSelfRemovalAsLeaveSpace(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)

	require.NoError(t, RemoveSpaceMember(userCtx(ctx, roleGateMemberUserID),
		removeMemberRequest(roleGateMemberContactID)),
		"a member must be able to leave the space they belong to")

	require.NotContains(t, readSpaceUserIDs(t, db), roleGateMemberUserID)
	require.NotContains(t, readUserRecord(t, db, roleGateMemberUserID).Data.SpaceIDs,
		string(testSpaceID))
}

// TestRemoveSpaceMember_AllowsMembershipManager keeps administration working
// and pins that the gate reads the shared authority table rather than a local
// list of one role: a member promoted to admin through the real UpdateContact
// facade may remove another member.
func TestRemoveSpaceMember_AllowsMembershipManager(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)
	_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
		setRolesRequest(roleGateMemberContactID, []string{const4contactus.SpaceMemberRoleAdmin}, nil))
	require.NoError(t, err, "seeding: owner grants admin to the member contact")

	require.NoError(t, RemoveSpaceMember(userCtx(ctx, roleGateMemberUserID),
		removeMemberRequest(roleGateOtherContactID)))

	require.NotContains(t, readRawContactusSpaceModule(t, db)["contacts"].(map[string]any),
		roleGateOtherContactID)
}

func TestRemoveSpaceMember_InvalidRequest(t *testing.T) {
	ctx, _ := newRemoveMemberFixture(t)
	err := RemoveSpaceMember(userCtx(ctx, roleGateOwnerUserID), dto4contactus.ContactRequest{})
	require.Error(t, err)
}

func TestRemoveSpaceMember_GetRecordsError(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)
	errDB := failOnSecondGetMultiDB{DB: db}
	errCtx := userCtx(facade.WithSneatDB(ctx, errDB), roleGateOwnerUserID)
	err := RemoveSpaceMember(errCtx, removeMemberRequest(roleGateMemberContactID))
	require.Error(t, err)
}

// Carbon review M4.2 (round 3): remove_space_member failed outright when the
// bound user had no users/{uid} record, so drifted data could never be
// removed. The membership now ends and the missing record is left missing.
func TestRemoveSpaceMember_MissingUserRecordIsTolerated(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)
	// Seed a contact whose brief has UserID "unseeded_user" which does not exist in userus
	now := time.Now()
	contact := dal4contactus.NewContactEntry(testSpaceID, "unseeded_contact")
	contact.Data.Type = briefs4contactus.ContactTypePerson
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.Gender = dbmodels.GenderUnknown
	contact.Data.AgeGroup = dbmodels.AgeGroupAdult
	contact.Data.Names = &person.NameFields{FirstName: "Unseeded"}
	contact.Data.CountryID = with.UnknownCountryID
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.CreatedAt = now
	contact.Data.CreatedBy = "seed"
	contact.Data.Roles = []string{const4contactus.SpaceMemberRoleMember}
	brief := &briefs4contactus.ContactBrief{
		Type:   briefs4contactus.ContactTypePerson,
		Gender: dbmodels.GenderUnknown,
		Names:  contact.Data.Names,
	}
	brief.Roles = []string{const4contactus.SpaceMemberRoleMember}
	brief.UserID = "unseeded_user"
	insertContactAndBrief(t, db, contact, brief)

	// Add unseeded_user to space.Data.UserIDs so refuseEmptyingSpace passes
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		spaceEntry := dbo4spaceus.NewSpaceEntry(testSpaceID)
		if err := tx.Get(ctx, spaceEntry.Record); err != nil {
			return err
		}
		spaceEntry.Data.UserIDs = append(spaceEntry.Data.UserIDs, "unseeded_user")
		return tx.Set(ctx, spaceEntry.Record)
	})
	require.NoError(t, err)

	err = RemoveSpaceMember(userCtx(ctx, roleGateOwnerUserID), removeMemberRequest("unseeded_contact"))
	require.NoError(t, err)
	require.NotContains(t, readSpaceUserIDs(t, db), "unseeded_user")
	require.False(t, readModuleBrief(t, db, "unseeded_contact"))
	user := dbo4userus.NewUserEntry("unseeded_user")
	require.True(t, record.IsNotFound(db.Get(ctx, user.Record)), "no user record is created")
}

func TestRemoveSpaceMember_TxUpdateError(t *testing.T) {
	ctx, _ := newRemoveMemberFixture(t)
	origTxUpdate := txUpdate
	defer func() { txUpdate = origTxUpdate }()
	txUpdate = func(ctx context.Context, tx dal.ReadwriteTransaction, key *record.Key, data []update.Update, opts ...dal.Precondition) error {
		return errors.New("simulated txUpdate failure")
	}
	err := RemoveSpaceMember(userCtx(ctx, roleGateOwnerUserID), removeMemberRequest(roleGateMemberContactID))
	require.Error(t, err)
	require.Contains(t, err.Error(), "simulated txUpdate failure")
}
