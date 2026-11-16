package facade4contactus

import (
	"context"
	"errors"
	"slices"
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
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// Tests for sneat-go#1399 review item B3: an owner grants a member admin, then
// takes it away through contactus. Readers that trust the user's own brief of
// the space -- users/{uid}.spaces[spaceID] -- must stop seeing admin. Before
// the fix update_contact, archive_contact, delete_contact and
// set_contacts_status wrote only the contact and the contactus module, so the
// user brief kept [member admin] forever.

const roleAdmin = const4contactus.SpaceMemberRoleAdmin

// TestB3_DemotionThroughContactus is the saved sneat-go red test
// (TestSpaceRolesAfterDemotionThroughContactus) ported here, its own seed
// included. AskStage's spaceRolesAdapter is a plain read of
// users/{uid}.spaces[spaceID].roles, so that read stands in for it.
func TestB3_DemotionThroughContactus(t *testing.T) {
	const (
		demoteSpaceID  = coretypes.SpaceID("demote_space")
		demoteOwner    = "demoteowner"
		demoteOwnerCID = "ownercontact"
		demoteAdmin    = "demoteadmin"
		demoteAdminCID = "admincontact"
	)
	db := sneatcoretesting.NewMemoryDB()
	ctx := facade.WithSneatDB(context.Background(), db)
	now := time.Now()

	space := dbo4spaceus.NewSpaceEntry(demoteSpaceID)
	space.Data.Type = coretypes.SpaceTypeGroup
	space.Data.Title = "A venue"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt, space.Data.CreatedBy = now, demoteOwner
	space.Data.IncreaseVersion(now, demoteOwner)
	space.Data.UserIDs = []string{demoteOwner, demoteAdmin}

	brief := func(name, userID string, roles ...string) *briefs4contactus.ContactBrief {
		b := &briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson, Gender: dbmodels.GenderUnknown,
			AgeGroup: dbmodels.AgeGroupAdult, Names: &person.NameFields{FirstName: name}}
		b.UserID, b.Joined, b.Roles = userID, true, roles
		return b
	}
	member, owner := const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner
	briefs := map[string]*briefs4contactus.ContactBrief{
		demoteOwnerCID: brief("Owner", demoteOwner, member, owner),
		demoteAdminCID: brief("Admin", demoteAdmin, member, roleAdmin),
	}
	module := dal4contactus.NewContactusSpaceEntry(demoteSpaceID)
	module.Data.UserIDs = []string{demoteOwner, demoteAdmin}
	records := []record.Record{space.Record, module.Record}
	for id, b := range briefs {
		module.Data.AddContact(id, b)
		contact := dal4contactus.NewContactEntry(demoteSpaceID, id)
		contact.Data.ContactBrief = *b
		contact.Data.Status = dbmodels.StatusActive
		contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		contact.Data.CreatedAt, contact.Data.CreatedBy = now, demoteOwner
		contact.Data.CountryID = with.UnknownCountryID
		records = append(records, contact.Record)
	}
	for userID, cid := range map[string]string{demoteOwner: demoteOwnerCID, demoteAdmin: demoteAdminCID} {
		user := dbo4userus.NewUserEntry(userID)
		user.Data.Type = briefs4contactus.ContactTypePerson
		user.Data.Status = dbmodels.StatusActive
		user.Data.Names = &person.NameFields{FirstName: userID}
		user.Data.Gender, user.Data.AgeGroup = "unknown", "unknown"
		user.Data.CountryID = with.UnknownCountryID
		user.Data.CreatedAt, user.Data.CreatedBy = now, userID
		user.Data.Created = dbmodels.CreatedInfo{Client: dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"}}
		user.Data.SpaceIDs = []string{string(demoteSpaceID)}
		user.Data.Spaces = map[string]*dbo4userus.UserSpaceBrief{string(demoteSpaceID): {
			SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeGroup, Title: "A venue"},
			UserContactID: cid,
			Roles:         slices.Clone(briefs[cid].Roles),
		}}
		records = append(records, user.Record)
	}
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.InsertMulti(ctx, records)
	}))

	spaceRoles := func() []string {
		user := dbo4userus.NewUserEntry(demoteAdmin)
		require.NoError(t, db.Get(context.Background(), user.Record))
		require.NotNil(t, user.Data.Spaces[string(demoteSpaceID)])
		return user.Data.Spaces[string(demoteSpaceID)].Roles
	}
	require.Contains(t, spaceRoles(), roleAdmin, "before demotion")

	_, _, _, err := UpdateContact(facade.NewContextWithUserID(ctx, demoteOwner), dto4contactus.UpdateContactRequest{
		ContactRequest: dto4contactus.ContactRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: demoteSpaceID}, ContactID: demoteAdminCID},
		Roles:          &dto4contactus.SetRolesRequest{Remove: []string{roleAdmin}},
	})
	require.NoError(t, err, "demote through contactus")
	require.NotContains(t, spaceRoles(), roleAdmin,
		"B3: after contactus demoted the admin, the user's space brief must not answer admin")
}

// userBriefOf reads the member user's brief of testSpaceID (nil if absent).
func userBriefOf(t *testing.T, db dal.DB, userID string) *dbo4userus.UserSpaceBrief {
	t.Helper()
	return readUserRecord(t, db, userID).Data.Spaces[string(testSpaceID)]
}

// grantAdminToMember makes the member an admin through the REAL update_contact
// route and then pins the user brief to [member admin]: the state the bug
// report proved exists in production, whatever the grant itself wrote.
func grantAdminToMember(t *testing.T, ctx context.Context, db dal.DB) {
	t.Helper()
	_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
		setRolesRequest(roleGateMemberContactID, []string{roleAdmin}, nil))
	require.NoError(t, err, "owner grants admin")
	require.NoError(t, db.RunReadwriteTransaction(context.Background(),
		func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, dbo4userus.NewUserKey(roleGateMemberUserID), []update.Update{
				update.ByFieldPath(update.FieldPath{"spaces", string(testSpaceID), "roles"},
					[]string{const4contactus.SpaceMemberRoleMember, roleAdmin}),
			})
		}))
	require.Contains(t, userBriefOf(t, db, roleGateMemberUserID).Roles, roleAdmin)
}

// requireMemberLostSpace asserts the remove_space_member end state for the
// member user: no space brief, no spaceIDs entry, a valid user record, and no
// entry in space.userIDs or the contactus module's userIDs.
func requireMemberLostSpace(t *testing.T, db dal.DB) {
	t.Helper()
	require.Nil(t, userBriefOf(t, db, roleGateMemberUserID),
		"B3: the user brief must carry no role in a space the member no longer belongs to")
	user := readUserRecord(t, db, roleGateMemberUserID)
	require.NotContains(t, user.Data.SpaceIDs, string(testSpaceID))
	require.NoError(t, user.Data.Validate())
	require.NotContains(t, readSpaceUserIDs(t, db), roleGateMemberUserID)
	require.Contains(t, readSpaceUserIDs(t, db), roleGateOwnerUserID)
	require.NotContains(t, readContactusModuleUserIDs(t, db), roleGateMemberUserID)
}

// userIODB wraps a test DB to count, in its read-write transactions, the
// reads and writes of user documents, and to fail every user read with readErr
// when it is set.
type userIODB struct {
	dal.DB
	reads, writes *int
	readErr       error
}

type userIOTx struct {
	dal.ReadwriteTransaction
	db userIODB
}

func (db userIODB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, userIOTx{ReadwriteTransaction: tx, db: db})
	}, opts...)
}

func (tx userIOTx) countRead(records ...record.Record) error {
	for _, r := range records {
		if r.Key().Collection() == dbo4userus.UsersCollection {
			if tx.db.readErr != nil {
				return tx.db.readErr
			}
			*tx.db.reads++
		}
	}
	return nil
}

func (tx userIOTx) Get(ctx context.Context, r record.Record) error {
	if err := tx.countRead(r); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.Get(ctx, r)
}

func (tx userIOTx) GetMulti(ctx context.Context, records []record.Record) error {
	if err := tx.countRead(records...); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.GetMulti(ctx, records)
}

func (tx userIOTx) Update(ctx context.Context, key *record.Key, updates []update.Update, opts ...dal.Precondition) error {
	if key.Collection() == dbo4userus.UsersCollection {
		*tx.db.writes++
	}
	return tx.ReadwriteTransaction.Update(ctx, key, updates, opts...)
}

// countUserRecordIO returns ctx with its DB wrapped to count the reads and
// writes of user documents.
func countUserRecordIO(t *testing.T, ctx context.Context) (_ context.Context, reads, writes *int) {
	t.Helper()
	db, err := facade.GetSneatDB(ctx)
	require.NoError(t, err)
	reads, writes = new(int), new(int)
	return facade.WithSneatDB(ctx, userIODB{DB: db, reads: reads, writes: writes}), reads, writes
}

// failUserReads returns ctx with its DB wrapped to fail every user read.
func failUserReads(t *testing.T, ctx context.Context) context.Context {
	t.Helper()
	db, err := facade.GetSneatDB(ctx)
	require.NoError(t, err)
	return facade.WithSneatDB(ctx, userIODB{DB: db, reads: new(int), writes: new(int),
		readErr: errors.New("simulated user read failure")})
}

// checkingDB wraps the test DB so that every tx.Update / tx.UpdateMulti batch
// is checked against the Firestore rule "no field path may be a prefix (or a
// duplicate) of another in one update", and, with retry set, every read-write
// transaction body runs twice: once in a transaction that is then aborted, as
// Firestore does on contention, and once for real.
type checkingDB struct {
	dal.DB
	t     *testing.T
	retry bool
}

type checkingTx struct {
	dal.ReadwriteTransaction
	t *testing.T
}

func (tx checkingTx) Update(ctx context.Context, key *record.Key, updates []update.Update, opts ...dal.Precondition) error {
	require.NoError(tx.t, fieldPathPrefixConflict(updates), "update of %v", key)
	return tx.ReadwriteTransaction.Update(ctx, key, updates, opts...)
}

func (tx checkingTx) UpdateMulti(ctx context.Context, keys []*record.Key, updates []update.Update, opts ...dal.Precondition) error {
	require.NoError(tx.t, fieldPathPrefixConflict(updates), "update of %v", keys)
	return tx.ReadwriteTransaction.UpdateMulti(ctx, keys, updates, opts...)
}

var errSimulatedContention = errors.New("simulated contention: retry")

func (db checkingDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, opts ...dal.TransactionOption) error {
	body := func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, checkingTx{ReadwriteTransaction: tx, t: db.t})
	}
	if db.retry {
		err := db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			if err := body(ctx, tx); err != nil {
				return err
			}
			return errSimulatedContention
		}, opts...)
		require.ErrorIs(db.t, err, errSimulatedContention, "first attempt must run the whole body")
	}
	return db.DB.RunReadwriteTransaction(ctx, body, opts...)
}

func withCheckingDB(t *testing.T, db dal.DB, retry bool) context.Context {
	return facade.WithSneatDB(context.Background(), checkingDB{DB: db, t: t, retry: retry})
}

// The four routes that end a membership, each run on a member who was made
// admin first.
var endMembershipRoutes = map[string]func(ctx context.Context, contactID string) error{
	"exclude": func(ctx context.Context, contactID string) error {
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(contactID, []string{const4contactus.SpaceMemberRoleExcluded}, nil))
		return err
	},
	"ex-member": func(ctx context.Context, contactID string) error {
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(contactID, []string{const4contactus.SpaceMemberRoleExMember}, nil))
		return err
	},
	"archive_contact": func(ctx context.Context, contactID string) error {
		return ArchiveContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(contactID))
	},
	"delete_contact": func(ctx context.Context, contactID string) error {
		return DeleteContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(contactID))
	},
	"set_contacts_status archived": func(ctx context.Context, contactID string) error {
		return SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(contactID, dbmodels.StatusArchived))
	},
	"set_contacts_status deleted": func(ctx context.Context, contactID string) error {
		return SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(contactID, dbmodels.StatusDeleted))
	},
}

func statusRequest(contactID, status string) dto4contactus.SetContactsStatusRequest {
	return dto4contactus.SetContactsStatusRequest{
		ContactsRequest: dto4contactus.ContactsRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			ContactIDs:   []string{contactID},
		},
		Status: status,
	}
}

func TestUpdateContact_DemotionSyncsUserSpaceBrief(t *testing.T) {
	for _, retry := range []bool{false, true} {
		name := map[bool]string{false: "once", true: "retried"}[retry]
		t.Run(name, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			ctx := withCheckingDB(t, db, retry)

			// The grant itself must now reach the user brief too.
			_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
				setRolesRequest(roleGateMemberContactID, []string{roleAdmin}, nil))
			require.NoError(t, err)
			require.Equal(t, []string{const4contactus.SpaceMemberRoleMember, roleAdmin},
				userBriefOf(t, db, roleGateMemberUserID).Roles, "grant must reach the user brief")

			ctx, reads, writes := countUserRecordIO(t, ctx)
			_, _, _, err = UpdateContact(userCtx(ctx, roleGateOwnerUserID),
				setRolesRequest(roleGateMemberContactID, nil, []string{roleAdmin}))
			require.NoError(t, err, "owner demotes the admin")

			brief := userBriefOf(t, db, roleGateMemberUserID)
			require.NotNil(t, brief)
			require.Equal(t, []string{const4contactus.SpaceMemberRoleMember}, brief.Roles,
				"B3: users/{uid}.spaces[spaceID].roles must match the contact after demotion")
			require.NoError(t, readUserRecord(t, db, roleGateMemberUserID).Data.Validate())
			require.Contains(t, readSpaceUserIDs(t, db), roleGateMemberUserID, "a demotion keeps access")
			if !retry {
				require.Equal(t, 1, *reads, "one user read per roles change")
				require.Equal(t, 1, *writes, "one user write per roles change")
			}
		})
	}
}

func TestEndMembership_DropsSpaceFromBoundUser(t *testing.T) {
	for name, run := range endMembershipRoutes {
		for _, retry := range []bool{false, true} {
			t.Run(name+map[bool]string{false: "", true: " retried"}[retry], func(t *testing.T) {
				ctx, db := newRemoveMemberFixture(t)
				grantAdminToMember(t, ctx, db)
				ctx = withCheckingDB(t, db, retry)

				ctx, reads, writes := countUserRecordIO(t, ctx)
				require.NoError(t, run(ctx, roleGateMemberContactID))
				requireMemberLostSpace(t, db)
				if !retry {
					require.Equal(t, 1, *reads, "one user read")
					require.Equal(t, 1, *writes, "one user write")
				}
			})
		}
	}
}

// A contact bound to nobody costs no user read and writes no user record, on
// every route.
func TestUserSpaceRolesSync_ContactWithoutUserTouchesNoUserRecord(t *testing.T) {
	routes := map[string]func(ctx context.Context, contactID string) error{
		"grant admin": func(ctx context.Context, contactID string) error {
			_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
				setRolesRequest(contactID, []string{roleAdmin}, nil))
			return err
		},
	}
	for name, run := range endMembershipRoutes {
		routes[name] = run
	}
	for name, run := range routes {
		t.Run(name, func(t *testing.T) {
			ctx, db := newRemoveMemberFixture(t)
			ctx, reads, writes := countUserRecordIO(t, ctx)
			require.NoError(t, run(ctx, roleGateOtherContactID))
			require.Zero(t, *reads, "no bound user, no user read")
			require.Zero(t, *writes, "no bound user, no user write")
			require.Equal(t, []string{const4contactus.SpaceMemberRoleMember},
				userBriefOf(t, db, roleGateMemberUserID).Roles, "an unrelated user is untouched")
			require.ElementsMatch(t, []string{roleGateOwnerUserID, roleGateMemberUserID}, readSpaceUserIDs(t, db))
		})
	}
}

// A non-role edit of a bound contact does not read the user record.
func TestUpdateContact_NonRoleEditCostsNoUserRead(t *testing.T) {
	ctx, _ := newRemoveMemberFixture(t)
	ctx, reads, writes := countUserRecordIO(t, ctx)
	req := setRolesRequest(roleGateMemberContactID, nil, nil)
	req.Roles = nil
	req.Names = &person.NameFields{FirstName: "Renamed"}
	_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID), req)
	require.NoError(t, err)
	require.Zero(t, *reads)
	require.Zero(t, *writes)
}

// Ending the membership of the space's last user is refused, as
// remove_space_member refuses it, and nothing is written.
func TestEndMembership_RefusesToEmptyTheSpace(t *testing.T) {
	for name, run := range endMembershipRoutes {
		t.Run(name, func(t *testing.T) {
			ctx, db := newRemoveMemberFixture(t)
			require.NoError(t, RemoveSpaceMember(userCtx(ctx, roleGateMemberUserID), removeMemberRequest(roleGateMemberContactID)))
			require.Equal(t, []string{roleGateOwnerUserID}, readSpaceUserIDs(t, db))

			err := run(ctx, roleGateOwnerContactID)
			require.ErrorIs(t, err, facade.ErrBadRequest)
			require.ErrorContains(t, err, "the last member cannot leave the space")
			require.NotNil(t, userBriefOf(t, db, roleGateOwnerUserID))
			require.Equal(t, []string{roleGateOwnerUserID}, readSpaceUserIDs(t, db))
		})
	}
}

func TestReadLinkedUserOfContact(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)
	var warnings []string
	origLog := logSkippedSync
	t.Cleanup(func() { logSkippedSync = origLog })
	logSkippedSync = func(ctx context.Context, spaceID coretypes.SpaceID, contactID, userID, reason string) {
		warnings = append(warnings, string(spaceID)+"/"+contactID+"/"+userID+": "+reason)
		origLog(ctx, spaceID, contactID, userID, reason)
	}
	requireWarnings := func(t *testing.T, expected ...string) {
		t.Helper()
		require.Equal(t, expected, warnings)
		warnings = nil
	}
	read := func(contactID, userID string) (*dbo4userus.UserEntry, error) {
		var user *dbo4userus.UserEntry
		err := db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
			user, err = readLinkedUserOfContact(ctx, tx, testSpaceID, contactID, userID)
			return err
		})
		return user, err
	}

	t.Run("bound", func(t *testing.T) {
		user, err := read(roleGateMemberContactID, roleGateMemberUserID)
		require.NoError(t, err)
		require.NotNil(t, user)
		requireWarnings(t)
	})
	t.Run("user record missing", func(t *testing.T) {
		user, err := read("nocontact", "nouser")
		require.NoError(t, err)
		require.Nil(t, user)
		requireWarnings(t, "space1/nocontact/nouser: user record not found")
	})
	t.Run("user brief points at another contact", func(t *testing.T) {
		user, err := read(roleGateOtherContactID, roleGateMemberUserID)
		require.NoError(t, err)
		require.Nil(t, user, "membership derived from a different contact is not ours to change")
		requireWarnings(t, "space1/othercontact/memberuser: user brief points at another contact")
	})
	t.Run("no brief of this space", func(t *testing.T) {
		user, err := read(roleGateMemberContactID, roleGateMemberUserID)
		require.NoError(t, err)
		updateUserRecordOnSpaceMemberRemoved(user.Data, testSpaceID)
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, user.Record)
		}))
		user, err = read(roleGateMemberContactID, roleGateMemberUserID)
		require.NoError(t, err)
		require.Nil(t, user)
		requireWarnings(t) // no longer in the space: nothing to warn about
	})
	t.Run("read error", func(t *testing.T) {
		failing := failUserReads(t, ctx)
		failingDB, err := facade.GetSneatDB(failing)
		require.NoError(t, err)
		err = failingDB.RunReadwriteTransaction(failing, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_, err := readLinkedUserOfContact(ctx, tx, testSpaceID, roleGateMemberContactID, roleGateMemberUserID)
			return err
		})
		require.ErrorContains(t, err, "simulated user read failure")
	})
}

func TestSyncUserSpaceRoles_RolesAlreadyEqualWriteNothing(t *testing.T) {
	ctx, _ := newRemoveMemberFixture(t)
	ctx, reads, writes := countUserRecordIO(t, ctx)
	db, err := facade.GetSneatDB(ctx)
	require.NoError(t, err)
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		params := dal4contactus.NewContactWorkerParams(
			dal4contactus.NewContactusSpaceWorkerParams(facade.NewUserContext(roleGateOwnerUserID), testSpaceID),
			roleGateMemberContactID)
		if err := params.GetRecords(ctx, tx); err != nil {
			return err
		}
		change, err := updateContactRoles(ctx, tx, params,
			dto4contactus.SetRolesRequest{Add: []string{const4contactus.SpaceMemberRoleMember}})
		require.Nil(t, change, "every copy already holds member")
		return err
	}))
	require.Equal(t, 1, *reads)
	require.Zero(t, *writes)
}

func TestHoldsUserSpaceRole(t *testing.T) {
	require.False(t, holdsUserSpaceRole(nil))
	require.True(t, holdsUserSpaceRole([]string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleExcluded}),
		"excluded is decided by holdsEndedRole, not here")
	require.False(t, holdsUserSpaceRole([]string{const4contactus.SpaceMemberRoleExMember}))
	require.True(t, holdsUserSpaceRole([]string{const4contactus.SpaceMemberRoleMember, roleAdmin}))
	require.False(t, holdsUserSpaceRole([]string{productRole}), "no well-known role")
	require.False(t, holdsUserSpaceRole([]string{const4contactus.SpaceMemberRoleCustomer}), "customer makes nobody a user of the space")
	require.True(t, holdsUserSpaceRole([]string{productRole, const4contactus.SpaceMemberRoleSpectator}))
}

// A product-specific role, valid on a contact, that UserSpaceBrief.Validate
// rejects.
const productRole = "student"

// Deepseek review minor 2: only well-known space member roles reach the user
// record's brief; a product-specific role on the contact stays on the contact.
func TestUpdateContact_SyncsOnlyWellKnownRoles(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	ctx := withCheckingDB(t, db, false)
	_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
		setRolesRequest(roleGateMemberContactID, []string{productRole, roleAdmin}, nil))
	require.NoError(t, err)
	require.Contains(t, readRoleGateContact(t, db, roleGateMemberContactID).Data.Roles, productRole,
		"the contact keeps its product role")
	require.Equal(t, []string{const4contactus.SpaceMemberRoleMember, roleAdmin},
		userBriefOf(t, db, roleGateMemberUserID).Roles)
	require.NoError(t, readUserRecord(t, db, roleGateMemberUserID).Data.Validate(),
		"the user record still validates")

	// Removing the last well-known role a contact has, leaving only a product
	// role, ends the membership: a user brief cannot exist with no role.
	seedBoundContact(t, db, member2User, member2Contact,
		[]string{const4contactus.SpaceMemberRoleSpectator, productRole},
		[]string{const4contactus.SpaceMemberRoleSpectator})
	_, _, _, err = UpdateContact(userCtx(ctx, roleGateOwnerUserID),
		setRolesRequest(member2Contact, nil, []string{const4contactus.SpaceMemberRoleSpectator}))
	require.NoError(t, err)
	require.Nil(t, userBriefOf(t, db, member2User))
	require.NotContains(t, readSpaceUserIDs(t, db), member2User)
	require.NoError(t, readUserRecord(t, db, member2User).Data.Validate())
}

// A product role never reaches the user's brief of the space, so a
// product-role edit reads and writes no user record.
func TestUpdateContact_ProductRoleEditWritesNoUserRecord(t *testing.T) {
	ctx, _ := newRemoveMemberFixture(t)
	ctx, reads, writes := countUserRecordIO(t, ctx)
	_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
		setRolesRequest(roleGateMemberContactID, []string{productRole}, nil))
	require.NoError(t, err)
	require.Zero(t, *reads)
	require.Zero(t, *writes)
}

func TestRemoveFromUserIDs(t *testing.T) {
	newParams := func(userIDs ...string) *dal4contactus.ContactusSpaceWorkerParams {
		params := dal4contactus.NewContactusSpaceWorkerParams(facade.NewUserContext(roleGateOwnerUserID), testSpaceID)
		params.Space.Data.UserIDs = slices.Clone(userIDs)
		params.SpaceModuleEntry.Data.UserIDs = slices.Clone(userIDs)
		return params
	}
	t.Run("several users queue each userIDs list once", func(t *testing.T) {
		params := newParams("a", "b", "c")
		removeFromUserIDs(params, []string{"a", "b"})
		require.Equal(t, []string{"c"}, params.Space.Data.UserIDs)
		require.Equal(t, []string{"c"}, params.SpaceModuleEntry.Data.UserIDs)
		require.Len(t, params.SpaceUpdates, 1)
		require.Len(t, params.SpaceModuleUpdates, 1)
	})
	t.Run("users absent from userIDs queue no list update", func(t *testing.T) {
		params := newParams("b")
		removeFromUserIDs(params, []string{"a"})
		require.Empty(t, params.SpaceUpdates)
		require.Empty(t, params.SpaceModuleUpdates)
	})
}

// A failed write of the bound user's record fails the route.
func TestEndMembership_UserWriteErrorFailsTheRoute(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)
	orig := txUpdate
	t.Cleanup(func() { txUpdate = orig })
	txUpdate = func(context.Context, dal.ReadwriteTransaction, *record.Key, []update.Update, ...dal.Precondition) error {
		return errors.New("simulated user write failure")
	}
	require.ErrorContains(t, endMembershipRoutes["archive_contact"](ctx, roleGateMemberContactID), "simulated user write failure")
	require.NotNil(t, userBriefOf(t, db, roleGateMemberUserID))
}

// Read errors on the user record surface from every route.
func TestUserSpaceRolesSync_ReadErrorFailsEachRoute(t *testing.T) {
	routes := map[string]func(ctx context.Context, contactID string) error{
		// Carbon review minor 6: this used to GRANT admin under the name
		// "demote". The member is made admin first, below, and this removes it.
		"demote": func(ctx context.Context, contactID string) error {
			_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
				setRolesRequest(contactID, nil, []string{roleAdmin}))
			return err
		},
	}
	for name, run := range endMembershipRoutes {
		routes[name] = run
	}
	for name, run := range routes {
		t.Run(name, func(t *testing.T) {
			ctx, db := newRemoveMemberFixture(t)
			grantAdminToMember(t, ctx, db)
			require.ErrorContains(t, run(failUserReads(t, ctx), roleGateMemberContactID), "simulated user read failure")
		})
	}
}

// Carbon review M5 (round 2): "customer" makes nobody a user OF the Space
// (facade4invitus nonSpaceMemberRoles: a customer claim leaves no trace on the
// user record and no uid in space.userIDs). The sync copied it onto
// users/{uid}.spaces[spaceID].roles like a member role, and a contact left
// with only "customer" kept its user's access.
func TestUserSpaceRolesSync_CustomerIsNotASpaceMemberRole(t *testing.T) {
	customer := const4contactus.SpaceMemberRoleCustomer
	t.Run("never copied to the user brief", func(t *testing.T) {
		_, db := newRemoveMemberFixture(t)
		member := const4contactus.SpaceMemberRoleMember
		seedBoundContact(t, db, member2User, member2Contact, []string{member, customer}, []string{member})
		ctx := withCheckingDB(t, db, true)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(member2Contact, []string{const4contactus.SpaceMemberRoleSpectator}, nil))
		require.NoError(t, err)
		require.Equal(t, []string{member, const4contactus.SpaceMemberRoleSpectator}, userBriefOf(t, db, member2User).Roles)
	})
	t.Run("a contact left with customer only ends the membership", func(t *testing.T) {
		_, db := newRemoveMemberFixture(t)
		spectator := const4contactus.SpaceMemberRoleSpectator
		seedBoundContact(t, db, member2User, member2Contact, []string{spectator, customer}, []string{spectator})
		ctx := withCheckingDB(t, db, true)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(member2Contact, nil, []string{spectator}))
		require.NoError(t, err)
		require.Nil(t, userBriefOf(t, db, member2User))
		require.NotContains(t, readSpaceUserIDs(t, db), member2User)
		require.NotContains(t, readContactusModuleUserIDs(t, db), member2User)
		require.Equal(t, []string{customer, const4contactus.SpaceMemberRoleExMember}, readRoleGateContact(t, db, member2Contact).Data.Roles,
			"the contact keeps its customer role; the ended membership is recorded as ex-member (Fable round 5, minor 4)")
	})
}

// A failed write of the bound user's record fails a roles change that keeps
// the membership too.
func TestUserSpaceRolesSync_UserWriteErrorFailsTheRolesChange(t *testing.T) {
	ctx, _ := newRemoveMemberFixture(t)
	orig := txUpdate
	t.Cleanup(func() { txUpdate = orig })
	txUpdate = func(context.Context, dal.ReadwriteTransaction, *record.Key, []update.Update, ...dal.Precondition) error {
		return errors.New("simulated user write failure")
	}
	_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
		setRolesRequest(roleGateMemberContactID, []string{roleAdmin}, nil))
	require.ErrorContains(t, err, "simulated user write failure")
}
