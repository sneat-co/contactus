package facade4contactus

import (
	"context"
	"maps"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
)

// ArchiveContact archives a space contact. When the contact binds a user of
// the Space, archiving also ends that user's access, like every other way of
// ending a membership (founder, 2026-12-26; REQ archive-ends-membership of
// spec/features/space-membership). Restoring the contact later does not give
// the access back: the person is added to the Space again on purpose.
func ArchiveContact(ctx facade.ContextWithUser, request dto4contactus.ContactRequest) (err error) {
	if err = request.Validate(); err != nil {
		return
	}

	return dal4contactus.RunContactWorker(ctx, request,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams) (err error) {
			return archiveContactTxWorker(ctx, tx, params)
		},
	)
}

// archiveContactTxWorker ends the membership through membershipEnding, the
// code SetContactsStatus and DeleteContact use, so the gate, the last-user
// and last-owner rules, the user-record change and the member-removal hook are
// theirs. A contact whose archiving ends nobody's membership only loses the member
// label, and keeps its brief.
//
// Archiving always needs the authority to remove a member
// (authorizeActingOnMembers), also for a contact that binds no user.
//
// The contact-record write is deliberately left QUEUED rather than issued
// here. dal4contactus.RunContactWorker calls applyContactUpdates on
// params.ContactUpdates after EVERY worker returns, so issuing it here as well
// would write the same record twice inside one transaction. See
// TestArchiveContact_WritesContactRecordOnce.
func archiveContactTxWorker(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams,
) (err error) {
	if err = params.GetRecords(ctx, tx); err != nil {
		return err
	}
	ending := newMembershipEnding(params.ContactusSpaceWorkerParams,
		[]dal4contactus.ContactEntry{params.Contact}, maps.Clone(params.SpaceModuleEntry.Data.Contacts))
	if err = ending.prepare(ctx, tx); err != nil {
		return err
	}
	ends, err := ending.gate(params.Contact)
	if err != nil {
		return err
	}
	if !ends {
		if err = authorizeMembershipChange(params); err != nil {
			return err
		}
		removeContactRoles(params)
		return nil
	}
	if err = ending.refuseEmptyingSpace(); err != nil {
		return err
	}
	if err = ending.refuseLosingLastOwner(); err != nil {
		return err
	}

	params.MembershipChanged = true
	params.SetUserContacts(ending.readUsers()) // before revoke edits the user records
	if params.SpaceModuleEntry.Data.HasContact(params.Contact.ID) {
		params.AddSpaceModuleUpdates(params.SpaceModuleEntry.Data.RemoveContact(params.Contact.ID))
	}
	removeContactRoles(params) // the brief is gone, so this is the document's role
	if err = ending.revoke(ctx, tx); err != nil {
		return err
	}
	for _, userID := range ending.lostAccess(params.Contact.ID) {
		params.AddUserWhoLostAccess(userID)
	}
	return nil
}
