package facade4contactus

import (
	"fmt"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// AuthorizeInviteToContact gates creating (or reusing) a personal invite onto
// params.Contact, which params must have read: the invitus contactus adapter
// calls it from the invite-creation transaction, before anything is written.
//
// Nobody may invite onto a contact that is not active: an archived or deleted
// contact may still have a brief left behind by old data (Carbon review B4,
// round 5), and a claim onto it would admit its user. Anyone in the space may
// invite onto an active unbound contact or their own. An invite onto a
// contact that names ANOTHER user on either copy (contactBinding, invariant
// 4), or holding "excluded" or "ex-member", needs membership-management
// authority (canManageMembership): without this gate a plain member could
// invite an evicted user back onto their own contact and so reverse a
// manager's eviction (Carbon review B1, round 3). A contact that does not
// exist is left to invitus, which reports it.
func AuthorizeInviteToContact(params *dal4contactus.ContactWorkerParams) error {
	module, contact := params.SpaceModuleEntry.Data, params.Contact
	if !contact.Record.Exists() {
		return nil
	}
	if contact.Data.Status != dbmodels.StatusActive {
		return fmt.Errorf("%w: cannot invite onto a contact that is not active", facade.ErrForbidden)
	}
	if !holdsEndedMembershipRole(module, contact) && !bindingOf(module, contact).namesAnotherUser(params.UserID()) {
		return nil
	}
	if callerBrief, _ := callerAuthorityOverContact(params.ContactusSpaceWorkerParams, contact); canManageMembership(callerBrief) {
		return nil
	}
	return fmt.Errorf("%w: only a membership manager may invite onto a contact bound to another user, excluded or an ex-member",
		facade.ErrForbidden)
}

// RefuseInviteClaimOntoEndedMembership refuses claiming (accepting or
// declining) a personal invite onto contact, by the caller of params, when
// the contact is not active, holds "excluded" or "ex-member" (as
// ensure_space_member refuses admitting it: the role is removed first,
// through update_contact), or names another user than the claimant on either
// copy (invariant 4; invitus checks the brief only). Without it an invite
// minted before the eviction put the evicted user straight back into the
// space.
//
// The adapter applies it only once invitus has checked the invite's Space and
// PIN (invariant 5), so the answer to a caller without them does not depend
// on the contact's state.
func RefuseInviteClaimOntoEndedMembership(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry) error {
	if !contact.Record.Exists() {
		return nil
	}
	module := params.SpaceModuleEntry.Data
	if contact.Data.Status != dbmodels.StatusActive || holdsEndedMembershipRole(module, contact) ||
		bindingOf(module, contact).namesAnotherUser(params.UserID()) {
		return fmt.Errorf("%w: the invited contact is not active, is excluded from the space or is an ex-member, or is bound to another user",
			facade.ErrForbidden)
	}
	return nil
}
