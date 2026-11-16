package facade4contactus

import (
	"slices"

	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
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

// updateContactRoles applies roles to params.Contact. Two gates run first,
// before anything is changed: the role-write rule on the REQUESTED roles
// (validateContactRoleWrite), and the membership rule on what the request
// actually changes (authorizeContactChange with roleChange: invariants 1
// and 2 of user_binding.go). A request that changes nothing passes the second
// gate.
func updateContactRoles(params *dal4contactus.ContactWorkerParams, roles dto4contactus.SetRolesRequest) (updatedContactFields []string, err error) {
	if err = validateContactRoleWrite(params, roles); err != nil {
		return nil, err
	}
	current := params.Contact.Data.Roles
	removed := slices.DeleteFunc(slices.Clone(roles.Remove), func(role string) bool { return !slices.Contains(current, role) })
	kept := slices.DeleteFunc(slices.Clone(current), func(role string) bool { return slices.Contains(roles.Remove, role) })
	var added []string
	for _, role := range roles.Add {
		if !slices.Contains(kept, role) && !slices.Contains(added, role) {
			added = append(added, role)
		}
	}
	if len(added) == 0 && len(removed) == 0 {
		return nil, nil
	}
	if err = authorizeContactChange(params.ContactusSpaceWorkerParams, params.Contact, roleChange(added, removed)); err != nil {
		return nil, err
	}
	params.Contact.Data.Roles = append(kept, added...)
	updatedContactFields = append(updatedContactFields, "roles")
	params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("roles", params.Contact.Data.Roles))
	// The space-module BRIEF write is deliberately NOT queued here. Its sole
	// caller, updateContactTx, already owns it and knows which of the two
	// mutually exclusive forms is correct: contacts.<id>.roles when the brief
	// exists, or the whole contacts.<id> value (SetContactBrief) when it does
	// not. Queuing a contacts.<id>.roles update here as well produced an
	// illegal batch either way, because every SpaceModuleUpdates entry is
	// flushed as ONE tx.Update and the Firestore client rejects a batch that
	// holds a field path together with a prefix of it (or a duplicate of it),
	// client-side, before any RPC:
	//   - brief present: contacts.<id>.roles queued twice ->
	//     "field path [contacts <id> roles] cannot be used in the same update
	//     as [contacts <id> roles]"
	//   - brief absent:  contacts.<id>.roles + contacts.<id> ->
	//     "field path [contacts <id>] cannot be used in the same update as
	//     [contacts <id> roles]"
	// The in-memory test DB tolerates both orderings, so only an assertion on
	// the queued batch itself catches this -- see
	// TestUpdateContactRoles_QueuesOneLegalSpaceModuleUpdateBatch.

	return updatedContactFields, nil
}
