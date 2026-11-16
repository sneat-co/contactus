package facade4contactus

import (
	"slices"

	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/strongo/slice"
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

	var callerRoles []const4contactus.SpaceMemberRole
	if callerBrief != nil {
		callerRoles = callerBrief.Roles
	}

	return facade4invitus.ValidateSpaceMemberRoleWrite(
		callerRoles, targetIsCaller, roles.Add, roles.Remove)
}

func updateContactRoles(params *dal4contactus.ContactWorkerParams, roles dto4contactus.SetRolesRequest) (updatedContactFields []string, err error) {
	if err = validateContactRoleWrite(params, roles); err != nil {
		return nil, err
	}
	var removedCount int
	var addedCount int
	params.Contact.Data.Roles, removedCount = slice.RemoveInPlace(params.Contact.Data.Roles, func(v string) bool {
		return slices.Contains(roles.Remove, v)
	})
	for _, role := range roles.Add {
		if !slices.Contains(params.Contact.Data.Roles, role) {
			addedCount++
			params.Contact.Data.Roles = append(params.Contact.Data.Roles, role)
		}
	}
	if removedCount > 0 || addedCount > 0 {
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
	}

	return updatedContactFields, err
}
