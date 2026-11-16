package facade4contactus

import (
	"context"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/userus/dal4userus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/strongo/slice"
)

// Keeping users/{uid}.spaces[spaceID] in step with the contact it was
// written for.
//
// The user's own brief of a space copies the roles on that user's member
// contact, and several readers authorise from the copy alone
// (facade4spaceus CurrentSpaceAccessAuthority.AuthorizeCurrentRoles,
// dal4spaceus.ReadSpaceManagerInSession, AskStage's spaceRolesAdapter). Before
// this file, update_contact, archive_contact, delete_contact and
// set_contacts_status changed the contact and never the copy, so a demoted or
// removed admin stayed admin to those readers (sneat-go#1399 review item B3).
//
// Two outcomes, both in the transaction that writes the contact:
//   - roles changed and the contact is still a member: spaces.<id>.roles is set
//     to the contact's roles (one leaf update).
//   - membership ended (archive, delete, status archived/deleted, an
//     "excluded"/"ex-member" role, or no roles left): exactly what
//     remove_space_member does to access -- the space is dropped from the user
//     record (updateUserRecordOnSpaceMemberRemoved) and the user from
//     space.userIDs and the contactus module's userIDs, refusing to empty the
//     space (refuseEmptyingSpace). It is authorised per contact exactly as
//     remove_space_member is (authorizeMembershipChange): the caller manages
//     membership, or the contact is the caller's own.
//
// Cost: nothing unless the contact is bound to a user, and for update_contact
// only when its roles actually changed. Then one read of users/{uid}, plus one
// write of it when the brief needs changing.

// getUserRecord is a seam so tests can fail the user read.
var getUserRecord = dal4userus.GetUser

// readLinkedUserOfContact reads the user a contact is bound to. It returns
// nil -- nothing to sync -- when the contact has no user, the user record does
// not exist, or the user's brief of this space is absent or was written for a
// DIFFERENT contact (membership derived from another contact is not this
// contact's to change).
//
// It only reads, so callers that touch several contacts can do every read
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

// membershipEnded reports whether a contact with these roles no longer
// confers any standing in the space.
func membershipEnded(roles []string) bool {
	return len(roles) == 0 ||
		slices.Contains(roles, const4contactus.SpaceMemberRoleExcluded) ||
		slices.Contains(roles, const4contactus.SpaceMemberRoleExMember)
}

// syncUserSpaceRoles is the single-contact read-then-write used by
// update_contact and archive_contact for params.Contact. roles == nil means
// membership ended.
//
// Ending a bound user's membership is authorised exactly as
// remove_space_member authorises it (authorizeMembershipChange: the caller
// manages membership, or the contact is the caller's own), before anything is
// written. Without that, any member could evict any other member, the owner
// included, by adding "excluded" to their contact (Deepseek/Carbon review B1).
func syncUserSpaceRoles(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams, roles []string,
) error {
	user, err := readLinkedUserOfContact(ctx, tx, params.Space.ID, params.Contact.ID, params.Contact.Data.UserID)
	if err != nil || user == nil {
		return err
	}
	if membershipEnded(roles) {
		if err = authorizeMembershipChange(params); err != nil {
			return err
		}
		return revokeSpaceAccess(ctx, tx, params.ContactusSpaceWorkerParams, user)
	}
	brief := user.Data.GetUserSpaceInfoByID(params.Space.ID)
	if slices.Equal(brief.Roles, roles) {
		return nil
	}
	brief.Roles = slices.Clone(roles)
	return txUpdate(ctx, tx, user.Record.Key(), []update.Update{
		update.ByFieldPath(update.FieldPath{"spaces", string(params.Space.ID), "roles"}, brief.Roles),
	})
}

// endContactMemberships ends, for delete_contact and set_contacts_status, the
// membership of every user bound to one of contacts. It reads every bound
// user first, then authorises each contact whose user is about to lose the
// space with authorizeMembershipChange -- the rule remove_space_member and
// archive_contact apply -- and only then writes. A contact bound to nobody
// loses no access, so it needs no authority beyond the route's own.
func endContactMemberships(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams,
	contacts []dal4contactus.ContactEntry,
) error {
	users, err := readLinkedUsersOfContacts(ctx, tx, params.Space.ID, contacts)
	if err != nil {
		return err
	}
	for i, user := range users {
		if user == nil {
			continue
		}
		contactParams := &dal4contactus.ContactWorkerParams{ContactusSpaceWorkerParams: params, Contact: contacts[i]}
		if err = authorizeMembershipChange(contactParams); err != nil {
			return err
		}
	}
	return revokeSpaceAccess(ctx, tx, params, users...)
}

// revokeSpaceAccess does to each given user what remove_space_member does:
// drops the space from the user record, and the user from space.userIDs and
// the contactus module's userIDs. Each userIDs list is queued at most ONCE,
// whatever the number of users, so no update batch carries a duplicate path.
// nil entries are skipped. It writes only user records itself; the space and
// module updates are flushed by the worker after it returns.
func revokeSpaceAccess(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams,
	users ...*dbo4userus.UserEntry,
) error {
	var userIDs []string
	for _, user := range users {
		if user != nil {
			userIDs = append(userIDs, user.ID)
		}
	}
	if len(userIDs) == 0 {
		return nil
	}
	if err := refuseEmptyingSpace(params.Space.Data.UserIDs, userIDs...); err != nil {
		return err
	}
	isRevoked := func(id string) bool { return slices.Contains(userIDs, id) }

	moduleUserIDs, removed := slice.RemoveInPlace(params.SpaceModuleEntry.Data.UserIDs, isRevoked)
	if removed > 0 {
		params.SpaceModuleEntry.Data.UserIDs = moduleUserIDs
		params.AddSpaceModuleUpdates(update.ByFieldName("userIDs", moduleUserIDs))
	}
	spaceUserIDs, removed := slice.RemoveInPlace(params.Space.Data.UserIDs, isRevoked)
	if removed > 0 {
		params.Space.Data.UserIDs = spaceUserIDs
		params.SpaceUpdates = append(params.SpaceUpdates, update.ByFieldName("userIDs", spaceUserIDs))
		// Same explicit mark as removeMemberFromSpaceRecord, for the same reason.
		params.Space.Record.MarkAsChanged()
	}
	for _, user := range users {
		if user == nil {
			continue
		}
		if err := txUpdate(ctx, tx, user.Record.Key(), updateUserRecordOnSpaceMemberRemoved(user.Data, params.Space.ID)); err != nil {
			return err
		}
	}
	return nil
}

// readLinkedUsersOfContacts reads, for every contact, the user bound to it
// (nil where there is none). Read-only; see readLinkedUserOfContact.
func readLinkedUsersOfContacts(
	ctx context.Context, tx dal.ReadSession, spaceID coretypes.SpaceID, contacts []dal4contactus.ContactEntry,
) (users []*dbo4userus.UserEntry, err error) {
	for _, contact := range contacts {
		var user *dbo4userus.UserEntry
		if user, err = readLinkedUserOfContact(ctx, tx, spaceID, contact.ID, contact.Data.UserID); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, nil
}
