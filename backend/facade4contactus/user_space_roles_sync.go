package facade4contactus

import (
	"context"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/userus/dal4userus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/strongo/logus"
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
//     to the contact's well-known space member roles (one leaf update; see
//     userSpaceRolesOf).
//   - membership ended (archive, delete, status archived/deleted, an
//     "excluded"/"ex-member" role, or no well-known role left): exactly what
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

// syncUserSpaceRoles is the single-contact read-then-write used by
// update_contact and archive_contact for params.Contact. roles == nil means
// membership ended.
//
// Changing the roles of a contact bound to a user, or ending its membership,
// is authorised before anything is written (authorizeBoundContactWrite: the
// caller manages membership, or the contact is the caller's own), whether or
// not the bound user's record carries a brief of this space. Without that,
// any member could evict any other member, the owner included, by adding
// "excluded" to their contact (Deepseek/Carbon review B1), and could still do
// it to a contact whose user brief was missing (Carbon review M3, round 2).
//
// When membership ends, the authority-conferring roles leave the contact and
// its brief (dropAuthorityRoles) even when the user has no brief of this space
// to drop -- a staff contact bound before ensure_space_member ran keeps no
// admin -- and the authority epoch rotates whenever access was revoked or a
// role was dropped.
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
	user, err := readLinkedUserOfContact(ctx, tx, params.Space.ID, params.Contact.ID, userID)
	if err != nil {
		return err
	}
	if membershipEnded(roles) {
		if user != nil {
			if err = revokeSpaceAccess(ctx, tx, params.ContactusSpaceWorkerParams, user); err != nil {
				return err
			}
			// The user's ACCESS has ended, so the authority epoch rotates and
			// the authority event is emitted (applyContactUpdates), as
			// remove_space_member does. Without this, adding "excluded" kept
			// Member/Status/UserID unchanged and rotated nothing.
			params.MembershipChanged = true
		}
		if dropAuthorityRoles(params) {
			params.MembershipChanged = true
		}
		return nil
	}
	if user == nil {
		return nil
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

// dropAuthorityRoles leaves params.Contact -- the document and its brief in
// the contactus module record -- holding no authority-conferring role
// (facade4invitus.AuthorityConferringSpaceMemberRoles) once its bound user's
// membership has ended on a route that keeps the contact and its brief:
// update_contact and archive_contact (Carbon review B3).
//
// The brief stays bound to the user, and facade4invitus reads exactly that
// binding when it re-checks an elevated invite at claim time
// (validateClaimedMemberRoleStillGrantable): left as [admin], an ex-admin's
// earlier owner/admin invite could still be claimed from a second account.
// remove_space_member deletes the brief instead; that is not done here because
// these contacts stay in the roster, and because update_contact rebuilds a
// missing brief from the contact document (SetContactBrief), which would bring
// the binding and the role straight back. Stripping the roles from the
// document as well as the brief is what keeps them gone. Re-admission goes
// through an invite or ensure_space_member, which grant roles afresh.
//
// Both writes may already be queued with the earlier value (the roles change
// of update_contact, the member removal of archive_contact), so they are
// re-queued, never queued twice. It reports whether it dropped any role.
func dropAuthorityRoles(params *dal4contactus.ContactWorkerParams) (dropped bool) {
	if roles := withoutAuthorityRoles(params.Contact.Data.Roles); len(roles) != len(params.Contact.Data.Roles) {
		params.Contact.Data.Roles = roles
		params.ContactUpdates = requeueUpdate(params.ContactUpdates, update.ByFieldName("roles", roles))
		dropped = true
	}
	brief := params.SpaceModuleEntry.Data.GetContactBriefByContactID(params.Contact.ID)
	if brief == nil {
		return dropped
	}
	if roles := withoutAuthorityRoles(brief.Roles); len(roles) != len(brief.Roles) {
		brief.Roles = roles
		params.SpaceModuleUpdates = requeueUpdate(params.SpaceModuleUpdates,
			update.ByFieldPath(contactBriefFieldPath(params.Contact.ID, "roles"), roles))
		params.SpaceModuleEntry.Record.MarkAsChanged()
		dropped = true
	}
	return dropped
}

// rolesAfterMembershipEnd is the one rule for the contact DOCUMENT of a
// membership that ended on a route that deletes its brief but keeps the
// document: remove_space_member, delete_contact (a soft delete: status
// "deleted") and set_contacts_status archived/deleted. It returns the roles
// the document keeps -- all but the authority-conferring ones -- and whether
// any were dropped.
//
// Those routes used to leave the roles on the document. Reactivating the
// contact (set_contacts_status active) or editing it (update_contact rebuilds a
// missing brief from the document) then put back a brief bound to the
// ex-member holding, say, admin: the state facade4invitus reads at claim time,
// so an elevated invite they had created became claimable again. Only a
// document bound to a user is touched: the rebuilt brief copies the document's
// userID with its roles, and without a binding there is no inviter for the
// claim check to resolve.
func rolesAfterMembershipEnd(contact *dbo4contactus.ContactDbo) (roles []string, strip bool) {
	if contact.UserID == "" {
		return nil, false
	}
	roles = withoutAuthorityRoles(contact.Roles)
	return roles, len(roles) != len(contact.Roles)
}

// updateContactsEndingMembership writes updates to every one of contacts, as
// delete_contact and set_contacts_status archived/deleted do with one
// tx.UpdateMulti, and in the same write strips the authority-conferring roles
// of each one rolesAfterMembershipEnd says to strip. A stripped contact gets
// its own tx.Update (its roles differ), so every document is still written
// once, and roles is disjoint from every field path in updates. It only
// writes.
func updateContactsEndingMembership(
	ctx context.Context, tx dal.ReadwriteTransaction, contacts []dal4contactus.ContactEntry, updates []update.Update,
) error {
	plain := make([]*record.Key, 0, len(contacts))
	for _, contact := range contacts {
		roles, strip := rolesAfterMembershipEnd(contact.Data)
		if !strip {
			plain = append(plain, contact.Key)
			continue
		}
		contact.Data.Roles = roles
		if err := tx.Update(ctx, contact.Key, append(slices.Clone(updates), update.ByFieldName("roles", roles))); err != nil {
			return err
		}
	}
	if len(plain) == 0 {
		return nil
	}
	return tx.UpdateMulti(ctx, plain, updates)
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

// endContactMemberships ends, for delete_contact and set_contacts_status, the
// membership of every user bound to one of contacts: it reads every bound
// user, then revokes their access. The routes have authorised every contact
// first (authorizeBoundContactWrites), whether or not its user is found.
func endContactMemberships(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams,
	contacts []dal4contactus.ContactEntry,
) error {
	users, err := readLinkedUsersOfContacts(ctx, tx, params, contacts)
	if err != nil {
		return err
	}
	return revokeSpaceAccess(ctx, tx, params, users...)
}

// authorizeBoundContactWrites applies authorizeBoundContactWrite to each of
// contacts, before anything is written: a cascade is authorised contact by
// contact, not by the requested one alone.
func authorizeBoundContactWrites(params *dal4contactus.ContactusSpaceWorkerParams, contacts []dal4contactus.ContactEntry) error {
	for _, contact := range contacts {
		if err := authorizeBoundContactWrite(params, contact); err != nil {
			return err
		}
	}
	return nil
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
	ctx context.Context, tx dal.ReadSession, params *dal4contactus.ContactusSpaceWorkerParams, contacts []dal4contactus.ContactEntry,
) (users []*dbo4userus.UserEntry, err error) {
	for _, contact := range contacts {
		var user *dbo4userus.UserEntry
		if user, err = readLinkedUserOfContact(ctx, tx, params.Space.ID, contact.ID, boundUserID(params.SpaceModuleEntry.Data, contact)); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, nil
}
