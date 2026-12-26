package facade4contactus

import (
	"slices"

	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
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
	if err := facade4invitus.CheckClientAssignedSpaceRoles(params.Space.ID, roles.Add...); err != nil {
		return err
	}
	if err := facade4invitus.CheckClientAssignedSpaceRoles(params.Space.ID, roles.Remove...); err != nil {
		return err
	}
	callerBrief, targetIsCaller := callerAuthorityOverContact(params)

	var callerRoles []const4contactus.SpaceMemberRole
	if callerBrief != nil {
		callerRoles = callerBrief.Roles
	}

	return facade4invitus.ValidateSpaceMemberRoleWrite(
		callerRoles, targetIsCaller, roles.Add, roles.Remove)
}

// authorizeBriefRoleChange gates the effective change of a brief's roles from
// before to after with the rules of validateContactRoleWrite: an added or
// removed authority-conferring role needs a caller with a grantor role, and
// nobody may add one to their own contact.
func authorizeBriefRoleChange(params *dal4contactus.ContactWorkerParams, before, after []const4contactus.SpaceMemberRole) error {
	added := slices.DeleteFunc(slices.Clone(after), func(role string) bool { return slices.Contains(before, role) })
	removed := slices.DeleteFunc(slices.Clone(before), func(role string) bool { return slices.Contains(after, role) })
	callerBrief, targetIsCaller := callerAuthorityOverContact(params)
	var callerRoles []const4contactus.SpaceMemberRole
	if callerBrief != nil {
		callerRoles = callerBrief.Roles
	}
	return facade4invitus.ValidateSpaceMemberRoleWrite(callerRoles, targetIsCaller, added, removed)
}

// callerAuthorityOverContact resolves, for the contact this worker is about to
// write, the caller's OWN brief in the same space (the thing every role gate in
// this package reads as authority) and whether the target contact IS the
// caller's own.
//
// Two ways the target can be the caller's own contact: the brief lookup
// resolves to it, or the contact document is bound to the caller's uid. Both
// are checked, because a contact whose uid is set but whose brief has drifted
// must not become a self-elevation loophole.
//
// Extracted verbatim from validateContactRoleWrite so validateContactArchive
// resolves the caller identically. A second, subtly different copy of this
// resolution is exactly how a gate develops a hole.
func callerAuthorityOverContact(
	params *dal4contactus.ContactWorkerParams,
) (callerBrief *briefs4contactus.ContactBrief, targetIsCaller bool) {
	callerUserID := params.UserID()
	_, callerBrief = params.SpaceModuleEntry.Data.GetContactBriefByUserID(callerUserID)
	// The target's own brief and document decide whether it is the caller's,
	// not a first-match lookup of the caller's brief, which with two legacy
	// briefs binding the caller could name the other one.
	targetBrief := params.SpaceModuleEntry.Data.Contacts[params.Contact.ID]
	targetIsCaller = (targetBrief != nil && callerUserID != "" && targetBrief.UserID == callerUserID) ||
		(params.Contact.Data.UserID != "" && params.Contact.Data.UserID == callerUserID)
	return callerBrief, targetIsCaller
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

// removeContactRoles drops the space-member role from a contact being archived
// -- from the contact DOCUMENT and from that contact's brief in the contactus
// space-module record -- and QUEUES both writes. It queues nothing at all when
// the contact does not hold the role. It ends nobody's access: when archiving
// ends a membership, archiveContactTxWorker removes the brief first, so that
// only the document is left to change here.
//
// Every part of that was broken before, and ArchiveContact is its only caller,
// so archiving any contact carrying "member" failed outright:
//
//   - The space-module update was appended straight to
//     params.SpaceModuleUpdates, which does not mark the record as changed, so
//     dal4spaceus.applySpaceModuleUpdates rejected the whole transaction with
//     "space module record should be marked as changed before applying
//     updates". params.AddSpaceModuleUpdates does both -- and, because it
//     appends only when there is something to append, it also keeps the
//     no-roles case out of applySpaceModuleUpdates' "marked changed, nothing
//     queued" branch, which is a wholesale tx.Set of the record decoded through
//     dbo4contactus.ContactusSpaceDbo and would erase every extension-owned
//     field that struct does not model.
//   - The field path was built as
//     fmt.Sprintf("contacts.%s.roles.%s", contact.ID, u.FieldName()).
//     update.ByFieldName splits its argument on ".", and RolesField.RemoveRole
//     names its update "roles", so this addressed contacts.<id>.roles.roles --
//     indexing "roles", an ARRAY of strings, as though it were a map.
//   - The value written was contact.Data.Roles, which nothing here modified, so
//     even at a legal path it would have written the member role straight back
//     while leaving the contact document untouched.
//
// The new array is written whole at the contacts.<id>.roles leaf. That is the
// form update_contact.go's updateContactBriefField and
// with.RolesField.RemoveRole already use, and the only one available:
// dal-go/record's update package offers DeleteField and no array-remove
// sentinel, so a read-modify-write of the slice inside the transaction that
// read it is the whole vocabulary. It is also legal to batch, being a leaf that
// no other queued path is a prefix of --
// TestArchiveContact_QueuesOneLegalSpaceModuleUpdateBatch pins that.
func removeContactRoles(params *dal4contactus.ContactWorkerParams) {
	contact := params.Contact

	// Queued, not written: dal4contactus.RunContactWorker flushes
	// params.ContactUpdates through applyContactUpdates after the worker
	// returns. Same shape as removeSpaceMemberTx, including its
	// Record.Exists() guard -- benign today (a missing record decodes to a
	// zero ContactDbo whose nil Roles make RemoveRole queue nothing) but a
	// latent tx.Update against a non-existent document the moment ContactDbo
	// gains a default role.
	if contact.Record.Exists() {
		params.ContactUpdates = append(params.ContactUpdates,
			contact.Data.RemoveRole(const4contactus.SpaceMemberRoleMember)...)
	}

	contactBrief := params.SpaceModuleEntry.Data.GetContactBriefByContactID(contact.ID)
	if contactBrief == nil {
		return
	}
	if len(contactBrief.RemoveRole(const4contactus.SpaceMemberRoleMember)) > 0 {
		params.AddSpaceModuleUpdates(update.ByFieldPath(
			contactBriefFieldPath(contact.ID, "roles"), contactBrief.Roles))
	}
}
