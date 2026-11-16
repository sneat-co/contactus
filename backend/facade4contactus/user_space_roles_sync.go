package facade4contactus

import (
	"context"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/userus/dal4userus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/strongo/logus"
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
//     to the contact's well-known space member roles (one leaf update; see
//     userSpaceRolesOf).
//   - membership ended (archive, delete, status archived/deleted, an
//     "excluded"/"ex-member" role, or no well-known role left): the one
//     routine endMemberships (membership_end.go) does what every such route
//     does: authorise, strip the authority roles, revoke access, drop the
//     user's brief, rotate the epoch.
//
// Cost: nothing unless the contact is bound to a user, and for update_contact
// only when its roles actually changed. Then one read of users/{uid}, plus one
// write of it when the brief needs changing.

// readLinkedUserOfContact reads the user a contact is bound to (userID, which
// the caller resolved with boundUserID). It returns nil -- nothing to sync --
// when the user record does not exist, or the user's brief of this space is absent or was written for a
// DIFFERENT contact (membership derived from another contact is not this
// contact's to change).
//
// It only reads, so callers that touch several contacts can do every read
// before any write, as Firestore transactions require.
func readLinkedUserOfContact(
	ctx context.Context, tx dal.ReadSession, spaceID coretypes.SpaceID, contactID, userID string,
) (*dbo4userus.UserEntry, error) {
	user := dbo4userus.NewUserEntry(userID)
	if err := dal4userus.GetUser(ctx, tx, user); err != nil {
		if record.IsNotFound(err) {
			logSkippedSync(ctx, spaceID, contactID, userID, "user record not found")
			return nil, nil
		}
		return nil, err
	}
	brief := user.Data.GetUserSpaceInfoByID(spaceID)
	if brief == nil {
		// Not in the space (any more): nothing to sync, and nothing odd.
		return nil, nil
	}
	if brief.UserContactID != contactID {
		logSkippedSync(ctx, spaceID, contactID, userID, "user brief points at another contact")
		return nil, nil
	}
	return &user, nil
}

// userSpaceRolesOf returns the roles of a contact that the user's own brief
// of the space can carry: the well-known space member roles
// (const4contactus.SpaceMemberWellKnownRoles), in the contact's order.
// UserSpaceBrief.Validate rejects every other role, while a contact accepts
// any role string (products add their own), so copying the contact's roles
// verbatim left the user record failing its own validation (Deepseek review
// minor 2). Always a new slice.
//
// "customer" is left out too: it makes nobody a user OF the space.
// facade4invitus keeps a customer out of space.userIDs and off the user record
// altogether (its nonSpaceMemberRoles, unexported, holds exactly this role), so
// a contact left with only "customer" has no membership (membershipEnded).
func userSpaceRolesOf(contactRoles []string) []string {
	roles := make([]string, 0, len(contactRoles))
	for _, role := range contactRoles {
		if role != const4contactus.SpaceMemberRoleCustomer && slices.Contains(const4contactus.SpaceMemberWellKnownRoles, role) {
			roles = append(roles, role)
		}
	}
	return roles
}

// logSkippedSync is the one warning a bound contact whose user cannot be
// synced leaves behind. IDs only: no names, no emails. A variable so tests can
// see it.
var logSkippedSync = func(ctx context.Context, spaceID coretypes.SpaceID, contactID, userID, reason string) {
	logus.Warningf(ctx, "contactus: user space roles sync skipped (%s): spaceID=%s contactID=%s userID=%s",
		reason, spaceID, contactID, userID)
}

// membershipEnded reports whether a contact with these roles no longer
// confers any standing in the space: it has no well-known space member role
// left (a user brief cannot exist with none), or it is excluded or an
// ex-member.
func membershipEnded(roles []string) bool {
	roles = userSpaceRolesOf(roles)
	return len(roles) == 0 ||
		slices.Contains(roles, const4contactus.SpaceMemberRoleExcluded) ||
		slices.Contains(roles, const4contactus.SpaceMemberRoleExMember)
}

// syncUserSpaceRoles keeps users/{uid}.spaces[s].roles in step with a roles
// change of params.Contact made by update_contact. roles are the contact's new
// roles.
//
// Changing the roles of a contact bound to a user (boundUserID) is authorised
// before anything is written (authorizeBoundContactWrite: the caller manages
// membership, or the contact is the caller's own), whether or not the bound
// user's record carries a brief of this space.
//
// When the new roles end the membership (membershipEnded: excluded,
// ex-member, no space role left) it is ended by the one routine every such
// route uses (endContactMembership -> endMemberships); the brief stays, as
// the contact stays in the roster. Otherwise the user's brief, when it was
// written for this contact, gets the contact's space roles as one leaf update.
func syncUserSpaceRoles(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams, roles []string,
) error {
	userID := boundUserID(params.SpaceModuleEntry.Data, params.Contact)
	if userID == "" {
		return nil
	}
	if err := authorizeBoundContactWrite(params.ContactusSpaceWorkerParams, params.Contact); err != nil {
		return err
	}
	if membershipEnded(roles) {
		return endContactMembership(ctx, tx, params, false)
	}
	user, err := readLinkedUserOfContact(ctx, tx, params.Space.ID, params.Contact.ID, userID)
	if err != nil || user == nil {
		return err
	}
	brief := user.Data.GetUserSpaceInfoByID(params.Space.ID)
	if roles = userSpaceRolesOf(roles); slices.Equal(brief.Roles, roles) {
		return nil
	}
	brief.Roles = roles
	return txUpdate(ctx, tx, user.Record.Key(), []update.Update{
		update.ByFieldPath(update.FieldPath{"spaces", string(params.Space.ID), "roles"}, brief.Roles),
	})
}

// withoutAuthorityRoles returns a new slice of roles minus every
// authority-conferring one.
func withoutAuthorityRoles(roles []string) []string {
	return slices.DeleteFunc(slices.Clone(roles), facade4invitus.IsAuthorityConferringSpaceMemberRole)
}

// requeueUpdate drops any queued update of u's field path and queues u, so a
// value decided after it was first queued is written once, with its final
// value, and the batch never holds a duplicate path.
func requeueUpdate(updates []update.Update, u update.Update) []update.Update {
	path := updatePath(u)
	updates = slices.DeleteFunc(updates, func(queued update.Update) bool {
		return slices.Equal(updatePath(queued), path)
	})
	return append(updates, u)
}

func updatePath(u update.Update) []string {
	if path := u.FieldPath(); len(path) > 0 {
		return path
	}
	return []string{u.FieldName()}
}
