package facade4contactus

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	eventdal "github.com/sneat-co/sneat-ext-contracts/contactus/dal4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// Route-level tests for the ways a membership ends other than
// remove_space_member: the child cascades of delete_contact and
// set_contacts_status (Carbon review B2).

// seedBoundContact adds to a newRemoveMemberFixture space one more contact
// bound to a new user: the contact document, its brief in the contactus module
// record, the uid in space.userIDs and the module's userIDs, and the user's own
// brief of the space carrying userRoles.
func seedBoundContact(t *testing.T, db dal.DB, userID, contactID string, contactRoles, userRoles []string) {
	t.Helper()
	brief := &briefs4contactus.ContactBrief{
		Type:     briefs4contactus.ContactTypePerson,
		Gender:   dbmodels.GenderUnknown,
		AgeGroup: dbmodels.AgeGroupAdult,
		Names:    &person.NameFields{FirstName: "Contact " + contactID},
	}
	brief.UserID, brief.Joined, brief.Roles = userID, true, slices.Clone(contactRoles)
	contact := dal4contactus.NewContactEntry(testSpaceID, contactID)
	contact.Data.ContactBrief = *brief
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.CreatedAt, contact.Data.CreatedBy = time.Now(), roleGateOwnerUserID
	contact.Data.CountryID = with.UnknownCountryID
	require.NoError(t, contact.Data.Validate())

	seedUserRecord(t, db, userID, contactID)
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		space := dbo4spaceus.NewSpaceEntry(testSpaceID)
		module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
		if err := tx.GetMulti(ctx, []record.Record{space.Record, module.Record}); err != nil {
			return err
		}
		if err := tx.Insert(ctx, contact.Record); err != nil {
			return err
		}
		if err := tx.Update(ctx, space.Key, []update.Update{
			update.ByFieldName("userIDs", append(space.Data.UserIDs, userID)),
		}); err != nil {
			return err
		}
		if err := tx.Update(ctx, module.Key, []update.Update{
			update.ByFieldName("userIDs", append(module.Data.UserIDs, userID)),
			update.ByFieldPath(update.FieldPath{"contacts", contactID}, brief),
		}); err != nil {
			return err
		}
		return tx.Update(ctx, dbo4userus.NewUserKey(userID), []update.Update{
			update.ByFieldPath(update.FieldPath{"spaces", string(testSpaceID), "roles"}, userRoles),
		})
	}))
}

// relateAsChildren records childIDs as "child" related contacts of parentID,
// under the given space's key prefix, as updateParentContact does.
func relateAsChildren(t *testing.T, db dal.DB, parentID string, keySpaceID string, childIDs ...string) {
	t.Helper()
	updates := make([]update.Update, 0, len(childIDs))
	for _, childID := range childIDs {
		child := &briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson}
		child.RelatedAs = RelatedAsChild
		updates = append(updates, update.ByFieldPath(update.FieldPath{"contacts", keySpaceID + "_" + childID}, child))
	}
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4contactus.NewContactKey(testSpaceID, parentID), updates)
	}))
}

// cascadeRoutes end the membership of a contact AND of its child cascade.
var cascadeRoutes = map[string]func(ctx context.Context, contactID string) error{
	"delete_contact":               endMembershipRoutes["delete_contact"],
	"set_contacts_status archived": endMembershipRoutes["set_contacts_status archived"],
	"set_contacts_status deleted":  endMembershipRoutes["set_contacts_status deleted"],
}

const (
	childUser1, childContact1 = "childuser1", "childcontact1"
	childUser2, childContact2 = "childuser2", "childcontact2"
)

var memberAdmin = []string{const4contactus.SpaceMemberRoleMember, roleAdmin}

// Carbon review B2: a parent with TWO bound child contacts. Before the
// GetRelatedContacts fix only one sibling was returned, so the other child's
// user kept the space and its admin brief.
func TestCascade_EndsMembershipOfEveryBoundChild(t *testing.T) {
	for name, run := range cascadeRoutes {
		t.Run(name, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			seedBoundContact(t, db, childUser1, childContact1, memberAdmin, memberAdmin)
			seedBoundContact(t, db, childUser2, childContact2, memberAdmin, memberAdmin)
			relateAsChildren(t, db, roleGateOtherContactID, string(testSpaceID), childContact1, childContact2)
			ctx := withCheckingDB(t, db, true)

			require.NoError(t, run(ctx, roleGateOtherContactID))

			for _, userID := range []string{childUser1, childUser2} {
				require.Nil(t, userBriefOf(t, db, userID), "%s must lose the space", userID)
				require.NoError(t, readUserRecord(t, db, userID).Data.Validate())
				require.NotContains(t, readSpaceUserIDs(t, db), userID)
				require.NotContains(t, readContactusModuleUserIDs(t, db), userID)
				requireNoBoundAuthority(t, db, userID)
			}
			// Carbon review B3: the children's briefs leave the module record
			// too, not only the parent's.
			module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
			require.NoError(t, db.Get(context.Background(), module.Record))
			require.NotContains(t, module.Data.Contacts, childContact1)
			require.NotContains(t, module.Data.Contacts, childContact2)
			require.ElementsMatch(t, []string{roleGateOwnerUserID, roleGateMemberUserID}, readSpaceUserIDs(t, db))
		})
	}
}

// Carbon review B2: a related-contact key of ANOTHER space whose contact ID
// happens to be the member's contact in this space is ignored; the member
// keeps the space.
func TestCascade_IgnoresChildKeyOfAnotherSpace(t *testing.T) {
	for name, run := range cascadeRoutes {
		t.Run(name, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			relateAsChildren(t, db, roleGateOtherContactID, "otherspace", roleGateMemberContactID)
			ctx := withCheckingDB(t, db, true)

			require.NoError(t, run(ctx, roleGateOtherContactID))

			brief := userBriefOf(t, db, roleGateMemberUserID)
			require.NotNil(t, brief, "the member keeps the space")
			require.Equal(t, []string{const4contactus.SpaceMemberRoleMember}, brief.Roles, "the member is untouched")
			require.Contains(t, readSpaceUserIDs(t, db), roleGateMemberUserID)
			require.Equal(t, dbmodels.StatusActive, readRoleGateContact(t, db, roleGateMemberContactID).Data.Status)
		})
	}
}

// writeCountingDB counts every write issued inside its read-write
// transactions, so a refused request can be shown to have written NOTHING,
// not merely to have been rolled back.
type writeCountingDB struct {
	dal.DB
	writes *int
}

type writeCountingTx struct {
	dal.ReadwriteTransaction
	writes *int
}

func (db writeCountingDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, writeCountingTx{ReadwriteTransaction: tx, writes: db.writes})
	}, opts...)
}

func (tx writeCountingTx) Set(ctx context.Context, r record.Record) error {
	*tx.writes++
	return tx.ReadwriteTransaction.Set(ctx, r)
}

func (tx writeCountingTx) SetMulti(ctx context.Context, records []record.Record) error {
	*tx.writes++
	return tx.ReadwriteTransaction.SetMulti(ctx, records)
}

func (tx writeCountingTx) Delete(ctx context.Context, key *record.Key) error {
	*tx.writes++
	return tx.ReadwriteTransaction.Delete(ctx, key)
}

func (tx writeCountingTx) DeleteMulti(ctx context.Context, keys []*record.Key) error {
	*tx.writes++
	return tx.ReadwriteTransaction.DeleteMulti(ctx, keys)
}

func (tx writeCountingTx) Update(ctx context.Context, key *record.Key, updates []update.Update, opts ...dal.Precondition) error {
	*tx.writes++
	return tx.ReadwriteTransaction.Update(ctx, key, updates, opts...)
}

func (tx writeCountingTx) UpdateRecord(ctx context.Context, r record.Record, updates []update.Update, opts ...dal.Precondition) error {
	*tx.writes++
	return tx.ReadwriteTransaction.UpdateRecord(ctx, r, updates, opts...)
}

func (tx writeCountingTx) UpdateMulti(ctx context.Context, keys []*record.Key, updates []update.Update, opts ...dal.Precondition) error {
	*tx.writes++
	return tx.ReadwriteTransaction.UpdateMulti(ctx, keys, updates, opts...)
}

func (tx writeCountingTx) Insert(ctx context.Context, r record.Record, opts ...dal.InsertOption) error {
	*tx.writes++
	return tx.ReadwriteTransaction.Insert(ctx, r, opts...)
}

func (tx writeCountingTx) InsertMulti(ctx context.Context, records []record.Record, opts ...dal.InsertOption) error {
	*tx.writes++
	return tx.ReadwriteTransaction.InsertMulti(ctx, records, opts...)
}

const member2User, member2Contact = "member2user", "member2contact"

// endMembershipRoutesAs are the membership-ending routes, run by callerUserID.
func endMembershipRoutesAs(callerUserID string) map[string]func(ctx context.Context, contactID string) error {
	updateRoles := func(add, remove []string) func(ctx context.Context, contactID string) error {
		return func(ctx context.Context, contactID string) error {
			_, _, _, err := UpdateContact(userCtx(ctx, callerUserID), setRolesRequest(contactID, add, remove))
			return err
		}
	}
	return map[string]func(ctx context.Context, contactID string) error{
		"exclude":   updateRoles([]string{const4contactus.SpaceMemberRoleExcluded}, nil),
		"ex-member": updateRoles([]string{const4contactus.SpaceMemberRoleExMember}, nil),
		"archive_contact": func(ctx context.Context, contactID string) error {
			return ArchiveContact(userCtx(ctx, callerUserID), archiveRequest(contactID))
		},
		"delete_contact": func(ctx context.Context, contactID string) error {
			return DeleteContact(userCtx(ctx, callerUserID), archiveRequest(contactID))
		},
		"set_contacts_status archived": func(ctx context.Context, contactID string) error {
			return SetContactsStatus(userCtx(ctx, callerUserID), statusRequest(contactID, dbmodels.StatusArchived))
		},
		"set_contacts_status deleted": func(ctx context.Context, contactID string) error {
			return SetContactsStatus(userCtx(ctx, callerUserID), statusRequest(contactID, dbmodels.StatusDeleted))
		},
	}
}

// requireUntouched asserts the target user kept the space with these roles
// and its contact kept its status and roles.
func requireUntouched(t *testing.T, db dal.DB, userID, contactID string, userRoles, roles []string) {
	t.Helper()
	brief := userBriefOf(t, db, userID)
	require.NotNil(t, brief, "%s keeps the space", userID)
	require.Equal(t, userRoles, brief.Roles)
	require.Contains(t, readSpaceUserIDs(t, db), userID)
	require.Contains(t, readContactusModuleUserIDs(t, db), userID)
	contact := readRoleGateContact(t, db, contactID)
	require.Equal(t, dbmodels.StatusActive, contact.Data.Status)
	require.Equal(t, roles, contact.Data.Roles)
}

// Deepseek B1 / Carbon B1: an ordinary member may not end another member's
// membership, nor the owner's, on any route. Refused with ErrForbidden and
// nothing written.
func TestEndMembership_PlainMemberCannotEndAnotherMembership(t *testing.T) {
	member := []string{const4contactus.SpaceMemberRoleMember}
	spectator := []string{const4contactus.SpaceMemberRoleSpectator}
	type target struct{ userID, contactID string }
	targets := map[string]target{
		"another member": {member2User, member2Contact},
		"the owner":      {roleGateOwnerUserID, roleGateOwnerContactID},
	}
	routes := endMembershipRoutesAs(roleGateMemberUserID)
	// Leaving no roles: possible only on a contact whose every role an
	// ordinary member may remove, so only against another member.
	routes["no roles left"] = func(ctx context.Context, contactID string) error {
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateMemberUserID),
			setRolesRequest(contactID, nil, []string{const4contactus.SpaceMemberRoleSpectator}))
		return err
	}
	for targetName, target := range targets {
		for routeName, run := range routes {
			if routeName == "no roles left" && target.userID == roleGateOwnerUserID {
				continue
			}
			t.Run(routeName+" against "+targetName, func(t *testing.T) {
				_, db := newRemoveMemberFixture(t)
				roles := member
				if routeName == "no roles left" {
					roles = spectator
				}
				seedBoundContact(t, db, member2User, member2Contact, roles, roles)
				userRoles := roles
				if target.userID == roleGateOwnerUserID {
					// The fixture's owner user brief says [member]; the contact
					// says [member owner].
					userRoles = member
					roles = []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner}
				}
				writes := new(int)
				ctx := facade.WithSneatDB(context.Background(), writeCountingDB{DB: db, writes: writes})

				err := run(ctx, target.contactID)
				require.ErrorIs(t, err, facade.ErrForbidden)
				require.Zero(t, *writes, "a refused membership end writes nothing")
				requireUntouched(t, db, target.userID, target.contactID, userRoles, roles)
			})
		}
	}
}

// The gate keeps the self branch: a member may still end their OWN
// membership on every route ("leave the space").
func TestEndMembership_MemberMayEndOwnMembership(t *testing.T) {
	for name, run := range endMembershipRoutesAs(roleGateMemberUserID) {
		t.Run(name, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			ctx := withCheckingDB(t, db, false)
			require.NoError(t, run(ctx, roleGateMemberContactID))
			requireMemberLostSpace(t, db)
		})
	}
}

// requireNoBoundAuthority asserts the contactus module record gives userID no
// authority: no brief bound to userID holds an authority-conferring role.
//
// This is the state facade4invitus reads when it re-checks an elevated invite
// at claim time (validateClaimedMemberRoleStillGrantable, in
// sneat-core-modules): it resolves the inviter's uid to the briefs bound to it
// in this record and refuses unless that brief still holds owner, admin or
// creator. The claim itself lives in sneat-core-modules and needs invite
// records this repository does not create, so the test pins its input: with
// no bound brief, or none elevated, the ex-admin's earlier owner/admin invite
// is refused.
func requireNoBoundAuthority(t *testing.T, db dal.DB, userID string) {
	t.Helper()
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(context.Background(), module.Record))
	for id, brief := range module.Data.Contacts {
		if brief.UserID != userID {
			continue
		}
		require.False(t, facade4invitus.HasSpaceManagementAuthority(brief.Roles),
			"brief %s is still bound to %s with authority %v", id, userID, brief.Roles)
		require.False(t, facade4invitus.HasElevatedSpaceMemberRole(brief.Roles))
	}
}

// Carbon review B3: once an ex-admin's membership ends, on any route, the
// module record keeps no elevated brief bound to them, the contact keeps no
// authority-conferring role, the authority epoch has rotated and its event
// was written.
func TestEndMembership_LeavesNoAuthorityBehind(t *testing.T) {
	for name, run := range endMembershipRoutes {
		t.Run(name, func(t *testing.T) {
			ctx, db := newRemoveMemberFixture(t)
			grantAdminToMember(t, ctx, db)
			before := readRoleGateContact(t, db, roleGateMemberContactID).Data.ContactBase
			ctx = withCheckingDB(t, db, false)

			require.NoError(t, run(ctx, roleGateMemberContactID))

			requireMemberLostSpace(t, db)
			requireNoBoundAuthority(t, db, roleGateMemberUserID)
			after := readRoleGateContact(t, db, roleGateMemberContactID).Data.ContactBase
			// Every route strips the roles from the surviving document too:
			// the routes that keep the brief through dropAuthorityRoles, the
			// delete/status routes, which remove the brief, through
			// rolesAfterMembershipEnd.
			require.False(t, facade4invitus.HasSpaceManagementAuthority(after.Roles),
				"the contact document keeps no authority either: %v", after.Roles)
			require.NotEqual(t, before.MembershipGeneration, after.MembershipGeneration, "membership epoch rotates")
			require.NotEqual(t, before.BindingGeneration, after.BindingGeneration, "binding epoch rotates")
			event, err := eventdal.NewAuthorityEventRecord(contract4contactus.ContactAuthorityEvent{V: 1,
				SpaceID: string(testSpaceID), ContactID: roleGateMemberContactID, UserID: after.UserID,
				MembershipGeneration: after.MembershipGeneration, BindingGeneration: after.BindingGeneration,
				Status: string(after.Status), Member: slices.Contains(after.Roles, const4contactus.SpaceMemberRoleMember),
				ObservedAt: time.Now().UTC()})
			require.NoError(t, err)
			require.NoError(t, db.Get(context.Background(), event), "the authority event of the new epoch exists")
		})
	}
}

// Carbon review B3: a contact that kept its brief after an earlier exclusion
// must not get its authority back on the next edit: update_contact rebuilds a
// missing brief from the contact DOCUMENT, so the roles are stripped there
// too.
func TestEndMembership_LaterEditRestoresNoAuthority(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)
	grantAdminToMember(t, ctx, db)
	require.NoError(t, endMembershipRoutes["exclude"](ctx, roleGateMemberContactID))
	req := setRolesRequest(roleGateMemberContactID, nil, nil)
	req.Roles = nil
	req.Names = &person.NameFields{FirstName: "Renamed"}
	_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID), req)
	require.NoError(t, err)
	_, _, _, err = UpdateContact(userCtx(ctx, roleGateOwnerUserID),
		setRolesRequest(roleGateMemberContactID, nil, []string{const4contactus.SpaceMemberRoleExcluded}))
	require.NoError(t, err)
	requireNoBoundAuthority(t, db, roleGateMemberUserID)
	require.Nil(t, userBriefOf(t, db, roleGateMemberUserID), "removing excluded does not restore access")
}

// setMembershipContactRoles overwrites the membership fixture's target
// contact roles, on the document and its brief.
func setMembershipContactRoles(t *testing.T, db dal.DB, roles ...string) {
	t.Helper()
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Update(ctx, dal4contactus.NewContactKey(testSpaceID, membershipContactID),
			[]update.Update{update.ByFieldName("roles", roles)}); err != nil {
			return err
		}
		return tx.Update(ctx, dbo4spaceus.NewSpaceModuleKey(testSpaceID, const4contactus.ExtensionID),
			[]update.Update{update.ByFieldPath(contactBriefFieldPath(membershipContactID, "roles"), roles)})
	}))
}

func membershipTargetBrief(t *testing.T, db dal.DB) *dbo4userus.UserSpaceBrief {
	t.Helper()
	user := dbo4userus.NewUserEntry(membershipTargetID)
	require.NoError(t, db.Get(context.Background(), user.Record))
	require.NoError(t, user.Data.Validate())
	return user.Data.GetUserSpaceInfoByID(testSpaceID)
}

// Carbon review M4: ensure_space_member leaves the user record's roles equal
// to the contact's well-known roles, however the contact got them.
func TestEnsureSpaceMember_UserRolesFollowTheContact(t *testing.T) {
	selfJoin := membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)

	t.Run("binding a pre-promoted contact", func(t *testing.T) {
		ctx, db := newMembershipFixture(t, true)
		setMembershipContactRoles(t, db, roleAdmin, productRole)
		require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), selfJoin))
		require.Equal(t, []string{roleAdmin, const4contactus.SpaceMemberRoleMember}, membershipTargetBrief(t, db).Roles)
	})
	t.Run("re-ensuring drops a stale brief role", func(t *testing.T) {
		ctx, db := newMembershipFixture(t, true)
		require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), selfJoin))
		require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, dbo4userus.NewUserKey(membershipTargetID), []update.Update{
				update.ByFieldPath(update.FieldPath{"spaces", string(testSpaceID), "roles"}, memberAdmin),
			})
		}))
		require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), selfJoin))
		require.Equal(t, []string{const4contactus.SpaceMemberRoleMember}, membershipTargetBrief(t, db).Roles)
	})
	t.Run("manager admits an already bound contact without member", func(t *testing.T) {
		// A user admitted through an invite granting "admin" holds [admin]
		// and no "member" (facade4invitus ClaimPersonalInvite).
		ctx, db := newMembershipFixture(t, true)
		require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), selfJoin))
		setMembershipContactRoles(t, db, roleAdmin)
		require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, dbo4userus.NewUserKey(membershipTargetID), []update.Update{
				update.ByFieldPath(update.FieldPath{"spaces", string(testSpaceID), "roles"}, []string{roleAdmin}),
			})
		}))
		require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipManagerID),
			membershipRequest(dto4contactus.SpaceMembershipByManager, "")))
		require.Equal(t, []string{roleAdmin, const4contactus.SpaceMemberRoleMember}, readMembershipContact(t, db).Data.Roles)
		require.Equal(t, []string{roleAdmin, const4contactus.SpaceMemberRoleMember}, membershipTargetBrief(t, db).Roles)
	})
	for _, role := range []string{const4contactus.SpaceMemberRoleExcluded, const4contactus.SpaceMemberRoleExMember} {
		t.Run("refuses an "+role+" contact", func(t *testing.T) {
			ctx, db := newMembershipFixture(t, true)
			setMembershipContactRoles(t, db, role)
			writes := new(int)
			ctx = facade.WithSneatDB(ctx, writeCountingDB{DB: db, writes: writes})
			err := EnsureSpaceMember(userCtx(ctx, membershipTargetID), selfJoin)
			require.ErrorIs(t, err, facade.ErrBadRequest)
			require.Zero(t, *writes)
			require.Nil(t, membershipTargetBrief(t, db))
			require.NotContains(t, readMembershipSpace(t, db).Data.UserIDs, membershipTargetID)
		})
	}
}

// Carbon review minor 6: update_contact ending a membership by leaving NO
// role, through the route. A user admitted by an "admin" invite holds [admin]
// and no "member"; removing admin leaves nothing.
func TestUpdateContact_NoRoleLeftEndsMembership(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedBoundContact(t, db, member2User, member2Contact, []string{roleAdmin}, []string{roleAdmin})
	ctx := withCheckingDB(t, db, true)
	_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
		setRolesRequest(member2Contact, nil, []string{roleAdmin}))
	require.NoError(t, err)
	require.Nil(t, userBriefOf(t, db, member2User))
	require.NoError(t, readUserRecord(t, db, member2User).Data.Validate())
	require.NotContains(t, readSpaceUserIDs(t, db), member2User)
	require.NotContains(t, readContactusModuleUserIDs(t, db), member2User)
}

// Carbon review minor 6: a cascade or a multi-contact request that would
// remove every remaining user is refused as a whole, and nothing is written.
func TestEndMembership_CascadeAndBulkRefuseToEmptyTheSpace(t *testing.T) {
	both := []string{roleGateOwnerContactID, roleGateMemberContactID}
	cases := map[string]func(ctx context.Context, db dal.DB) error{
		"delete_contact cascade": func(ctx context.Context, db dal.DB) error {
			relateAsChildren(t, db, roleGateOtherContactID, string(testSpaceID), both...)
			return DeleteContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(roleGateOtherContactID))
		},
		"set_contacts_status cascade": func(ctx context.Context, db dal.DB) error {
			relateAsChildren(t, db, roleGateOtherContactID, string(testSpaceID), both...)
			return SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(roleGateOtherContactID, dbmodels.StatusArchived))
		},
		"set_contacts_status two contacts": func(ctx context.Context, _ dal.DB) error {
			request := statusRequest(roleGateOwnerContactID, dbmodels.StatusDeleted)
			request.ContactIDs = both
			return SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), request)
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			writes := new(int)
			ctx := facade.WithSneatDB(context.Background(), writeCountingDB{DB: db, writes: writes})
			err := run(ctx, db)
			require.ErrorIs(t, err, facade.ErrBadRequest)
			require.ErrorContains(t, err, "the last member cannot leave the space")
			require.Zero(t, *writes)
			require.ElementsMatch(t, []string{roleGateOwnerUserID, roleGateMemberUserID}, readSpaceUserIDs(t, db))
			require.NotNil(t, userBriefOf(t, db, roleGateOwnerUserID))
			require.NotNil(t, userBriefOf(t, db, roleGateMemberUserID))
		})
	}
}

// A contact reachable twice in a delete cascade (a "diamond": the parent's
// child is also its grandchild) is deleted, and its brief removed, once: the
// checking DB fails on a duplicate field path.
func TestDeleteContact_DiamondCascadeHandlesEachContactOnce(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedBoundContact(t, db, childUser1, childContact1, memberAdmin, memberAdmin)
	seedBoundContact(t, db, childUser2, childContact2, memberAdmin, memberAdmin)
	relateAsChildren(t, db, roleGateOtherContactID, string(testSpaceID), childContact1, childContact2)
	relateAsChildren(t, db, childContact1, string(testSpaceID), childContact2)
	ctx := withCheckingDB(t, db, false)

	require.NoError(t, DeleteContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(roleGateOtherContactID)))
	for _, userID := range []string{childUser1, childUser2} {
		require.Nil(t, userBriefOf(t, db, userID))
	}
	require.Equal(t, dbmodels.StatusDeleted, readRoleGateContact(t, db, childContact2).Data.Status)
}

// dropAuthorityRoles on a contact that has no brief in the module record
// (drift) strips the document and queues nothing for the module.
func TestDropAuthorityRoles_ContactWithoutBrief(t *testing.T) {
	params := dal4contactus.NewContactWorkerParams(
		dal4contactus.NewContactusSpaceWorkerParams(facade.NewUserContext(roleGateOwnerUserID), testSpaceID), "nobrief")
	params.Contact.Data.Roles = []string{const4contactus.SpaceMemberRoleMember, roleAdmin, const4contactus.SpaceMemberRoleExcluded}
	params.ContactUpdates = []update.Update{update.ByFieldName("roles", params.Contact.Data.Roles)}
	dropAuthorityRoles(params)
	require.Equal(t, []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleExcluded}, params.Contact.Data.Roles)
	require.Len(t, params.ContactUpdates, 1, "re-queued, not queued twice")
	require.Equal(t, params.Contact.Data.Roles, params.ContactUpdates[0].Value())
	require.Empty(t, params.SpaceModuleUpdates)
}

// Reactivation gap: delete_contact, set_contacts_status archived/deleted and
// remove_space_member delete the brief but kept the authority-conferring roles
// on the contact DOCUMENT, which stays (delete_contact is a soft delete: it sets
// status "deleted"). Reactivating the contact (set_contacts_status active) or
// editing it (update_contact rebuilds a missing brief from the document) then
// put back a brief bound to the ex-admin holding admin -- the state the
// invite-claim re-check reads, so an elevated invite they created earlier
// became claimable again. Access itself must still not come back.
func TestEndMembership_ReactivationRestoresNoAuthority(t *testing.T) {
	ends := map[string]func(ctx context.Context, contactID string) error{
		"delete_contact":               endMembershipRoutes["delete_contact"],
		"set_contacts_status archived": endMembershipRoutes["set_contacts_status archived"],
		"set_contacts_status deleted":  endMembershipRoutes["set_contacts_status deleted"],
		"remove_space_member": func(ctx context.Context, contactID string) error {
			return RemoveSpaceMember(userCtx(ctx, roleGateOwnerUserID), removeMemberRequest(contactID))
		},
	}
	thens := map[string]func(ctx context.Context, contactID string) error{
		"reactivate": func(ctx context.Context, contactID string) error {
			return SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(contactID, dbmodels.StatusActive))
		},
		"edit": func(ctx context.Context, contactID string) error {
			req := setRolesRequest(contactID, nil, nil)
			req.Roles = nil
			req.Names = &person.NameFields{FirstName: "Renamed"}
			_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID), req)
			return err
		},
	}
	for endName, end := range ends {
		for thenName, then := range thens {
			t.Run(endName+" then "+thenName, func(t *testing.T) {
				ctx, db := newRemoveMemberFixture(t)
				grantAdminToMember(t, ctx, db)
				ctx = withCheckingDB(t, db, true)

				require.NoError(t, end(ctx, roleGateMemberContactID))
				contact := readRoleGateContact(t, db, roleGateMemberContactID)
				require.False(t, facade4invitus.HasSpaceManagementAuthority(contact.Data.Roles),
					"the surviving contact document keeps no authority: %v", contact.Data.Roles)

				require.NoError(t, then(ctx, roleGateMemberContactID))
				if thenName == "reactivate" {
					require.True(t, readModuleBrief(t, db, roleGateMemberContactID),
						"a reactivated contact is back in the roster, retried or not")
				}
				requireNoBoundAuthority(t, db, roleGateMemberUserID)
				contact = readRoleGateContact(t, db, roleGateMemberContactID)
				require.False(t, facade4invitus.HasSpaceManagementAuthority(contact.Data.Roles),
					"the contact document keeps no authority: %v", contact.Data.Roles)
				require.Nil(t, userBriefOf(t, db, roleGateMemberUserID), "access does not come back")
				require.NotContains(t, readSpaceUserIDs(t, db), roleGateMemberUserID)
			})
		}
	}
}

// A failed write of a stripped contact is returned, and no other contact is
// written after it.
func TestUpdateContactsEndingMembership_UpdateFails(t *testing.T) {
	contact := dal4contactus.NewContactEntry(testSpaceID, roleGateMemberContactID)
	contact.Data.UserID = roleGateMemberUserID
	contact.Data.Roles = []string{const4contactus.SpaceMemberRoleMember, roleAdmin}
	err := updateContactsEndingMembership(context.Background(), mockFailUpdateTx{}, []dal4contactus.ContactEntry{contact},
		[]update.Update{update.ByFieldName("status", dbmodels.StatusDeleted)})
	require.ErrorContains(t, err, "tx update failed")
}

// Only a document bound to a user is stripped: an unbound contact's roles
// name no inviter the claim check could resolve.
func TestRolesAfterMembershipEnd(t *testing.T) {
	contact := dal4contactus.NewContactEntry(testSpaceID, roleGateMemberContactID)
	contact.Data.Roles = []string{const4contactus.SpaceMemberRoleMember, roleAdmin}
	_, strip := rolesAfterMembershipEnd(contact.Data)
	require.False(t, strip, "unbound")
	contact.Data.UserID = roleGateMemberUserID
	roles, strip := rolesAfterMembershipEnd(contact.Data)
	require.True(t, strip)
	require.Equal(t, []string{const4contactus.SpaceMemberRoleMember}, roles)
	require.Equal(t, []string{const4contactus.SpaceMemberRoleMember, roleAdmin}, contact.Data.Roles, "input untouched")
	contact.Data.Roles = roles
	_, strip = rolesAfterMembershipEnd(contact.Data)
	require.False(t, strip, "nothing left to strip")
}
