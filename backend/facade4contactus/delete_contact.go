package facade4contactus

import (
	"context"
	"fmt"
	"maps"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/validation"
)

// DeleteContact deletes space contact
func DeleteContact(ctx facade.ContextWithUser, request dto4contactus.ContactRequest) (err error) {
	if err = request.Validate(); err != nil {
		return
	}

	return dal4contactus.RunContactusSpaceWorker(ctx, request.SpaceRequest,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams) (err error) {
			return deleteContactTxWorker(ctx, tx, params, request.ContactID)
		},
	)
}

func deleteContactTxWorker(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams,
	contactID string,
) (err error) {
	if contactID == string(params.Space.ID) {
		return validation.NewErrBadRequestFieldValue("contactID", "cannot delete contact that represents space/company itself")
	}
	contact := dal4contactus.NewContactEntry(params.Space.ID, contactID)
	if err = params.GetRecords(ctx, tx, contact.Record); err != nil {
		return err
	}
	if !contact.Record.Exists() {
		return fmt.Errorf("contact %q does not exist", contactID)
	}

	var subContacts []dal4contactus.ContactEntry
	subContacts, err = GetRelatedContacts(ctx, tx, params.Space.ID, RelatedAsChild, 0, -1, []dal4contactus.ContactEntry{contact})
	if err != nil {
		return fmt.Errorf("failed to get related contacts: %w", err)
	}
	// Every document of the cascade must exist, checked up front: before the
	// membership gate, and before anything is written.
	for _, descendant := range subContacts {
		if !descendant.Record.Exists() {
			return fmt.Errorf("descendant contact %q of contact %q does not exist", descendant.ID, contactID)
		}
	}

	// The briefs as they were before this change, for the gate and the
	// member-removal hook: removing a member brief is a departure.
	briefsBefore := maps.Clone(params.SpaceModuleEntry.Data.Contacts)
	cascade := append(subContacts, contact)

	// Bulk delete bypasses ContactWorker, so capture each contact's original
	// scalar authority facts before the status mutation. Epoch rotation below is
	// a write cause, never proof of a native transition.
	type deletedContactChange struct {
		contact dal4contactus.ContactEntry
		before  contract4contactus.ContactAuthorityState
	}
	changedContacts := make([]deletedContactChange, 0, len(cascade))
	contactKeysToDelete := make([]*record.Key, 0, len(cascade))
	ending := newMembershipEnding(params, cascade, briefsBefore)
	if err = ending.prepare(ctx, tx); err != nil {
		return err
	}
	// Every gate runs before any brief is removed: the caller's own authority
	// is read from the briefs.
	for _, candidate := range cascade {
		ends, err := ending.gate(candidate)
		if err != nil {
			return err
		}
		// An already deleted document is skipped unless this deletion ends
		// the access of a user its brief still binds.
		if candidate.Data.Status == dbmodels.StatusDeleted && !ends {
			continue
		}
		changedContacts = append(changedContacts, deletedContactChange{
			contact: candidate,
			before:  dal4contactus.NewContactAuthorityState(candidate.Data.ContactBase),
		})
		contactKeysToDelete = append(contactKeysToDelete, candidate.Key)
	}

	// AddSpaceModuleUpdates both records the update and marks the space module
	// record as changed, which applySpaceModuleUpdates requires before it will
	// persist the update (a raw append to SpaceModuleUpdates fails that guard).
	// Every deleted contact loses its brief, descendants included: a brief left
	// behind would keep a deleted contact's member binding in the Space.
	if err = ending.refuseEmptyingSpace(); err != nil {
		return err
	}
	if err = ending.refuseLosingLastOwner(); err != nil {
		return err
	}

	params.AddSpaceModuleUpdates(params.SpaceModuleEntry.Data.RemoveContact(contactID))
	for _, descendant := range subContacts {
		if params.SpaceModuleEntry.Data.HasContact(descendant.ID) {
			params.AddSpaceModuleUpdates(params.SpaceModuleEntry.Data.RemoveContact(descendant.ID))
		}
	}

	if err := params.Space.Data.Validate(); err != nil {
		return err
	}

	//params.SpaceUpdates = append(params.SpaceUpdates, updateSpaceDtoWithNumberOfContact(len(params.SpaceModuleEntry.Data.Contacts)))

	if len(changedContacts) == 0 {
		return nil
	}
	// Evidence for the member-removal hook, from the records prepare read.
	userContacts := ending.readUsers()
	epochs := new(briefs4contactus.ContactBase)
	epochs.RotateAuthorityGenerations()
	contactsUpdates := []update.Update{update.ByFieldName("status", dbmodels.StatusDeleted), update.ByFieldName("membershipGeneration", epochs.MembershipGeneration), update.ByFieldName("bindingGeneration", epochs.BindingGeneration)}
	if err = tx.UpdateMulti(ctx, contactKeysToDelete, contactsUpdates); err != nil {
		return fmt.Errorf("failed to set contacts status to %v: %w", contactsUpdates[0].Value(), err)
	}
	if err = ending.revoke(ctx, tx); err != nil {
		return err
	}
	for _, changed := range changedContacts {
		changed.contact.Data.Status = dbmodels.StatusDeleted
		changed.contact.Data.MembershipGeneration = epochs.MembershipGeneration
		changed.contact.Data.BindingGeneration = epochs.BindingGeneration
		if err = dal4contactus.RecordContactAuthorityTransition(ctx, tx, params.SpaceModuleEntry.Data, userContacts, params.Space.ID, changed.contact.ID, &changed.before, briefsBefore[changed.contact.ID], changed.contact.Data.ContactBase, params.Started, ending.lostAccess(changed.contact.ID)...); err != nil {
			return err
		}
	}
	//if err = tx.DeleteMulti(ctx, contactKeysToDelete); err != nil {
	//	return fmt.Errorf("failed to delete contacts: %w", err)
	//}
	return nil
}
