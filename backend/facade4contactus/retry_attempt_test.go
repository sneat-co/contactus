package facade4contactus

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
)

// Carbon review M4 (round 2): the shared runner hands every transaction
// attempt the SAME contactus module DBO, and neither Firestore nor the memory
// adapter deletes a map entry an aborted attempt inserted when it re-reads the
// record. These run each route once aborted and once for real (checkingDB
// retry) and check the outcome the stored record must show.

func readModuleBrief(t *testing.T, db dal.DB, contactID string) bool {
	t.Helper()
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(context.Background(), module.Record))
	return module.Data.HasContact(contactID)
}

func TestRetriedAttempt_StartsFromStoredContactusRecord(t *testing.T) {
	t.Run("set_contacts_status active restores the brief", func(t *testing.T) {
		ctx, db := newRemoveMemberFixture(t)
		require.NoError(t, SetContactsStatus(userCtx(ctx, roleGateOwnerUserID),
			statusRequest(roleGateOtherContactID, dbmodels.StatusArchived)))
		require.False(t, readModuleBrief(t, db, roleGateOtherContactID))

		ctx = withCheckingDB(t, db, true)
		require.NoError(t, SetContactsStatus(userCtx(ctx, roleGateOwnerUserID),
			statusRequest(roleGateOtherContactID, dbmodels.StatusActive)))
		require.Equal(t, dbmodels.StatusActive, readContactStatus(t, db, roleGateOtherContactID))
		require.True(t, readModuleBrief(t, db, roleGateOtherContactID),
			"the retried attempt must re-add the brief the aborted one added in memory")
	})
	t.Run("update_contact rebuilds a missing brief", func(t *testing.T) {
		_, db := newRemoveMemberFixture(t)
		const briefless = "briefless"
		seedRoleGateContactWithoutBrief(t, db, briefless)
		ctx := withCheckingDB(t, db, true)
		req := setRolesRequest(briefless, nil, nil)
		req.Roles = nil
		req.Names = &person.NameFields{FirstName: "Renamed"}
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID), req)
		require.NoError(t, err)
		require.True(t, readModuleBrief(t, db, briefless),
			"the retried attempt must rebuild the brief the aborted one rebuilt in memory")
	})
	t.Run("create_contact by a user with no contact yet", func(t *testing.T) {
		_, db := newRemoveMemberFixture(t)
		const newcomer = "newcomeruser"
		// In space.userIDs (it passes the space gate) with no contact yet: the
		// userCanBeNonSpaceMember path of create_contact.
		require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, dbo4spaceus.NewSpaceKey(testSpaceID), []update.Update{
				update.ByFieldName("userIDs", []string{roleGateOwnerUserID, roleGateMemberUserID, newcomer}),
			})
		}))
		ctx := withCheckingDB(t, db, true)
		contact, err := CreateContact(userCtx(ctx, newcomer), true, createPersonRequest(newcomer))
		require.NoError(t, err, "the aborted attempt's brief must not count as an existing binding")
		require.True(t, readModuleBrief(t, db, contact.ID))
	})
}
