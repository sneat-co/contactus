package facade4contactus

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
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

	var subContacts []dal4contactus.ContactEntry
	subContacts, err = GetRelatedContacts(ctx, tx, params.Space.ID, RelatedAsChild, 0, -1, []dal4contactus.ContactEntry{contact})
	if err != nil {
		return fmt.Errorf("failed to get related contacts: %w", err)
	}

	if err := params.Space.Data.Validate(); err != nil {
		return err
	}

	//params.SpaceUpdates = append(params.SpaceUpdates, updateSpaceDtoWithNumberOfContact(len(params.SpaceModuleEntry.Data.Contacts)))

	// Bulk delete bypasses ContactWorker, so capture each contact's original
	// scalar authority facts before the status mutation. Epoch rotation below is
	// a write cause, never proof of a native transition.
	type deletedContactChange struct {
		contact dal4contactus.ContactEntry
		before  contract4contactus.ContactAuthorityState
	}
	changedContacts := make([]deletedContactChange, 0, len(subContacts)+1)
	uniqueContacts := make([]dal4contactus.ContactEntry, 0, len(subContacts)+1)
	seen := make(map[string]bool, len(subContacts)+1)
	for _, candidate := range append(subContacts, contact) {
		if seen[candidate.ID] {
			continue // a contact reachable twice in the cascade is handled once
		}
		seen[candidate.ID] = true
		uniqueContacts = append(uniqueContacts, candidate)
		if candidate.Data.Status == dbmodels.StatusDeleted {
			continue
		}
		changedContacts = append(changedContacts, deletedContactChange{
			contact: candidate,
			before:  dal4contactus.NewContactAuthorityState(candidate.Data.ContactBase),
		})
	}
	// Every user read happens before the first write below (Firestore
	// transactions refuse a read after a write). Deleting a member contact ends
	// that membership exactly as remove_space_member does (sneat-go#1399 B3).
	// It runs BEFORE the briefs leave the in-memory module record below: the
	// authorisation resolves the caller through their own brief there.
	contactsToDelete := make([]dal4contactus.ContactEntry, 0, len(changedContacts))
	for _, changed := range changedContacts {
		contactsToDelete = append(contactsToDelete, changed.contact)
	}
	// Every contact of the cascade loses its brief, so each one bound to a
	// user is authorised, whatever its status.
	if err = authorizeBoundContactWrites(params, uniqueContacts); err != nil {
		return err
	}
	if err = endContactMemberships(ctx, tx, params, contactsToDelete); err != nil {
		return err
	}
	// Every contact of the cascade leaves the contactus module record,
	// children included, as set_contacts_status does for its cascade: a
	// child's brief left behind kept its userID binding and its roles, which
	// facade4invitus reads as the inviter's authority (Carbon review B3).
	// AddSpaceModuleUpdates both records the update and marks the space module
	// record as changed, which applySpaceModuleUpdates requires before it will
	// persist the update (a raw append to SpaceModuleUpdates fails that guard).
	for _, c := range uniqueContacts {
		params.AddSpaceModuleUpdates(params.SpaceModuleEntry.Data.RemoveContact(c.ID))
	}
	if len(changedContacts) == 0 {
		return nil
	}
	epochs := new(briefs4contactus.ContactBase)
	epochs.RotateAuthorityGenerations()
	contactsUpdates := []update.Update{update.ByFieldName("status", dbmodels.StatusDeleted), update.ByFieldName("membershipGeneration", epochs.MembershipGeneration), update.ByFieldName("bindingGeneration", epochs.BindingGeneration)}
	// The documents survive (soft delete), so they keep no authority role
	// (rolesAfterMembershipEnd).
	if err = updateContactsEndingMembership(ctx, tx, contactsToDelete, contactsUpdates); err != nil {
		return fmt.Errorf("failed to set contacts status to %v: %w", contactsUpdates[0].Value(), err)
	}
	for _, changed := range changedContacts {
		changed.contact.Data.Status = dbmodels.StatusDeleted
		changed.contact.Data.MembershipGeneration = epochs.MembershipGeneration
		changed.contact.Data.BindingGeneration = epochs.BindingGeneration
		transitionKind := contract4contactus.ClassifyContactAuthorityTransition(&changed.before, dal4contactus.NewContactAuthorityState(changed.contact.Data.ContactBase))
		if err = dal4contactus.InsertContactAuthorityEvent(ctx, tx, params.Space.ID, changed.contact.ID, changed.contact.Data.ContactBase, params.Started, transitionKind); err != nil {
			return err
		}
	}
	//if err = tx.DeleteMulti(ctx, contactKeysToDelete); err != nil {
	//	return fmt.Errorf("failed to delete contacts: %w", err)
	//}
	return nil
}
