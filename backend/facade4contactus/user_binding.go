package facade4contactus

import (
	"fmt"
	"slices"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/facade4contactus/internal/authority4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-go-core/facade"
)

// INVARIANTS of membership in a Space, enforced by the functions of this file
// and pinned row by row by membership_end_table_test.go
// (TestEndMembership_EveryRouteLeavesTheSamePostState and
// TestMembershipInvariants_AttackRows):
//
//  1. Only a membership manager (callerAuthority.CanManage: the shared authority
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
//     is bound (endMemberships; ending an unbound contact that holds one
//     needs a manager on every route), so an ended contact never brings
//     authority back.
//  3. A brief holding excluded or ex-member confers no authority on its user
//     (callerAuthority.Roles); a caller's authority is the LEAST of their
//     briefs.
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
//     authority4contactus.ResolveCaller (package internal/authority4contactus),
//     reached through callerContact (no target contact: create_contact,
//     IsCurrentSpaceOwner) or callerAuthorityOverContact (a target contact:
//     every other gate). It returns a callerAuthority, an opaque value with
//     unexported fields that holds no brief; every gate takes one, and reads
//     it only through its methods (Roles, HasRole, CanManage, IsElevated,
//     IsMember, Ended, TargetIsCaller, ContactID). Reading the raw roles of a
//     caller's brief, or feeding a gate raw roles, does not compile
//     (TestReview7_ProvenBypassesDoNotCompileOrTripTheScan).
//     TestCallerAuthority_ScanTripwire is a tripwire for what the compiler
//     cannot see (a second resolution written against the module record), not
//     a proof.
//  7. Every write of roles to ANY copy (the document, the brief, a user brief
//     of the space) on every route goes through the one role-write primitive
//     (roleWrite, role_writes.go): an existing copy takes the route's explicit
//     delta on its own roles, a new copy is built from the standing roles of
//     the contact's two copies (an authority-conferring role only when both
//     hold it), and a user brief keeps an authority-conferring role only
//     while both contact copies hold it. A role the route did not name never
//     moves between copies (TestRolePersistence_MatchesReviewedSitesAndProducers
//     lists every site). A role change is classified by what EVERY copy holds
//     before and after (updateContactRoles).
//  8. A roles request ends a membership only on a TRANSITION
//     (contactRolesChange.endsMembership): a copy holds excluded or ex-member
//     after it, or it takes the last user-space role away from a contact that
//     held one on the document, the brief or a user brief, or whose bound
//     user is listed. A contact that never was a member (a bound customer, a
//     product-only contact, an outside co-host bound to a user who is not
//     listed) is untouched by product-role and customer writes, and a
//     manager may remove ex-member alone from such a contact.
//  9. Binding a user onto a contact holding an authority-conferring role on
//     either copy needs an elevated manager, never onto their own contact
//     (ensure_space_member by manager, like an invite onto it); a self-join
//     joins such a contact only when it is already the caller's own
//     (authorizeEnsureSpaceMember).
//
// The owner decisions recorded in the PR description stand as they are: the
// last owner may end their own membership, and the gate has no hierarchy
// among managers (a contributor may end the owner's membership).

// contactBinding is the user a contact is bound to, as each of its two
// copies says (authority4contactus.Binding). Nothing reads either copy
// directly for an authorization decision.
type contactBinding = authority4contactus.Binding

// bindingOf reads both copies of contact's binding.
func bindingOf(module *dbo4contactus.ContactusSpaceDbo, contact dal4contactus.ContactEntry) contactBinding {
	return authority4contactus.BindingOf(module, contact)
}

// callerAuthority is a caller's authority in a Space, resolved once
// (authority4contactus.ResolveCaller). It is opaque: it holds no brief and
// exposes only Roles, HasRole, CanManage, IsElevated, IsMember, Ended,
// TargetIsCaller and ContactID, so a gate cannot read the raw roles of a
// caller's brief (invariant 6, enforced by the compiler).
type callerAuthority = authority4contactus.Caller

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
	return authority4contactus.ContactIDsBoundToUser(module, userID)
}

// holdsEndedRole reports whether roles hold excluded or ex-member.
func holdsEndedRole(roles []string) bool { return authority4contactus.HoldsEndedRole(roles) }

func isEndedRole(role string) bool { return authority4contactus.IsEndedRole(role) }

// callerContact is the caller's authority when there is no target contact
// (create_contact, IsCurrentSpaceOwner).
func callerContact(module *dbo4contactus.ContactusSpaceDbo, callerUserID string) callerAuthority {
	return authority4contactus.ResolveCaller(module, callerUserID, nil)
}

// callerAuthorityOverContact is the caller's authority over contact, and
// whether contact IS the caller's own (callerAuthority.TargetIsCaller).
func callerAuthorityOverContact(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry) callerAuthority {
	return authority4contactus.ResolveCaller(params.SpaceModuleEntry.Data, params.UserID(), &contact)
}

// authorizeMembershipChange is the gate of invariant 1 for a change of
// contact's membership: a membership manager may make any; the contact's own
// user may make one that only lowers or ends it (lowers). It applies whether
// or not contact is bound: remove_space_member and archive_contact gate an
// unbound contact too, and nobody owns one.
func authorizeMembershipChange(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry, lowers bool) error {
	caller := callerAuthorityOverContact(params, contact)
	if caller.CanManage() || (lowers && caller.TargetIsCaller()) {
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
	if !bindingOf(params.SpaceModuleEntry.Data, contact).IsBound() {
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
	caller := callerAuthorityOverContact(params, contact)
	if !caller.CanManage() {
		return errSpaceMembershipManagementRequired()
	}
	return facade4invitus.ValidateSpaceMemberRoleWrite(caller.Roles(), caller.TargetIsCaller(),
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
