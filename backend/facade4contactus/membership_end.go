package facade4contactus

import (
	"context"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/slice"
)

// endedMembership is what endMemberships did to one contact.
type endedMembership struct {
	contact dal4contactus.ContactEntry
	// userID is the user the contact was bound to (boundUserID), resolved
	// before any brief left the record.
	userID string
	// rolesDropped: the authority-conferring roles left the contact DOCUMENT.
	// contact.Data.Roles holds the new value; the route writes it.
	rolesDropped bool
	// changed: the contact's authority changed -- roles dropped from the
	// document or its brief, its brief removed, or its bound user lost access
	// -- so the authority epoch rotates.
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
//  1. The user it is bound to is resolved ONCE, by boundUserID, before any
//     brief leaves the in-memory record.
//  2. Read phase: the users/{uid} records of the bound users (a missing one is
//     tolerated), and the documents of any OTHER contact still bound to one of
//     them (only in old data: refuseSecondUserBinding keeps it to one).
//  3. A contact the route does not write anyway (routeWrites) and that holds
//     nothing to end -- no brief to remove, no authority role, no listing, no
//     user brief -- is left alone, unauthorised and unwritten.
//  4. Every other contact bound to a user is authorised
//     (authorizeMembershipChange: that user, or a membership manager), and
//     the space must not be emptied (refuseEmptyingSpace), all before the
//     first write.
//  5. The authority-conferring roles leave the document (in memory; the route
//     writes it) and the brief, which is removed instead when removeBriefs.
//  6. The bound user leaves space.userIDs and the module's userIDs, unless
//     another ACTIVE contact with a space role is still bound to them (old
//     data). Their users/{uid}.spaces[s] brief is dropped when they lose
//     access, or when it was written for one of these contacts; a missing
//     record or a missing brief is left as it is.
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
	bound := make([]string, len(contacts))
	var userIDs []string
	for i, contact := range contacts {
		ending[contact.ID] = true
		if bound[i] = boundUserID(module, contact); bound[i] != "" && !slices.Contains(userIDs, bound[i]) {
			userIDs = append(userIDs, bound[i])
		}
	}
	users, keepsAccess, err := readBoundUsers(ctx, tx, params, userIDs, ending)
	if err != nil {
		return nil, err
	}

	listed := func(userID string) bool {
		return slices.Contains(params.Space.Data.UserIDs, userID) || slices.Contains(module.UserIDs, userID)
	}
	// dropsUserBrief: users/{uid}.spaces[s] goes when the user loses access, or
	// when it was written for one of the contacts ending here.
	dropsUserBrief := func(userID string) bool {
		brief := users[userID].Data.GetUserSpaceInfoByID(params.Space.ID)
		return users[userID].Record.Exists() && brief != nil && (!keepsAccess[userID] || ending[brief.UserContactID])
	}
	var ended []endedMembership
	var revoked []string
	for i, contact := range contacts {
		userID := bound[i]
		brief := module.GetContactBriefByContactID(contact.ID)
		touched := routeWrites(contact) || (removeBriefs && brief != nil)
		if userID != "" {
			touched = touched || holdsAuthority(contact.Data.Roles) || (brief != nil && holdsAuthority(brief.Roles)) ||
				(!keepsAccess[userID] && listed(userID)) || dropsUserBrief(userID)
		}
		if !touched {
			continue
		}
		if userID != "" {
			if err = authorizeMembershipChange(params, contact); err != nil {
				return nil, err
			}
			if !keepsAccess[userID] && !slices.Contains(revoked, userID) {
				revoked = append(revoked, userID)
			}
		}
		ended = append(ended, endedMembership{contact: contact, userID: userID})
	}
	if err = refuseEmptyingSpace(params.Space.Data.UserIDs, revoked...); err != nil {
		return nil, err
	}

	// Writes and queued updates only from here on.
	for i := range ended {
		e := &ended[i]
		userID := e.userID
		if userID != "" {
			if roles := withoutAuthorityRoles(e.contact.Data.Roles); len(roles) != len(e.contact.Data.Roles) {
				e.contact.Data.Roles = roles
				e.rolesDropped = true
			}
			e.changed = e.rolesDropped || (!keepsAccess[userID] && listed(userID)) || dropsUserBrief(userID)
		}
		brief := module.GetContactBriefByContactID(e.contact.ID)
		switch {
		case brief == nil:
		case removeBriefs:
			params.AddSpaceModuleUpdates(module.RemoveContact(e.contact.ID))
			e.changed = e.changed || userID != ""
		case userID != "":
			if roles := withoutAuthorityRoles(brief.Roles); len(roles) != len(brief.Roles) {
				brief.Roles = roles
				params.SpaceModuleUpdates = requeueUpdate(params.SpaceModuleUpdates,
					update.ByFieldPath(contactBriefFieldPath(e.contact.ID, "roles"), roles))
				params.SpaceModuleEntry.Record.MarkAsChanged()
				e.changed = true
			}
		}
	}
	for _, userID := range userIDs {
		if dropsUserBrief(userID) {
			if err = txUpdate(ctx, tx, users[userID].Record.Key(), updateUserRecordOnSpaceMemberRemoved(users[userID].Data, params.Space.ID)); err != nil {
				return nil, err
			}
		}
	}
	removeFromUserIDs(params, revoked)
	return ended, nil
}

// readBoundUsers is the read phase of endMemberships: users/{uid} for every
// bound user (Exists() reports a missing one), and whether each user keeps
// access through a contact NOT ending here -- one with a brief in the module
// record, bound to the user (boundUserID), active, holding a space role
// (membershipEnded). Such a contact exists only in old data: the candidates
// are the briefs bound to the user and the contact the user's own brief points
// at, and their documents are read only when there are any.
func readBoundUsers(
	ctx context.Context, tx dal.ReadSession, params *dal4contactus.ContactusSpaceWorkerParams,
	userIDs []string, ending map[string]bool,
) (users map[string]dbo4userus.UserEntry, keepsAccess map[string]bool, err error) {
	module := params.SpaceModuleEntry.Data
	users = make(map[string]dbo4userus.UserEntry, len(userIDs))
	keepsAccess = make(map[string]bool, len(userIDs))
	if len(userIDs) == 0 {
		return users, keepsAccess, nil
	}
	records := make([]record.Record, 0, len(userIDs))
	for _, userID := range userIDs {
		users[userID] = dbo4userus.NewUserEntry(userID)
		records = append(records, users[userID].Record)
	}
	if err = tx.GetMulti(ctx, records); err != nil {
		return nil, nil, err
	}
	var others []dal4contactus.ContactEntry
	addCandidate := func(contactID string) {
		if module.HasContact(contactID) && !ending[contactID] &&
			!slices.ContainsFunc(others, func(c dal4contactus.ContactEntry) bool { return c.ID == contactID }) {
			others = append(others, dal4contactus.NewContactEntry(params.Space.ID, contactID))
		}
	}
	for _, userID := range userIDs {
		for _, id := range contactIDsBoundToUser(module, userID) {
			addCandidate(id)
		}
		if brief := users[userID].Data.GetUserSpaceInfoByID(params.Space.ID); users[userID].Record.Exists() && brief != nil {
			addCandidate(brief.UserContactID)
		}
	}
	if len(others) == 0 {
		return users, keepsAccess, nil
	}
	records = make([]record.Record, len(others))
	for i, other := range others {
		records[i] = other.Record
	}
	if err = tx.GetMulti(ctx, records); err != nil {
		return nil, nil, err
	}
	for _, other := range others {
		if other.Record.Exists() && other.Data.Status == dbmodels.StatusActive && !membershipEnded(other.Data.Roles) {
			if userID := boundUserID(module, other); userID != "" {
				keepsAccess[userID] = true
			}
		}
	}
	return users, keepsAccess, nil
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
	return len(withoutAuthorityRoles(roles)) != len(roles)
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
