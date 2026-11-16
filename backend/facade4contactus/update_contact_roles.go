package facade4contactus

import (
	"context"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
)

// validateContactRoleWrite gates a DIRECT write of space member roles by the
// caller's own authority in the same space.
//
// Belonging to the space is NOT enough to decide what roles a caller may
// write. The only authorisation update_contact has is space membership
// (RunContactWorker -> RunContactusSpaceWorker -> authorizeSpaceAccess), and
// SetRolesRequest.Validate has no allow-list and no authority check. Yet the
// roles written here land on contacts.<id>.roles in the space module -- which
// is exactly the field facade4invitus reads back as the caller's authority
// when it caps what an invite may grant. Without this gate that cap was one
// HTTP call deep: add "owner" to your own contact, then mint an
// owner-granting invite and claim it from a second account.
//
// The policy itself deliberately lives in core-modules and is SHARED with the
// invite cap. There must be no second copy: a role that is elevated for
// invites but ordinary for direct contact edits is an escalation path.
//
// Pattern precedent for the lookup + sentinel: ensure_space_member.go's
// SpaceMembershipByManager branch.
func validateContactRoleWrite(
	params *dal4contactus.ContactWorkerParams,
	roles dto4contactus.SetRolesRequest,
) error {
	callerBrief, targetIsCaller := callerAuthorityOverContact(params.ContactusSpaceWorkerParams, params.Contact)
	return facade4invitus.ValidateSpaceMemberRoleWrite(
		authorityRoles(callerBrief), targetIsCaller, roles.Add, roles.Remove)
}

// applyRolesDelta returns a new slice: roles minus remove, plus each role of
// add it does not hold yet, in order.
func applyRolesDelta(roles, add, remove []string) []string {
	result := slices.DeleteFunc(slices.Clone(roles), func(role string) bool { return slices.Contains(remove, role) })
	for _, role := range add {
		if !slices.Contains(result, role) {
			result = append(result, role)
		}
	}
	return result
}

// rolesCopy is one copy of a contact's roles: the document's, its brief's in
// the Space's contactus record, or a bound user's brief of the Space
// (users/{uid}.spaces[s]), before and after a request.
type rolesCopy struct {
	before, after []string
	// user is the user record of a user-brief copy, nil for the other two.
	user *dbo4userus.UserEntry
}

func (c rolesCopy) changed() bool { return !slices.Equal(c.before, c.after) }

// contactRolesChange is what a roles request does to each copy of a
// contact's roles (updateContactRoles). Each copy takes the request's delta
// on its OWN roles: a role the request does not name never moves from one copy
// to another (Fable review round 5, blocker 1).
type contactRolesChange struct {
	document rolesCopy
	// brief is nil when the contact has no brief.
	brief *rolesCopy
	// users are the user briefs of the space written for this contact, of
	// every user its binding names (both users of a split binding).
	users []rolesCopy
	// ended: the new roles end the membership -- the document holds no space
	// role, either copy holds excluded or ex-member, or a user brief would be
	// left with no role (drifted copies; a user brief cannot exist with none)
	// -- so update_contact runs the ending routine (endContactMembership),
	// bound or not.
	ended bool
}

// copies are every copy of the roles the change looks at.
func (c *contactRolesChange) copies() []rolesCopy {
	copies := []rolesCopy{c.document}
	if c.brief != nil {
		copies = append(copies, *c.brief)
	}
	return append(copies, c.users...)
}

// classify decides what the change does to the membership (invariants 1 and
// 2 of user_binding.go) from what EVERY copy holds before and after:
// removing excluded or ex-member from any copy reverses an end; any
// well-known Space role (other than those two) that any copy gains raises the
// membership; anything else lowers it at most.
func (c *contactRolesChange) classify() membershipChange {
	raises := false
	for _, rc := range c.copies() {
		for _, role := range rc.before {
			if isEndedRole(role) && !slices.Contains(rc.after, role) {
				return reversesEnd
			}
		}
		for _, role := range rc.after {
			if !slices.Contains(rc.before, role) && !isEndedRole(role) &&
				slices.Contains(const4contactus.SpaceMemberWellKnownRoles, role) {
				raises = true
			}
		}
	}
	if raises {
		return raisesMembership
	}
	return lowersMembership
}

func isSpaceRole(role string) bool {
	return slices.Contains(const4contactus.SpaceMemberWellKnownRoles, role)
}

// readsUserBriefs reports whether updateContactRoles needs the bound users'
// briefs of the space: only a well-known Space role can change one
// (userSpaceRolesOf). When the contact's own copies already end the
// membership, the ending routine reads the users itself, and the user briefs
// matter only to classify a request that could raise the membership or
// reverse an end.
func readsUserBriefs(roles dto4contactus.SetRolesRequest, endedByContact bool) bool {
	if !slices.ContainsFunc(roles.Add, isSpaceRole) && !slices.ContainsFunc(roles.Remove, isSpaceRole) {
		return false
	}
	return !endedByContact ||
		slices.ContainsFunc(roles.Add, func(role string) bool { return isSpaceRole(role) && !isEndedRole(role) }) ||
		slices.ContainsFunc(roles.Remove, isEndedRole)
}

// updateContactRoles applies roles to params.Contact: the request's delta to
// each copy of its roles (contactRolesChange). It only reads (the user briefs
// of the bound users, when the request names a Space role) and changes memory;
// update_contact writes the result (writeContactRolesChange).
//
// Three gates run first, before anything is changed or written:
//   - the role-write rule on the REQUESTED roles (validateContactRoleWrite);
//   - the membership rule on what the request does to ANY copy
//     (authorizeContactChange with contactRolesChange.classify);
//   - ending an UNBOUND contact that holds an authority-conferring role on
//     either copy needs a membership manager, as remove_space_member and
//     archive_contact do: the ending routine strips those roles, and only an
//     authorised caller may remove one.
//
// A membership of a BOUND contact that the request ends by leaving no Space
// role is recorded as ex-member on both copies.
//
// A request that changes no copy returns nil and writes nothing.
func updateContactRoles(
	ctx context.Context, tx dal.ReadSession, params *dal4contactus.ContactWorkerParams, roles dto4contactus.SetRolesRequest,
) (*contactRolesChange, error) {
	if err := validateContactRoleWrite(params, roles); err != nil {
		return nil, err
	}
	module, contact := params.SpaceModuleEntry.Data, params.Contact
	change := &contactRolesChange{document: rolesCopy{
		before: contact.Data.Roles, after: applyRolesDelta(contact.Data.Roles, roles.Add, roles.Remove)}}
	brief := module.GetContactBriefByContactID(contact.ID)
	if brief != nil {
		change.brief = &rolesCopy{before: brief.Roles, after: applyRolesDelta(brief.Roles, roles.Add, roles.Remove)}
	}
	binding := bindingOf(module, contact)
	endedByContact := membershipEnded(change.document.after) || (change.brief != nil && holdsEndedRole(change.brief.after))
	if readsUserBriefs(roles, endedByContact) {
		for _, userID := range binding.userIDs() {
			user, err := readLinkedUserOfContact(ctx, tx, params.Space.ID, contact.ID, userID)
			if err != nil {
				return nil, err
			}
			if user != nil {
				userRoles := user.Data.GetUserSpaceInfoByID(params.Space.ID).Roles
				change.users = append(change.users, rolesCopy{user: user, before: userRoles,
					after: applyRolesDelta(userRoles, userSpaceRolesOf(roles.Add), roles.Remove)})
			}
		}
	}
	if !slices.ContainsFunc(change.copies(), rolesCopy.changed) {
		return nil, nil
	}
	if err := authorizeContactChange(params.ContactusSpaceWorkerParams, contact, change.classify()); err != nil {
		return nil, err
	}
	change.ended = endedByContact || slices.ContainsFunc(change.users, func(rc rolesCopy) bool { return len(rc.after) == 0 })
	if change.ended && !binding.isBound() && len(authorityRolesOf(module, contact)) > 0 {
		if err := authorizeMembershipChange(params.ContactusSpaceWorkerParams, contact, true); err != nil {
			return nil, err
		}
	}
	if change.ended && binding.isBound() && !holdsEndedRole(change.document.after) &&
		(change.brief == nil || !holdsEndedRole(change.brief.after)) {
		// The membership ended by "no Space role left": it is recorded as
		// ex-member on both copies, so that, like any other ended
		// membership, only a manager takes it back -- every admission gate
		// refuses an ex-member (Fable review round 5, minor 4).
		change.document.after = append(change.document.after, const4contactus.SpaceMemberRoleExMember)
		if change.brief != nil {
			change.brief.after = append(change.brief.after, const4contactus.SpaceMemberRoleExMember)
		}
	}
	if change.document.changed() {
		contact.Data.Roles = change.document.after
		params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("roles", contact.Data.Roles))
	}
	if change.brief != nil && change.brief.changed() {
		brief.Roles = change.brief.after
	}
	return change, nil
}

// writeContactRolesChange writes what updateContactRoles decided, after
// every gate of update_contact. The brief's roles are queued by the caller,
// which owns the brief write. When the membership ended, the one ending
// routine runs (endContactMembership), bound or not: it strips the authority
// roles and, for a bound contact, revokes access and drops or repoints the
// user briefs. Otherwise each changed user brief gets its new roles as one
// leaf update.
func writeContactRolesChange(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams, change *contactRolesChange,
) error {
	if change.ended {
		return endContactMembership(ctx, tx, params, false)
	}
	for _, rc := range change.users {
		if !rc.changed() {
			continue
		}
		brief := rc.user.Data.GetUserSpaceInfoByID(params.Space.ID)
		brief.Roles = rc.after
		if err := txUpdate(ctx, tx, rc.user.Record.Key(), []update.Update{
			update.ByFieldPath(update.FieldPath{"spaces", string(params.Space.ID), "roles"}, brief.Roles),
		}); err != nil {
			return err
		}
	}
	return nil
}
