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
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// driftedContact is a contact of a newRemoveMemberFixture space seeded with
// the copies of its binding set independently, as old or drifted data has
// them.
type driftedContact struct {
	id                 string
	docUser, briefUser string
	roles              []string
	// briefRoles, when set, are the brief's roles; otherwise it copies roles.
	briefRoles []string
	status     string
	noBrief    bool
	parentID   string
}

// seedDrifted writes contacts as given, and lists listUserIDs in
// space.userIDs and the module's userIDs.
func seedDrifted(t *testing.T, db dal.DB, listUserIDs []string, contacts ...driftedContact) {
	t.Helper()
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		space := dbo4spaceus.NewSpaceEntry(testSpaceID)
		module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
		if err := tx.GetMulti(ctx, []record.Record{space.Record, module.Record}); err != nil {
			return err
		}
		var moduleUpdates []update.Update
		records := make([]record.Record, 0, len(contacts))
		for _, c := range contacts {
			contact := dal4contactus.NewContactEntry(testSpaceID, c.id)
			contact.Data.Type = briefs4contactus.ContactTypePerson
			contact.Data.Gender = dbmodels.GenderUnknown
			contact.Data.AgeGroup = dbmodels.AgeGroupAdult
			contact.Data.Names = &person.NameFields{FirstName: "Drifted " + c.id}
			contact.Data.Roles = slices.Clone(c.roles)
			contact.Data.Status = c.status
			if contact.Data.Status == "" {
				contact.Data.Status = dbmodels.StatusActive
			}
			contact.Data.ParentID = c.parentID
			contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
			contact.Data.CreatedAt, contact.Data.CreatedBy = time.Now(), roleGateOwnerUserID
			contact.Data.CountryID = with.UnknownCountryID
			brief := contact.Data.ContactBrief
			contact.Data.UserID = c.docUser
			brief.UserID = c.briefUser
			if c.briefRoles != nil {
				brief.Roles = slices.Clone(c.briefRoles)
			}
			require.NoError(t, contact.Data.Validate())
			records = append(records, contact.Record)
			if !c.noBrief {
				moduleUpdates = append(moduleUpdates, update.ByFieldPath(update.FieldPath{"contacts", c.id}, &brief))
			}
		}
		if err := tx.InsertMulti(ctx, records); err != nil {
			return err
		}
		spaceUserIDs, moduleUserIDs := space.Data.UserIDs, module.Data.UserIDs
		for _, userID := range listUserIDs {
			if !slices.Contains(spaceUserIDs, userID) {
				spaceUserIDs = append(spaceUserIDs, userID)
			}
			if !slices.Contains(moduleUserIDs, userID) {
				moduleUserIDs = append(moduleUserIDs, userID)
			}
		}
		if err := tx.Update(ctx, space.Key, []update.Update{update.ByFieldName("userIDs", spaceUserIDs)}); err != nil {
			return err
		}
		return tx.Update(ctx, module.Key, append(moduleUpdates, update.ByFieldName("userIDs", moduleUserIDs)))
	}))
}

// timesForMapOrder is how often a test whose outcome used to hang on Go's
// randomised map iteration order is repeated.
const timesForMapOrder = 40

// Carbon review B2.2 (round 3): an admin bound to c1 by both copies and to c2
// by c2's BRIEF only (old duplicate data) granted owner to c2: the caller was
// resolved by one map-random brief and "is the target the caller" read only
// c2's document. Both of the admin's contacts are the admin's own, so neither
// may be elevated by the admin, whatever order the map yields.
func TestReview4_DuplicateBriefOnlyBindingCannotSelfElevate(t *testing.T) {
	const admin = "dupadmin"
	for i := 0; i < timesForMapOrder; i++ {
		ctx, db := newRemoveMemberFixture(t)
		seedDrifted(t, db, []string{admin},
			driftedContact{id: "dupc1", docUser: admin, briefUser: admin, roles: []string{const4contactus.SpaceMemberRoleMember, roleAdmin}},
			driftedContact{id: "dupc2", briefUser: admin, roles: []string{const4contactus.SpaceMemberRoleMember}},
		)
		for _, contactID := range []string{"dupc1", "dupc2"} {
			_, _, _, err := UpdateContact(userCtx(ctx, admin), setRolesRequest(contactID, []string{const4contactus.SpaceMemberRoleOwner}, nil))
			require.Error(t, err, "run %d: the admin elevated their own contact %s", i, contactID)
			require.NotContains(t, readRoleGateContact(t, db, contactID).Data.Roles, const4contactus.SpaceMemberRoleOwner)
		}
	}
}

// Item 3 of the round-4 ruling: with several bindings, a caller's authority is
// the LEAST of them. A caller bound to a plain contact and to a stale owner
// duplicate may not remove another member.
func TestReview4_CallerAuthorityIsTheLeastOfTheirBindings(t *testing.T) {
	const caller = "dupcaller"
	for i := 0; i < timesForMapOrder; i++ {
		ctx, db := newRemoveMemberFixture(t)
		seedDrifted(t, db, []string{caller},
			driftedContact{id: "plainc", docUser: caller, briefUser: caller, roles: []string{const4contactus.SpaceMemberRoleMember}},
			driftedContact{id: "stalec", docUser: caller, briefUser: caller, roles: []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner}},
		)
		err := RemoveSpaceMember(userCtx(ctx, caller), removeMemberRequest(roleGateMemberContactID))
		require.ErrorIs(t, err, facade.ErrForbidden, "run %d", i)
		require.Contains(t, readSpaceUserIDs(t, db), roleGateMemberUserID)
	}
}

// Carbon review M4.3 (round 3): removing a stale duplicate contact of a user
// whose live membership runs through ANOTHER contact deleted the user's
// brief of the space and their access. Only the duplicate ends.
func TestReview4_RemovingAStaleDuplicateKeepsTheLiveMembership(t *testing.T) {
	const user = "dupuser"
	_, db := newRemoveMemberFixture(t)
	seedUserRecord(t, db, user, "goodc")
	seedDrifted(t, db, []string{user},
		driftedContact{id: "goodc", docUser: user, briefUser: user, roles: []string{const4contactus.SpaceMemberRoleMember}},
		driftedContact{id: "stalec", docUser: user, briefUser: user, roles: []string{const4contactus.SpaceMemberRoleMember, roleAdmin}},
	)
	require.NoError(t, RemoveSpaceMember(userCtx(withCheckingDB(t, db, true), roleGateOwnerUserID), removeMemberRequest("stalec")))
	require.False(t, readModuleBrief(t, db, "stalec"))
	requireNoAuthorityRole(t, readRoleGateContact(t, db, "stalec").Data.Roles)
	require.Contains(t, readSpaceUserIDs(t, db), user, "the live membership keeps its access")
	require.Contains(t, readContactusModuleUserIDs(t, db), user)
	brief := userBriefOf(t, db, user)
	require.NotNil(t, brief, "the user's brief of the space is the live contact's")
	require.Equal(t, "goodc", brief.UserContactID)
}

// Carbon review M4.1 (round 3): a contact bound by its DOCUMENT whose brief
// is missing: remove_space_member saw no user and left the user in
// space.userIDs with their admin brief.
func TestReview4_RemoveDocumentBoundContactWithoutBrief(t *testing.T) {
	const user = "nobriefuser"
	_, db := newRemoveMemberFixture(t)
	seedUserRecord(t, db, user, "nobriefc")
	seedDrifted(t, db, []string{user},
		driftedContact{id: "nobriefc", docUser: user, roles: []string{const4contactus.SpaceMemberRoleMember, roleAdmin}, noBrief: true})
	require.NoError(t, RemoveSpaceMember(userCtx(withCheckingDB(t, db, true), roleGateOwnerUserID), removeMemberRequest("nobriefc")))
	require.NotContains(t, readSpaceUserIDs(t, db), user)
	require.NotContains(t, readContactusModuleUserIDs(t, db), user)
	require.Nil(t, userBriefOf(t, db, user))
	requireNoAuthorityRole(t, readRoleGateContact(t, db, "nobriefc").Data.Roles)
}

// Carbon review M6 (round 3): a cascade skipped a contact already in the
// target status, though it still held admin and its user was still listed.
func TestReview4_CascadeEndsAnAlreadyEndedChild(t *testing.T) {
	routes := map[string]struct {
		childStatus string
		run         func(ctx context.Context, contactID string) error
	}{
		"delete_contact":               {dbmodels.StatusDeleted, endMembershipRoutes["delete_contact"]},
		"set_contacts_status archived": {dbmodels.StatusArchived, endMembershipRoutes["set_contacts_status archived"]},
		"set_contacts_status deleted":  {dbmodels.StatusDeleted, endMembershipRoutes["set_contacts_status deleted"]},
	}
	const user = "endeduser"
	for name, route := range routes {
		t.Run(name, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			seedUserRecord(t, db, user, "endedc")
			seedDrifted(t, db, []string{user}, driftedContact{id: "endedc", docUser: user, briefUser: user,
				roles: []string{const4contactus.SpaceMemberRoleMember, roleAdmin}, status: route.childStatus, parentID: roleGateOtherContactID})
			relateAsChildren(t, db, roleGateOtherContactID, string(testSpaceID), "endedc")
			require.NoError(t, route.run(withCheckingDB(t, db, true), roleGateOtherContactID))
			require.False(t, readModuleBrief(t, db, "endedc"))
			requireNoAuthorityRole(t, readRoleGateContact(t, db, "endedc").Data.Roles)
			require.NotContains(t, readSpaceUserIDs(t, db), user)
			require.Nil(t, userBriefOf(t, db, user))
		})
	}
}

// DeepSeek review minor 2 (round 3): reactivating a parent reactivated its
// archived children's documents but gave only the parent its brief back.
func TestReview4_ReactivationRestoresTheBriefsOfTheCascade(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, nil, driftedContact{id: "kidc", roles: []string{"student"}, parentID: roleGateOtherContactID})
	relateAsChildren(t, db, roleGateOtherContactID, string(testSpaceID), "kidc")
	ctx := withCheckingDB(t, db, true)
	require.NoError(t, SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(roleGateOtherContactID, dbmodels.StatusArchived)))
	require.False(t, readModuleBrief(t, db, "kidc"))
	require.NoError(t, SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(roleGateOtherContactID, dbmodels.StatusActive)))
	require.Equal(t, dbmodels.StatusActive, readRoleGateContact(t, db, "kidc").Data.Status)
	require.True(t, readModuleBrief(t, db, "kidc"), "the reactivated child is back in the roster")
}

// Carbon review M5 (round 3): a manager ensuring a contact already bound to a
// user, without naming the user, gave the contact its roles while the user
// stayed out of the space. The bound user is admitted.
func TestReview4_EnsureWithoutUserIDAdmitsTheBoundUser(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Update(ctx, dal4contactus.NewContactKey(testSpaceID, membershipContactID), []update.Update{
			update.ByFieldName("userID", membershipTargetID)}); err != nil {
			return err
		}
		return tx.Update(ctx, dal4contactus.NewContactusSpaceKey(testSpaceID), []update.Update{
			update.ByFieldPath(update.FieldPath{"contacts", membershipContactID, "userID"}, membershipTargetID)})
	}))
	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipManagerID),
		membershipRequest(dto4contactus.SpaceMembershipByManager, "")))
	require.Contains(t, readMembershipSpace(t, db).Data.UserIDs, membershipTargetID)
	brief := membershipTargetBrief(t, db)
	require.NotNil(t, brief, "the bound user has the space")
	require.Equal(t, membershipContactID, brief.UserContactID)
	require.Contains(t, brief.Roles, const4contactus.SpaceMemberRoleMember)
}

// Carbon review B3 (round 3): ensure_space_member read excluded/ex-member
// only on the document; a role that drifted onto the brief alone was missed.
func TestReview4_EnsureRefusesAnEndedRoleOnTheBriefOnly(t *testing.T) {
	for _, role := range []string{const4contactus.SpaceMemberRoleExcluded, const4contactus.SpaceMemberRoleExMember} {
		t.Run(role, func(t *testing.T) {
			ctx, db := newMembershipFixture(t, true)
			require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Update(ctx, dal4contactus.NewContactusSpaceKey(testSpaceID), []update.Update{
					update.ByFieldPath(update.FieldPath{"contacts", membershipContactID, "roles"}, []string{role})})
			}))
			err := EnsureSpaceMember(userCtx(ctx, membershipTargetID),
				membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID))
			require.ErrorIs(t, err, facade.ErrBadRequest)
			require.Nil(t, membershipTargetBrief(t, db))
			require.NotContains(t, readMembershipSpace(t, db).Data.UserIDs, membershipTargetID)
		})
	}
}

// A cascade contact already in the target status, with no brief left but
// still holding admin on its document and its user still listed, is ended
// too (Carbon review M6, round 3): nothing else would ever strip it.
func TestReview4_CascadeEndsABrieflessEndedChild(t *testing.T) {
	const user = "brieflessuser"
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, []string{user}, driftedContact{id: "brieflessc", docUser: user,
		roles: []string{const4contactus.SpaceMemberRoleMember, roleAdmin}, status: dbmodels.StatusArchived,
		noBrief: true, parentID: roleGateOtherContactID})
	relateAsChildren(t, db, roleGateOtherContactID, string(testSpaceID), "brieflessc")
	ctx := withCheckingDB(t, db, true)
	require.NoError(t, SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(roleGateOtherContactID, dbmodels.StatusArchived)))
	requireNoAuthorityRole(t, readRoleGateContact(t, db, "brieflessc").Data.Roles)
	require.NotContains(t, readSpaceUserIDs(t, db), user)
}

// The least-authority order: no elevated role first, then no management
// authority, then by id.
func TestContactIDsBoundToUser_LeastAuthorityFirst(t *testing.T) {
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID).Data
	add := func(id string, roles ...string) {
		brief := validMembershipBrief(id)
		brief.UserID, brief.Roles = "u", roles
		module.AddContact(id, brief)
	}
	add("z", const4contactus.SpaceMemberRoleMember)
	add("a", const4contactus.SpaceMemberRoleMember)
	add("contrib", const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor)
	add("owner", const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner)
	add("unbound", const4contactus.SpaceMemberRoleMember)
	module.Contacts["unbound"].UserID = ""
	require.Equal(t, []string{"a", "z", "contrib", "owner"}, contactIDsBoundToUser(module, "u"))
	require.Nil(t, contactIDsBoundToUser(module, ""))
}

// failingGetMultiTx fails the GetMulti call number failOn (1-based) and
// serves the others from the wrapped transaction.
type failingGetMultiTx struct {
	dal.ReadwriteTransaction
	calls  *int
	failOn int
}

func (tx failingGetMultiTx) GetMulti(ctx context.Context, records []record.Record) error {
	*tx.calls++
	if *tx.calls == tx.failOn {
		return errFailingGetMulti
	}
	return tx.ReadwriteTransaction.GetMulti(ctx, records)
}

var errFailingGetMulti = errors.New("simulated GetMulti failure")

// failingGetMultiDB runs read-write transactions in a failingGetMultiTx.
type failingGetMultiDB struct {
	dal.DB
	failOn int
}

func (db failingGetMultiDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, opts ...dal.TransactionOption) error {
	calls := new(int)
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, failingGetMultiTx{ReadwriteTransaction: tx, calls: calls, failOn: db.failOn})
	}, opts...)
}

// Read errors on each read of the routes' read phases fail the route.
func TestReview4_ReadErrorsFailTheRoute(t *testing.T) {
	t.Run("archive_contact: the space records", func(t *testing.T) {
		params := newValidSpaceParams(testUserID, testSpaceID)
		err := archiveContactTxWorker(context.Background(), mockDeleteTx{getMultiErr: errFailingGetMulti}, params, "c1")
		require.ErrorIs(t, err, errFailingGetMulti)
	})
	t.Run("ensure_space_member: the bound user", func(t *testing.T) {
		ctx, db := newMembershipFixture(t, true)
		require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, dal4contactus.NewContactKey(testSpaceID, membershipContactID), []update.Update{
				update.ByFieldName("userID", membershipTargetID)})
		}))
		err := EnsureSpaceMember(userCtx(failUserReads(t, ctx), membershipManagerID),
			membershipRequest(dto4contactus.SpaceMembershipByManager, ""))
		require.ErrorContains(t, err, "failed to load the bound user")
	})
	t.Run("end of membership: the other contacts bound to the user", func(t *testing.T) {
		const user = "dupuser"
		ctx, db := newRemoveMemberFixture(t)
		seedUserRecord(t, db, user, "goodc")
		seedDrifted(t, db, []string{user},
			driftedContact{id: "goodc", docUser: user, briefUser: user, roles: []string{const4contactus.SpaceMemberRoleMember}},
			driftedContact{id: "stalec", docUser: user, briefUser: user, roles: []string{const4contactus.SpaceMemberRoleMember}},
		)
		// remove_space_member reads: the space records, the contact, the user
		// records, then the other contacts bound to the user.
		ctx = facade.WithSneatDB(ctx, failingGetMultiDB{DB: db, failOn: 4})
		require.ErrorIs(t, RemoveSpaceMember(userCtx(ctx, roleGateOwnerUserID), removeMemberRequest("stalec")), errFailingGetMulti)
		require.Contains(t, readSpaceUserIDs(t, db), user)
	})
}

// A failed write of a contact whose roles were dropped fails the route.
func TestReview4_StatusWriteWithDroppedRolesFails(t *testing.T) {
	contact := dal4contactus.NewContactEntry(testSpaceID, "c1")
	fillValidContact(contact.Data)
	contact.Data.UserID = "u1"
	tx := failingUpdateTx{}
	err := writeContactsStatus(context.Background(), tx, newValidSpaceParams(testUserID, testSpaceID),
		[]contactStatusWrite{{contact: contact, rolesDropped: true}}, dbmodels.StatusArchived)
	require.ErrorContains(t, err, "failed to update contact record to set status to archived")
}

type failingUpdateTx struct{ dal.ReadwriteTransaction }

func (failingUpdateTx) Update(context.Context, *record.Key, []update.Update, ...dal.Precondition) error {
	return errors.New("simulated update failure")
}
