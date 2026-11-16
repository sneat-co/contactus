package facade4contactus

import (
	"context"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-core-modules/userus/dal4userus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// Keeping users/{uid}.spaces[spaceID].roles in step with the contact.
//
// The user's own brief of a space is a copy of the roles on that user's member
// contact, and several readers authorise from the copy alone
// (facade4spaceus CurrentSpaceAccessAuthority.AuthorizeCurrentRoles,
// dal4spaceus.ReadSpaceManagerInSession, AskStage's spaceRolesAdapter). Before
// this, update_contact, archive_contact and delete_contact changed the contact
// and never the copy, so a demoted admin stayed admin to those readers
// (sneat-go#1399 review item B3).
//
// Cost: nothing unless the contact is linked to a user (contact.userID != ""),
// and for update_contact also only when its roles actually changed. Then one
// read of users/{uid}, and one write of it only when the brief needs changing.

// getUserRecord is a seam so tests can fail the user read.
var getUserRecord = dal4userus.GetUser

// readLinkedUserOfContact reads the user a contact is linked to. It returns
// nil -- nothing to sync -- when the contact has no user, the user record does
// not exist, or the user's brief of this space is absent or was written for a
// DIFFERENT contact (membership derived from another contact is not this
// contact's to change).
//
// It only reads, so callers that touch several contacts can do all reads
// before any write, as Firestore transactions require.
func readLinkedUserOfContact(
	ctx context.Context, tx dal.ReadSession, spaceID coretypes.SpaceID, contactID, userID string,
) (*dbo4userus.UserEntry, error) {
	if userID == "" {
		return nil, nil
	}
	user := dbo4userus.NewUserEntry(userID)
	if err := getUserRecord(ctx, tx, user); err != nil {
		if record.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	brief := user.Data.GetUserSpaceInfoByID(spaceID)
	if brief == nil || brief.UserContactID != contactID {
		return nil, nil
	}
	return &user, nil
}

// writeUserSpaceRoles makes the user's brief of spaceID carry exactly roles.
//
// No roles left means no membership: a UserSpaceBrief with empty roles fails
// its own Validate, so the space entry is dropped instead, with the same
// updates remove_space_member already writes
// (updateUserRecordOnSpaceMemberRemoved).
func writeUserSpaceRoles(
	ctx context.Context, tx dal.ReadwriteTransaction, user *dbo4userus.UserEntry, spaceID coretypes.SpaceID, roles []string,
) error {
	if user == nil {
		return nil
	}
	if len(roles) == 0 {
		return txUpdate(ctx, tx, user.Record.Key(), updateUserRecordOnSpaceMemberRemoved(user.Data, spaceID))
	}
	brief := user.Data.GetUserSpaceInfoByID(spaceID)
	if slices.Equal(brief.Roles, roles) {
		return nil
	}
	brief.Roles = slices.Clone(roles)
	return txUpdate(ctx, tx, user.Record.Key(), []update.Update{
		update.ByFieldPath(update.FieldPath{"spaces", string(spaceID), "roles"}, brief.Roles),
	})
}

// syncUserSpaceRoles is read-then-write for a single contact. roles == nil
// removes the space from the linked user.
func syncUserSpaceRoles(
	ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, contactID, userID string, roles []string,
) error {
	user, err := readLinkedUserOfContact(ctx, tx, spaceID, contactID, userID)
	if err != nil {
		return err
	}
	return writeUserSpaceRoles(ctx, tx, user, spaceID, roles)
}
