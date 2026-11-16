package facade4contactus

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
)

// INVARIANTS of membership in a Space, enforced by the functions of this file
// and pinned row by row by membership_end_table_test.go
// (TestEndMembership_EveryRouteLeavesTheSamePostState and
// TestMembershipInvariants_AttackRows):
//
//  1. Only a membership manager (canManageMembership: the shared authority
//     table, owner, admin, creator or contributor) may change the status,
//     roles or binding of a contact bound to ANOTHER user. A user may only
//     LOWER or END their own membership: remove a role, add excluded or
//     ex-member, archive or delete their contact, remove themselves
//     (authorizeMembershipChange, authorizeContactChange). Adding any other
//     Space role (const4contactus.SpaceMemberWellKnownRoles: member,
//     spectator, adult, ...) to one's own contact is raising it, and needs a
//     manager. A product role (any other string, such as schoolus's
//     "group:<id>") is not Space membership and stays the user's own to write.
//  2. Ended roles (excluded, ex-member) and ended statuses (archived,
//     deleted, and a brief removed by remove_space_member) are reversed only
//     by a membership manager, on any contact, bound or not; and only by an
//     elevated one (owner, admin, creator) when the contact carries an
//     authority-conferring role (authorizeReversal). Ending a membership
//     strips the authority-conferring roles from the contact whether or not it
//     is bound (endMemberships), so an ended contact never brings authority
//     back.
//  3. A brief holding excluded or ex-member confers no authority on its user
//     (authorityRoles); a caller's authority is the LEAST of their briefs.
//  4. A binding split between the copies (document userID A, brief userID B,
//     old data) is read the SAFEST way for every decision (contactBinding):
//     a caller gains authority over a contact, or keeps access through it,
//     only if no copy names anyone else (ownedBy); a contact is protected if
//     EITHER copy names another user (namesAnotherUser); ending it ends the
//     membership of BOTH users.
//  5. No route answers a non-member of the Space differently depending on a
//     contact's state: the invite-claim refusal is decided only after invitus
//     has checked the invite's Space and PIN (contactusext RunSpaceContactsTx).
//  6. There is exactly ONE way to obtain a caller's authority in a Space:
//     callerAuthorityIn, reached through callerContact (no target contact:
//     create_contact) or callerAuthorityOverContact (a target contact: every
//     other gate), and read only through authorityRoles, canManageMembership,
//     callerIsSpaceMember and callerMembershipEnded. No other code reads the
//     roles of a caller's brief or resolves a caller from the briefs itself
//     (TestCallerAuthority_OneResolution scans the source).
//  7. A role change is classified by what EVERY copy of the roles holds
//     before and after (the document, the brief, the user briefs of the
//     space), and each copy takes the request's delta on its own roles: a
//     role the request did not name never moves between copies
//     (updateContactRoles).
//
// The owner decisions recorded in the PR description stand as they are: the
// last owner may end their own membership, and the gate has no hierarchy
// among managers (a contributor may end the owner's membership).

// contactBinding is the user a contact is bound to, as each of its two
// copies says: the contact document's userID and its brief's (in the
// Space's contactus record). They agree outside old data. It is THE answer to
// "which user is this contact bound to"; nothing reads either copy directly
// for an authorization decision.
type contactBinding struct{ document, brief string }

// bindingOf reads both copies of contact's binding.
func bindingOf(module *dbo4contactus.ContactusSpaceDbo, contact dal4contactus.ContactEntry) contactBinding {
	b := contactBinding{document: contact.Data.UserID}
	if brief := module.GetContactBriefByContactID(contact.ID); brief != nil {
		b.brief = brief.UserID
	}
	return b
}

// userIDs are the distinct users the copies name, the document's first:
// none, one, or two for a split binding.
func (b contactBinding) userIDs() []string {
	var ids []string
	for _, id := range []string{b.document, b.brief} {
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// isBound: some copy names a user.
func (b contactBinding) isBound() bool { return len(b.userIDs()) > 0 }

// ownedBy: the contact is userID's own -- some copy names userID and no copy
// names anyone else.
func (b contactBinding) ownedBy(userID string) bool {
	return userID != "" && slices.Equal(b.userIDs(), []string{userID})
}

// namesAnotherUser: some copy names a user other than userID, so the contact
// is protected from userID.
func (b contactBinding) namesAnotherUser(userID string) bool {
	return slices.ContainsFunc(b.userIDs(), func(id string) bool { return id != userID })
}

// refuseSecondUserBinding is the one check of the owner rule of 2026-11-16:
// "a user can be linked only to a single contact in a space".
//
// Within one Space, at most one contact that has a brief in the Space's
// contactus record (spaces/{s}/ext/contactus contacts.<id>) is bound to a
// given user. Every authority gate resolves a caller through those briefs
// (contactIDsBoundToUser here, facade4invitus contactBriefByUserID on the
// invite paths).
//
// A contact with no brief -- archived, deleted, or removed by
// remove_space_member, whose documents keep their userID -- grants nothing.
// It gets a brief back only through a writer that calls this check first
// (authorizeBriefRestore), so it can never come back as a second binding.
//
// contactID is the contact being bound or given its brief back ("" for one
// that does not exist yet). It returns a validation error (facade.ErrBadRequest)
// if any OTHER brief is bound to userID; every match counts, whatever order the
// map yields.
func refuseSecondUserBinding(module *dbo4contactus.ContactusSpaceDbo, contactID, userID string) error {
	for _, id := range contactIDsBoundToUser(module, userID) {
		if id != contactID {
			return fmt.Errorf("%w: a user can be linked only to a single contact in a space; the user is already linked to contact %s",
				facade.ErrBadRequest, id)
		}
	}
	return nil
}

// contactIDsBoundToUser returns the ids of every brief bound to userID,
// LEAST authority first, then by id: the same order facade4invitus resolves a
// caller in (contactIDsBoundToUserID there). There is at most one outside old
// data (refuseSecondUserBinding). An empty userID matches nothing.
func contactIDsBoundToUser(module *dbo4contactus.ContactusSpaceDbo, userID string) []string {
	if userID == "" {
		return nil
	}
	var ids []string
	for id, brief := range module.Contacts {
		if brief.UserID == userID {
			ids = append(ids, id)
		}
	}
	sortLeastAuthorityFirst(module, ids)
	return ids
}

// sortLeastAuthorityFirst sorts the ids of briefs in module least authority
// first (no elevated role before one, no management authority before it, by
// authorityRoles, so a brief holding excluded or ex-member comes first), then
// by id.
func sortLeastAuthorityFirst(module *dbo4contactus.ContactusSpaceDbo, ids []string) {
	slices.SortFunc(ids, func(a, b string) int {
		ar, br := authorityRoles(module.Contacts[a]), authorityRoles(module.Contacts[b])
		if c := compareFalseFirst(facade4invitus.HasElevatedSpaceMemberRole(ar), facade4invitus.HasElevatedSpaceMemberRole(br)); c != 0 {
			return c
		}
		if c := compareFalseFirst(facade4invitus.HasSpaceManagementAuthority(ar), facade4invitus.HasSpaceManagementAuthority(br)); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
}

func compareFalseFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case !a:
		return -1
	default:
		return 1
	}
}

// authorityRoles are the roles brief confers authority by (invariant 3):
// none for a missing brief or one holding excluded or ex-member, its roles
// otherwise.
func authorityRoles(brief *briefs4contactus.ContactBrief) []string {
	if brief == nil || holdsEndedRole(brief.Roles) {
		return nil
	}
	return brief.Roles
}

// holdsEndedRole reports whether roles hold excluded or ex-member.
func holdsEndedRole(roles []string) bool {
	return slices.ContainsFunc(roles, isEndedRole)
}

func isEndedRole(role string) bool {
	return role == const4contactus.SpaceMemberRoleExcluded || role == const4contactus.SpaceMemberRoleExMember
}

// callerContact is the caller's own contact the caller's authority is read
// from when there is no target contact (create_contact): callerAuthorityIn.
func callerContact(module *dbo4contactus.ContactusSpaceDbo, callerUserID string) (contactID string, brief *briefs4contactus.ContactBrief) {
	contactID, brief, _ = callerAuthorityIn(module, callerUserID, nil)
	return contactID, brief
}

// callerAuthorityOverContact resolves, for contact, the caller's OWN brief in
// the same space and whether contact IS the caller's own: callerAuthorityIn.
func callerAuthorityOverContact(
	params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry,
) (brief *briefs4contactus.ContactBrief, targetIsCaller bool) {
	_, brief, targetIsCaller = callerAuthorityIn(params.SpaceModuleEntry.Data, params.UserID(), &contact)
	return brief, targetIsCaller
}

// callerAuthorityIn is THE one resolution of a caller's authority in a Space
// (invariant 6): the caller's own brief every gate reads authority from
// (through authorityRoles), and whether target, when given, IS the caller's
// own.
//
// The caller's contacts are the briefs bound to the caller, plus target when
// the caller owns it (contactBinding.ownedBy: its document names the caller
// and its brief names nobody). A target naming another user on either copy is
// not the caller's and its brief adds nothing to the caller's authority, even
// when the brief names the caller (invariant 4). Authority is the LEAST of the
// caller's contacts (sortLeastAuthorityFirst), so a brief holding excluded or
// ex-member wins and confers nothing, and a stale elevated duplicate never
// passes a gate by luck of map order. Nothing depends on map iteration order.
func callerAuthorityIn(
	module *dbo4contactus.ContactusSpaceDbo, callerUserID string, target *dal4contactus.ContactEntry,
) (contactID string, brief *briefs4contactus.ContactBrief, targetIsCaller bool) {
	ids := contactIDsBoundToUser(module, callerUserID)
	if target != nil {
		binding := bindingOf(module, *target)
		targetIsCaller = binding.ownedBy(callerUserID)
		switch {
		case binding.namesAnotherUser(callerUserID):
			ids = slices.DeleteFunc(ids, func(id string) bool { return id == target.ID })
		case targetIsCaller && module.HasContact(target.ID) && !slices.Contains(ids, target.ID):
			ids = append(ids, target.ID)
			sortLeastAuthorityFirst(module, ids)
		}
	}
	if len(ids) > 0 {
		contactID, brief = ids[0], module.Contacts[ids[0]]
	}
	return contactID, brief, targetIsCaller
}

// callerMembershipEnded reports whether the caller's brief
// (callerAuthorityIn) holds excluded or ex-member.
func callerMembershipEnded(brief *briefs4contactus.ContactBrief) bool {
	return brief != nil && holdsEndedRole(brief.Roles)
}

// callerIsSpaceMember reports whether the caller's brief (callerAuthorityIn)
// makes them a member of the space: it holds a member role and neither
// excluded nor ex-member (invariant 3).
func callerIsSpaceMember(brief *briefs4contactus.ContactBrief) bool {
	return authorityRoles(brief) != nil && brief.IsSpaceMember()
}

// authorizeMembershipChange is the gate of invariant 1 for a change of
// contact's membership: a membership manager may make any; the contact's own
// user may make one that only lowers or ends it (lowers). It applies whether
// or not contact is bound: remove_space_member and archive_contact gate an
// unbound contact too, and nobody owns one.
func authorizeMembershipChange(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry, lowers bool) error {
	brief, targetIsCaller := callerAuthorityOverContact(params, contact)
	if canManageMembership(brief) || (lowers && targetIsCaller) {
		return nil
	}
	return errSpaceMembershipManagementRequired()
}

// membershipChange is what a change to a contact does to its membership.
type membershipChange int

const (
	// lowersMembership: removes roles, adds excluded, ex-member or product
	// roles only, or ends the membership.
	lowersMembership membershipChange = iota
	// raisesMembership: adds a Space role other than excluded or ex-member.
	raisesMembership
	// reversesEnd: removes excluded or ex-member, reactivates an archived or
	// deleted contact, or gives a contact its brief back.
	reversesEnd
)

// authorizeContactChange is THE gate of a change to the roles, status or
// brief of contact (invariants 1 and 2). A reversal needs a manager on any
// contact (authorizeReversal). Any other change of a contact bound to a user
// needs that user, when it lowers, or a manager (authorizeMembershipChange);
// of an unbound contact it needs no authority beyond the route's own.
func authorizeContactChange(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry, change membershipChange) error {
	if change == reversesEnd {
		return authorizeReversal(params, contact)
	}
	if !bindingOf(params.SpaceModuleEntry.Data, contact).isBound() {
		return nil
	}
	return authorizeMembershipChange(params, contact, change == lowersMembership)
}

// authorizeReversal gates reversing an ended membership of contact
// (invariant 2): removing excluded or ex-member, reactivating it, giving it
// its brief back. Only a membership manager may; and when contact still
// carries an authority-conferring role (old data: ended before this rule
// stripped them), the reversal writes that role back, so it needs the role
// write rule too (facade4invitus.ValidateSpaceMemberRoleWrite: an elevated
// caller, never onto their own contact).
func authorizeReversal(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry) error {
	brief, targetIsCaller := callerAuthorityOverContact(params, contact)
	if !canManageMembership(brief) {
		return errSpaceMembershipManagementRequired()
	}
	return facade4invitus.ValidateSpaceMemberRoleWrite(authorityRoles(brief), targetIsCaller,
		authorityRolesOf(params.SpaceModuleEntry.Data, contact), nil)
}

// authorityRolesOf returns the authority-conferring roles contact holds on
// its document or its brief.
func authorityRolesOf(module *dbo4contactus.ContactusSpaceDbo, contact dal4contactus.ContactEntry) []string {
	roles := slices.Clone(contact.Data.Roles)
	if brief := module.GetContactBriefByContactID(contact.ID); brief != nil {
		roles = append(roles, brief.Roles...)
	}
	return slices.DeleteFunc(roles, func(role string) bool { return !facade4invitus.IsAuthorityConferringSpaceMemberRole(role) })
}

// authorizeBriefRestore gates giving contact, which has no brief, its brief
// back from its document: set_contacts_status active and update_contact. It
// reverses an ended membership (authorizeReversal), and the brief carries
// the document's userID, so it must not be a second binding
// (refuseSecondUserBinding).
func authorizeBriefRestore(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry) error {
	if err := authorizeReversal(params, contact); err != nil {
		return err
	}
	return refuseSecondUserBinding(params.SpaceModuleEntry.Data, contact.ID, contact.Data.UserID)
}
