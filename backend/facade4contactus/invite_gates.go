package facade4contactus

import (
	"fmt"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
)

// AuthorizeInviteToContact gates creating (or reusing) a personal invite onto
// params.Contact, which params must have read: the invitus contactus adapter
// calls it from the invite-creation transaction, before anything is written.
//
// Anyone in the space may invite onto an unbound contact or their own. An
// invite onto a contact bound to ANOTHER user (boundUserID), or holding
// "excluded" or "ex-member", needs membership-management authority
// (canManageMembership): without this gate a plain member could invite an
// evicted user back onto their own contact and so reverse a manager's
// eviction (Carbon review B1, round 3). A contact that does not exist is left
// to invitus, which reports it.
func AuthorizeInviteToContact(params *dal4contactus.ContactWorkerParams) error {
	module, contact := params.SpaceModuleEntry.Data, params.Contact
	if !contact.Record.Exists() {
		return nil
	}
	bound := boundUserID(module, contact)
	if !holdsEndedMembershipRole(module, contact) && (bound == "" || bound == params.UserID()) {
		return nil
	}
	if _, callerBrief := callerContact(module, params.UserID()); canManageMembership(callerBrief) {
		return nil
	}
	return fmt.Errorf("%w: only a membership manager may invite onto a contact bound to another user, excluded or an ex-member",
		facade.ErrForbidden)
}

// RefuseInviteClaimOntoEndedMembership refuses claiming (accepting or
// declining) a personal invite onto contact when it holds "excluded" or
// "ex-member", as ensure_space_member refuses admitting it: the role is
// removed first, through update_contact. Without it an invite minted before
// the eviction put the evicted user straight back into the space.
func RefuseInviteClaimOntoEndedMembership(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry) error {
	if contact.Record.Exists() && holdsEndedMembershipRole(params.SpaceModuleEntry.Data, contact) {
		return fmt.Errorf("%w: the invited contact is excluded from the space or is an ex-member", facade.ErrForbidden)
	}
	return nil
}
