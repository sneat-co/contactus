package facade4contactus

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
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

	var subContacts []dal4contactus.ContactEntry
	subContacts, err = GetRelatedContacts(ctx, tx, params.Space.ID, RelatedAsChild, 0, -1, []dal4contactus.ContactEntry{contact})
	if err != nil {
		return fmt.Errorf("failed to get related contacts: %w", err)
	}

	// AddSpaceModuleUpdates both records the update and marks the space module
	// record as changed, which applySpaceModuleUpdates requires before it will
	// persist the update (a raw append to SpaceModuleUpdates fails that guard).
	params.AddSpaceModuleUpdates(params.SpaceModuleEntry.Data.RemoveContact(contactID))

	if err := params.Space.Data.Validate(); err != nil {
		return err
	}

	//params.SpaceUpdates = append(params.SpaceUpdates, updateSpaceDtoWithNumberOfContact(len(params.SpaceModuleEntry.Data.Contacts)))

	changedContacts := make([]dal4contactus.ContactEntry, 0, len(subContacts)+1)
	contactKeysToDelete := make([]*record.Key, 0, len(subContacts)+1)
	for _, candidate := range append(subContacts, contact) {
		if candidate.Data.Status == dbmodels.StatusDeleted {
			continue
		}
		changedContacts = append(changedContacts, candidate)
		contactKeysToDelete = append(contactKeysToDelete, candidate.Key)
	}
	if len(changedContacts) == 0 {
		return nil
	}
	epochs := new(briefs4contactus.ContactBase)
	epochs.RotateAuthorityGenerations()
	contactsUpdates := []update.Update{update.ByFieldName("status", dbmodels.StatusDeleted), update.ByFieldName("membershipGeneration", epochs.MembershipGeneration), update.ByFieldName("bindingGeneration", epochs.BindingGeneration)}
	if err = tx.UpdateMulti(ctx, contactKeysToDelete, contactsUpdates); err != nil {
		return fmt.Errorf("failed to set contacts status to %v: %w", contactsUpdates[0].Value(), err)
	}
	for _, changed := range changedContacts {
		changed.Data.Status = dbmodels.StatusDeleted
		changed.Data.MembershipGeneration = epochs.MembershipGeneration
		changed.Data.BindingGeneration = epochs.BindingGeneration
		if err = dal4contactus.InsertContactAuthorityEvent(ctx, tx, params.Space.ID, changed.ID, changed.Data.ContactBase, params.Started); err != nil {
			return err
		}
	}
	//if err = tx.DeleteMulti(ctx, contactKeysToDelete); err != nil {
	//	return fmt.Errorf("failed to delete contacts: %w", err)
	//}
	return nil
}
