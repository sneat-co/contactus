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
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/slice"
)

// endedMembership is what endMemberships did to one contact.
type endedMembership struct {
	contact dal4contactus.ContactEntry
	// rolesDropped: the authority-conferring roles left the contact DOCUMENT.
	// contact.Data.Roles holds the new value; the route writes it.
	rolesDropped bool
	// changed: the contact's authority changed -- roles dropped from the
	// document or its brief, the brief of a bound contact removed, or a bound
	// user lost access or had their user brief rewritten -- so the authority
	// epoch rotates.
	changed bool
}

// endMemberships is THE routine that ends the membership of contacts, used by
// every route that ends one: remove_space_member, archive_contact,
// delete_contact (every contact of the cascade), set_contacts_status
// archived/deleted (every contact of the cascade), and update_contact
// (excluded, ex-member, no space role left).
//
// For each contact, in this order:
//
//  1. The users it is bound to are resolved ONCE, by bindingOf, before any
//     brief leaves the in-memory record: both users of a split binding
//     (invariant 4 of user_binding.go).
//  2. Read phase: the users/{uid} records of the bound users (a missing one is
//     tolerated), and the documents of any OTHER contact whose brief is bound
//     to one of them (only in old data: refuseSecondUserBinding keeps it to
//     one), to find a surviving membership (readBoundUsers).
//  3. A contact the route does not write anyway (routeWrites) and that holds
//     nothing to end -- no brief to remove, no authority role, no listing, no
//     user brief -- is left alone, unauthorised and unwritten.
//  4. Every other contact bound to a user is authorised
//     (authorizeMembershipChange: its own user, or a membership manager), and
//     the space must not be emptied (refuseEmptyingSpace), all before the
//     first write.
//  5. The authority-conferring roles leave the document (in memory; the route
//     writes it) and the brief, which is removed instead when removeBriefs --
//     bound or not (invariant 2), so a reactivated contact brings no
//     authority back.
//  6. Each bound user leaves space.userIDs and the module's userIDs, unless
//     another contact still confers membership on them (old data; see
//     readBoundUsers). Their users/{uid}.spaces[s] brief is dropped when they
//     lose access, and repointed at the surviving contact when it was written
//     for one of these contacts; a missing record or a missing brief is left
//     as it is.
//
// The route then writes each returned contact's document, rotating the
// authority epoch where changed is set. Each record is written once, every
// userIDs list is queued once, and every read precedes every write.
func endMemberships(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams,
	contacts []dal4contactus.ContactEntry, removeBriefs bool, routeWrites func(dal4contactus.ContactEntry) bool,
) ([]endedMembership, error) {
	module := params.SpaceModuleEntry.Data
	ending := make(map[string]bool, len(contacts))
	bound := make([][]string, len(contacts))
	var userIDs []string
	for i, contact := range contacts {
		ending[contact.ID] = true
		bound[i] = bindingOf(module, contact).UserIDs()
		for _, userID := range bound[i] {
			if !slices.Contains(userIDs, userID) {
				userIDs = append(userIDs, userID)
			}
		}
	}
	users, survivors, err := readBoundUsers(ctx, tx, params, userIDs, ending)
	if err != nil {
		return nil, err
	}
	// Removing a less privileged duplicate must not promote its own caller.
	// Refuse before any write; checking the user brief alone would leave the
	// surviving contact as a new authority source on the next request.
	if survivor, ok := survivors[params.UserID()]; ok {
		before := callerContact(module, params.UserID())
		userBrief := users[params.UserID()].Data.GetUserSpaceInfoByID(params.Space.ID)
		for _, role := range survivor.roles {
			if facade4invitus.IsAuthorityConferringSpaceMemberRole(role) &&
				(!before.HasRole(role) || (userBrief != nil && !slices.Contains(userBrief.Roles, role))) {
				return nil, errSpaceMembershipManagementRequired()
			}
		}
	}

	keepsAccess := func(userID string) bool { _, ok := survivors[userID]; return ok }
	revokes := func(userID string) bool {
		return !keepsAccess(userID) &&
			(slices.Contains(params.Space.Data.UserIDs, userID) || slices.Contains(module.UserIDs, userID))
	}
	// rewritesUserBrief: users/{uid}.spaces[s] is dropped when the user loses
	// access, and repointed when it was written for a contact ending here.
	rewritesUserBrief := func(userID string) bool {
		brief := users[userID].Data.GetUserSpaceInfoByID(params.Space.ID)
		return users[userID].Record.Exists() && brief != nil && (!keepsAccess(userID) || ending[brief.UserContactID])
	}
	endsAccess := func(userIDs []string) bool {
		return slices.ContainsFunc(userIDs, func(userID string) bool { return revokes(userID) || rewritesUserBrief(userID) })
	}
	var ended []endedMembership
	var revoked []string
	for i, contact := range contacts {
		brief := module.GetContactBriefByContactID(contact.ID)
		touched := routeWrites(contact) || (removeBriefs && brief != nil) ||
			holdsAuthority(contact.Data.Roles) || (brief != nil && holdsAuthority(brief.Roles)) || endsAccess(bound[i])
		if !touched {
			continue
		}
		if len(bound[i]) > 0 || len(authorityRolesOf(module, contact)) > 0 {
			// A bound contact: its own user or a manager. An UNBOUND contact
			// holding an authority-conferring role on either copy: a
			// manager, on every route alike (Fable review round 6, minor 5),
			// since ending it strips that role and only an authorised caller
			// may remove one.
			if err = authorizeMembershipChange(params, contact, true); err != nil {
				return nil, err
			}
		}
		if len(bound[i]) > 0 {
			for _, userID := range bound[i] {
				if !keepsAccess(userID) && !slices.Contains(revoked, userID) {
					revoked = append(revoked, userID)
				}
			}
		}
		ended = append(ended, endedMembership{contact: contact, changed: endsAccess(bound[i])})
	}
	if err = refuseEmptyingSpace(params.Space.Data.UserIDs, revoked...); err != nil {
		return nil, err
	}

	// Writes and queued updates only from here on.
	for i := range ended {
		e := &ended[i]
		if roles := revokeAuthority.onto(documentCopy, e.contact.Data.Roles); len(roles) != len(e.contact.Data.Roles) {
			e.contact.Data.Roles = roles
			e.rolesDropped, e.changed = true, true
		}
		brief := module.GetContactBriefByContactID(e.contact.ID)
		switch {
		case brief == nil:
		case removeBriefs:
			e.changed = e.changed || bindingOf(module, e.contact).IsBound()
			params.AddSpaceModuleUpdates(module.RemoveContact(e.contact.ID))
		default:
			if roles := revokeAuthority.onto(briefCopy, brief.Roles); len(roles) != len(brief.Roles) {
				brief.Roles = roles
				params.SpaceModuleUpdates = requeueUpdate(params.SpaceModuleUpdates,
					update.ByFieldPath(contactBriefFieldPath(e.contact.ID, "roles"), roles))
				params.SpaceModuleEntry.Record.MarkAsChanged()
				e.changed = true
			}
		}
	}
	for _, userID := range userIDs {
		if !rewritesUserBrief(userID) {
			continue
		}
		user := users[userID]
		var updates []update.Update
		if survivor, ok := survivors[userID]; ok {
			updates = repointUserSpaceBrief(user.Data, params.Space.ID, survivor)
		} else {
			updates = updateUserRecordOnSpaceMemberRemoved(user.Data, params.Space.ID)
		}
		if err = txUpdate(ctx, tx, user.Record.Key(), updates); err != nil {
			return nil, err
		}
	}
	removeFromUserIDs(params, revoked)
	return ended, nil
}

// survivingMembership is a contact NOT ending that still confers membership
// on a user, and the roles the user's brief of the space takes from it.
type survivingMembership struct {
	contactID string
	roles     []string
}

// readBoundUsers is the read phase of endMemberships: users/{uid} for every
// bound user (Exists() reports a missing one), and, per user, the contact NOT
// ending through which the user keeps access, if any (confersMembership; the
// least authoritative when several do). Such a contact exists only in old
// data; the candidates are the briefs bound to the user (what every brief
// gate sees as the user's), and their documents are read only when there are
// any.
func readBoundUsers(
	ctx context.Context, tx dal.ReadSession, params *dal4contactus.ContactusSpaceWorkerParams,
	userIDs []string, ending map[string]bool,
) (users map[string]dbo4userus.UserEntry, survivors map[string]survivingMembership, err error) {
	module := params.SpaceModuleEntry.Data
	users = make(map[string]dbo4userus.UserEntry, len(userIDs))
	survivors = make(map[string]survivingMembership, len(userIDs))
	if len(userIDs) == 0 {
		return users, survivors, nil
	}
	records := make([]record.Record, 0, len(userIDs))
	for _, userID := range userIDs {
		users[userID] = dbo4userus.NewUserEntry(userID)
		records = append(records, users[userID].Record)
	}
	if err = tx.GetMulti(ctx, records); err != nil {
		return nil, nil, err
	}
	candidates := make(map[string][]dal4contactus.ContactEntry, len(userIDs))
	records = records[:0]
	for _, userID := range userIDs {
		ids := contactIDsBoundToUser(module, userID)
		// The contact the user's own brief of the space points at is a
		// candidate too, even when its brief names nobody (bound by its
		// document only, decision (a)): the membership recorded on the user
		// was never this ending contact's, so ending a stale duplicate does
		// not end it (Fable review round 5, the gap under decision (a)).
		// confersMembership still requires the contact to be the user's own
		// on both copies (ownedBy).
		if brief := users[userID].Data.GetUserSpaceInfoByID(params.Space.ID); users[userID].Record.Exists() && brief != nil &&
			module.HasContact(brief.UserContactID) && !slices.Contains(ids, brief.UserContactID) {
			ids = append(ids, brief.UserContactID)
		}
		for _, id := range ids {
			if !ending[id] {
				other := dal4contactus.NewContactEntry(params.Space.ID, id)
				candidates[userID] = append(candidates[userID], other)
				records = append(records, other.Record)
			}
		}
	}
	if len(records) == 0 {
		return users, survivors, nil
	}
	if err = tx.GetMulti(ctx, records); err != nil {
		return nil, nil, err
	}
	for _, userID := range userIDs {
		for _, other := range candidates[userID] {
			if roles, ok := confersMembership(module, other, userID); ok {
				survivors[userID] = survivingMembership{contactID: other.ID, roles: roles}
				break
			}
		}
	}
	return users, survivors, nil
}

// confersMembership reports whether contact, read, confers membership of
// the space on userID, and the roles the user's brief of the space takes from
// it. It does when contact exists and is active, has a brief, is userID's own
// (contactBinding.ownedBy: no copy names anyone else), holds neither excluded
// nor ex-member on either copy, and keeps a space role (roleWrite.fresh:
// standingRoles).
func confersMembership(module *dbo4contactus.ContactusSpaceDbo, contact dal4contactus.ContactEntry, userID string) ([]string, bool) {
	brief := module.GetContactBriefByContactID(contact.ID)
	if !contact.Record.Exists() || contact.Data.Status != dbmodels.StatusActive || brief == nil ||
		!bindingOf(module, contact).OwnedBy(userID) || holdsEndedMembershipRole(module, contact) {
		return nil, false
	}
	// The user brief, repointed at this contact, is a new copy for it.
	roles := roleWrite{}.fresh(userBriefCopy, contact.Data.Roles, brief.Roles)
	return roles, len(roles) > 0
}

// repointUserSpaceBrief points the user's brief of the space, written for a
// contact that ended, at the contact that still confers the membership, with
// that contact's roles: two leaves of spaces.<s>, disjoint paths.
func repointUserSpaceBrief(user *dbo4userus.UserDbo, spaceID coretypes.SpaceID, survivor survivingMembership) []update.Update {
	brief := user.GetUserSpaceInfoByID(spaceID)
	brief.UserContactID, brief.Roles = survivor.contactID, survivor.roles
	return []update.Update{
		update.ByFieldPath(update.FieldPath{"spaces", string(spaceID), "userContactID"}, survivor.contactID),
		update.ByFieldPath(update.FieldPath{"spaces", string(spaceID), "roles"}, survivor.roles),
	}
}

// removeFromUserIDs drops userIDs from space.userIDs and the contactus
// module's userIDs, each list queued at most ONCE.
func removeFromUserIDs(params *dal4contactus.ContactusSpaceWorkerParams, userIDs []string) {
	isRevoked := func(id string) bool { return slices.Contains(userIDs, id) }
	if moduleUserIDs, removed := slice.RemoveInPlace(params.SpaceModuleEntry.Data.UserIDs, isRevoked); removed > 0 {
		params.SpaceModuleEntry.Data.UserIDs = moduleUserIDs
		params.AddSpaceModuleUpdates(update.ByFieldName("userIDs", moduleUserIDs))
	}
	if spaceUserIDs, removed := slice.RemoveInPlace(params.Space.Data.UserIDs, isRevoked); removed > 0 {
		params.Space.Data.UserIDs = spaceUserIDs
		params.SpaceUpdates = append(params.SpaceUpdates, update.ByFieldName("userIDs", spaceUserIDs))
		// dal4spaceus.applySpaceUpdates refuses queued updates on a space
		// record not marked as changed, and SpaceWorkerParams has no
		// AddSpaceUpdates helper to pair the two. Marked only when something
		// was queued: marked with nothing queued means a wholesale tx.Set.
		params.Space.Record.MarkAsChanged()
	}
}

// holdsAuthority reports whether roles hold an authority-conferring role.
func holdsAuthority(roles []string) bool {
	return slices.ContainsFunc(roles, facade4invitus.IsAuthorityConferringSpaceMemberRole)
}

// endContactMembership runs endMemberships for params.Contact on a contact
// route (remove_space_member, update_contact) and queues the document's roles
// and the epoch rotation (dal4contactus applyContactUpdates).
func endContactMembership(ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams, removeBrief bool) error {
	ended, err := endMemberships(ctx, tx, params.ContactusSpaceWorkerParams, []dal4contactus.ContactEntry{params.Contact}, removeBrief,
		func(dal4contactus.ContactEntry) bool { return true })
	if err != nil {
		return err
	}
	for _, e := range ended {
		if e.rolesDropped {
			params.ContactUpdates = requeueUpdate(params.ContactUpdates, update.ByFieldName("roles", e.contact.Data.Roles))
		}
		params.MembershipChanged = params.MembershipChanged || e.changed
	}
	return nil
}
