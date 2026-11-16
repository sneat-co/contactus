package facade4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
)

// The scenario of sneat-go#1399 review item B3: an owner grants a member
// admin, then takes it away through contactus. Readers that trust the user's
// own brief of the space -- users/{uid}.spaces[spaceID].roles -- must stop
// seeing admin. Before the fix update_contact, archive_contact and
// delete_contact wrote only the contact and the contactus space module, so the
// user brief kept [member admin] forever.

const roleAdmin = const4contactus.SpaceMemberRoleAdmin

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

// countUserRecordIO counts reads and writes of user documents for the rest of
// the test.
func countUserRecordIO(t *testing.T) (reads, writes *int) {
	t.Helper()
	reads, writes = new(int), new(int)
	origGet, origUpdate := getUserRecord, txUpdate
	t.Cleanup(func() { getUserRecord, txUpdate = origGet, origUpdate })
	getUserRecord = func(ctx context.Context, tx dal.ReadSession, user dbo4userus.UserEntry) error {
		*reads++
		return origGet(ctx, tx, user)
	}
	txUpdate = func(ctx context.Context, tx dal.ReadwriteTransaction, key *record.Key, data []update.Update, opts ...dal.Precondition) error {
		if key.Collection() == dbo4userus.UsersCollection {
			*writes++
		}
		return origUpdate(ctx, tx, key, data, opts...)
	}
	return reads, writes
}

func TestUpdateContact_DemotionSyncsUserSpaceBrief(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)

	// The grant itself must now reach the user brief too.
	_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
		setRolesRequest(roleGateMemberContactID, []string{roleAdmin}, nil))
	require.NoError(t, err)
	require.Equal(t, []string{const4contactus.SpaceMemberRoleMember, roleAdmin},
		userBriefOf(t, db, roleGateMemberUserID).Roles, "grant must reach the user brief")

	reads, writes := countUserRecordIO(t)
	_, _, _, err = UpdateContact(userCtx(ctx, roleGateOwnerUserID),
		setRolesRequest(roleGateMemberContactID, nil, []string{roleAdmin}))
	require.NoError(t, err, "owner demotes the admin")

	brief := userBriefOf(t, db, roleGateMemberUserID)
	require.NotNil(t, brief)
	require.Equal(t, []string{const4contactus.SpaceMemberRoleMember}, brief.Roles,
		"B3: users/{uid}.spaces[spaceID].roles must match the contact after demotion")
	require.NoError(t, readUserRecord(t, db, roleGateMemberUserID).Data.Validate())
	require.Equal(t, 1, *reads, "one user read per roles change")
	require.Equal(t, 1, *writes, "one user write per roles change")
}

func TestArchiveContact_RemovesSpaceFromLinkedUser(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)
	grantAdminToMember(t, ctx, db)

	reads, writes := countUserRecordIO(t)
	require.NoError(t, ArchiveContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(roleGateMemberContactID)))

	require.Nil(t, userBriefOf(t, db, roleGateMemberUserID),
		"B3: an archived member's user brief must no longer carry the space's roles")
	user := readUserRecord(t, db, roleGateMemberUserID)
	require.NotContains(t, user.Data.SpaceIDs, string(testSpaceID))
	require.NoError(t, user.Data.Validate())
	require.Equal(t, 1, *reads)
	require.Equal(t, 1, *writes)
}

func TestDeleteContact_RemovesSpaceFromLinkedUser(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)
	grantAdminToMember(t, ctx, db)

	reads, writes := countUserRecordIO(t)
	require.NoError(t, DeleteContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(roleGateMemberContactID)))

	require.Nil(t, userBriefOf(t, db, roleGateMemberUserID),
		"B3: a deleted member's user brief must no longer carry the space's roles")
	user := readUserRecord(t, db, roleGateMemberUserID)
	require.NotContains(t, user.Data.SpaceIDs, string(testSpaceID))
	require.NoError(t, user.Data.Validate())
	require.Equal(t, 1, *reads)
	require.Equal(t, 1, *writes)
}

// A contact bound to nobody costs no user read and writes no user record, on
// every route.
func TestUserSpaceRolesSync_ContactWithoutUserTouchesNoUserRecord(t *testing.T) {
	routes := map[string]func(ctx context.Context) error{
		"update": func(ctx context.Context) error {
			_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
				setRolesRequest(roleGateOtherContactID, []string{roleAdmin}, nil))
			return err
		},
		"archive": func(ctx context.Context) error {
			return ArchiveContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(roleGateOtherContactID))
		},
		"delete": func(ctx context.Context) error {
			return DeleteContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(roleGateOtherContactID))
		},
	}
	for name, run := range routes {
		t.Run(name, func(t *testing.T) {
			ctx, db := newRemoveMemberFixture(t)
			reads, writes := countUserRecordIO(t)
			require.NoError(t, run(ctx))
			require.Zero(t, *reads, "no linked user, no user read")
			require.Zero(t, *writes, "no linked user, no user write")
			require.Equal(t, []string{const4contactus.SpaceMemberRoleMember},
				userBriefOf(t, db, roleGateMemberUserID).Roles, "an unrelated user is untouched")
		})
	}
}

// A non-role edit of a linked contact does not read the user record.
func TestUpdateContact_NonRoleEditCostsNoUserRead(t *testing.T) {
	ctx, _ := newRemoveMemberFixture(t)
	reads, writes := countUserRecordIO(t)
	req := setRolesRequest(roleGateMemberContactID, nil, nil)
	req.Roles = nil
	req.Names = &person.NameFields{FirstName: "Renamed"}
	_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID), req)
	require.NoError(t, err)
	require.Zero(t, *reads)
	require.Zero(t, *writes)
}

func TestReadLinkedUserOfContact(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)
	read := func(contactID, userID string) (*dbo4userus.UserEntry, error) {
		var user *dbo4userus.UserEntry
		err := db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
			user, err = readLinkedUserOfContact(ctx, tx, testSpaceID, contactID, userID)
			return err
		})
		return user, err
	}

	t.Run("linked", func(t *testing.T) {
		user, err := read(roleGateMemberContactID, roleGateMemberUserID)
		require.NoError(t, err)
		require.NotNil(t, user)
	})
	t.Run("user record missing", func(t *testing.T) {
		user, err := read("nocontact", "nouser")
		require.NoError(t, err)
		require.Nil(t, user)
	})
	t.Run("user brief points at another contact", func(t *testing.T) {
		user, err := read(roleGateOtherContactID, roleGateMemberUserID)
		require.NoError(t, err)
		require.Nil(t, user, "membership derived from a different contact is not ours to change")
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
	})
	t.Run("read error", func(t *testing.T) {
		orig := getUserRecord
		defer func() { getUserRecord = orig }()
		getUserRecord = func(context.Context, dal.ReadSession, dbo4userus.UserEntry) error {
			return errors.New("simulated user read failure")
		}
		_, err := read(roleGateMemberContactID, roleGateMemberUserID)
		require.ErrorContains(t, err, "simulated user read failure")
	})
}

func TestWriteUserSpaceRoles(t *testing.T) {
	newUser := func(roles ...string) *dbo4userus.UserEntry {
		user := dbo4userus.NewUserEntry(roleGateMemberUserID)
		user.Data.Spaces = map[string]*dbo4userus.UserSpaceBrief{
			string(testSpaceID): {UserContactID: roleGateMemberContactID, Roles: roles},
		}
		user.Data.SpaceIDs = []string{string(testSpaceID)}
		return &user
	}
	capture := func(t *testing.T, err error) *[][]update.Update {
		t.Helper()
		var calls [][]update.Update
		orig := txUpdate
		t.Cleanup(func() { txUpdate = orig })
		txUpdate = func(_ context.Context, _ dal.ReadwriteTransaction, _ *record.Key, data []update.Update, _ ...dal.Precondition) error {
			calls = append(calls, data)
			return err
		}
		return &calls
	}
	member := const4contactus.SpaceMemberRoleMember

	t.Run("nil user writes nothing", func(t *testing.T) {
		calls := capture(t, nil)
		require.NoError(t, writeUserSpaceRoles(context.Background(), nil, nil, testSpaceID, []string{member}))
		require.Empty(t, *calls)
	})
	t.Run("roles already equal writes nothing", func(t *testing.T) {
		calls := capture(t, nil)
		require.NoError(t, writeUserSpaceRoles(context.Background(), nil, newUser(member), testSpaceID, []string{member}))
		require.Empty(t, *calls)
	})
	t.Run("changed roles write one leaf", func(t *testing.T) {
		calls := capture(t, nil)
		roles := []string{member}
		user := newUser(member, roleAdmin)
		require.NoError(t, writeUserSpaceRoles(context.Background(), nil, user, testSpaceID, roles))
		require.Len(t, *calls, 1)
		require.Len(t, (*calls)[0], 1)
		require.Equal(t, update.FieldPath{"spaces", string(testSpaceID), "roles"}, (*calls)[0][0].FieldPath())
		roles[0] = "mutated"
		require.Equal(t, []string{member}, user.Data.Spaces[string(testSpaceID)].Roles, "roles are copied, not aliased")
	})
	t.Run("no roles left removes the space entry", func(t *testing.T) {
		calls := capture(t, nil)
		user := newUser(roleAdmin)
		require.NoError(t, writeUserSpaceRoles(context.Background(), nil, user, testSpaceID, nil))
		require.Len(t, *calls, 1)
		require.NotContains(t, user.Data.Spaces, string(testSpaceID))
		require.NotContains(t, user.Data.SpaceIDs, string(testSpaceID))
	})
	t.Run("write error", func(t *testing.T) {
		capture(t, errors.New("simulated user write failure"))
		err := writeUserSpaceRoles(context.Background(), nil, newUser(roleAdmin), testSpaceID, []string{member})
		require.ErrorContains(t, err, "simulated user write failure")
	})
}

// Read errors on the user record surface from every route.
func TestUserSpaceRolesSync_ReadErrorFailsEachRoute(t *testing.T) {
	routes := map[string]func(ctx context.Context) error{
		"update": func(ctx context.Context) error {
			_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
				setRolesRequest(roleGateMemberContactID, []string{roleAdmin}, nil))
			return err
		},
		"archive": func(ctx context.Context) error {
			return ArchiveContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(roleGateMemberContactID))
		},
		"delete": func(ctx context.Context) error {
			return DeleteContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(roleGateMemberContactID))
		},
	}
	for name, run := range routes {
		t.Run(name, func(t *testing.T) {
			ctx, _ := newRemoveMemberFixture(t)
			orig := getUserRecord
			t.Cleanup(func() { getUserRecord = orig })
			getUserRecord = func(context.Context, dal.ReadSession, dbo4userus.UserEntry) error {
				return errors.New("simulated user read failure")
			}
			require.ErrorContains(t, run(ctx), "simulated user read failure")
		})
	}
}

// Write errors on the user record surface from delete, which writes after its
// own bulk update rather than through syncUserSpaceRoles.
func TestDeleteContact_UserWriteErrorFails(t *testing.T) {
	ctx, _ := newRemoveMemberFixture(t)
	orig := txUpdate
	t.Cleanup(func() { txUpdate = orig })
	txUpdate = func(ctx context.Context, tx dal.ReadwriteTransaction, key *record.Key, data []update.Update, opts ...dal.Precondition) error {
		if key.Collection() == dbo4userus.UsersCollection {
			return errors.New("simulated user write failure")
		}
		return orig(ctx, tx, key, data, opts...)
	}
	err := DeleteContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(roleGateMemberContactID))
	require.ErrorContains(t, err, "simulated user write failure")
}
