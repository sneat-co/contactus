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
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// SetContactsStatus sets contacts status
func SetContactsStatus(ctx facade.ContextWithUser, request dto4contactus.SetContactsStatusRequest) (err error) {
	if err = request.Validate(); err != nil {
		return
	}

	err = dal4contactus.RunContactusSpaceWorker(ctx, request.SpaceRequest,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams) (err error) {
			return setContactsStatusTxWorker(ctx, tx, params, request.ContactIDs, request.Status)
		},
	)
	if err != nil {
		return fmt.Errorf("failed to set contact status: %w", err)
	}
	return nil
}

// setContactsStatusTxWorker changes the status of every requested contact
// (plus each one's descendant cascade) inside a single transaction.
//
// Firestore transactions reject any read that happens after a write. The
// previous implementation looped per contact ID, reading that contact and its
// descendants and then writing its status update before moving to the next
// ID — safe only for a single-element request, since from the second
// iteration onward every read followed the prior iteration's write. This is
// restructured into a read-only collect phase (every read, for every
// requested ID) followed by a write-only apply phase (a single batched
// update), so the ordering holds no matter how many contact IDs are
// requested. See sneat-co/debtus PR #92 (collectAggregatesForCancellation /
// applyAggregatesForCancellation) for the same shape.
func setContactsStatusTxWorker(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams,
	contactIDs []string, status string,
) (err error) {
	// The space module record (contacts brief) must be retrieved from the
	// database before we can query params.SpaceModuleEntry.Record.Exists() or
	// apply updates to it; without this it panics ("check if record exists
	// before it was retrieved"). Read it once, up front, alongside every
	// other read this function performs.
	if err = params.GetRecords(ctx, tx); err != nil {
		return fmt.Errorf("failed to get space contacts brief record: %w", err)
	}

	topContacts, cascade, err := collectContactsForStatusChange(ctx, tx, params.Space.ID, contactIDs)
	if err != nil {
		return err
	}

	// A plain member may not change the status of a contact bound to another
	// user, whatever the status, nor remove its brief (archived/deleted remove
	// the brief of every contact of the cascade).
	removesBriefs := status == dbmodels.StatusArchived || status == dbmodels.StatusDeleted
	var touched []dal4contactus.ContactEntry
	for _, contact := range cascade {
		if contact.Data.Status != status || (removesBriefs && params.SpaceModuleEntry.Data.HasContact(contact.ID)) {
			touched = append(touched, contact)
		}
	}
	if err = authorizeBoundContactWrites(params, touched); err != nil {
		return err
	}
	if status == dbmodels.StatusActive {
		if err = restoreBriefs(params, topContacts); err != nil {
			return err
		}
	}

	// Archiving or deleting a member contact ends that membership exactly as
	// remove_space_member does (sneat-go#1399 B3). The user reads join the
	// read phase above; revokeSpaceAccess only writes.
	if removesBriefs {
		var ending []dal4contactus.ContactEntry
		for _, contact := range cascade {
			if contact.Data.Status != status {
				ending = append(ending, contact)
			}
		}
		if err = endContactMemberships(ctx, tx, params, ending); err != nil {
			return err
		}
	}

	return applyContactsStatusChange(ctx, tx, params, topContacts, cascade, status)
}

// collectContactsForStatusChange reads every requested contact and its
// "child" descendant cascade, deduplicated by contact ID. It only performs
// reads, so it is safe to run for every contact ID in a bulk request ahead of
// any write in the same transaction.
func collectContactsForStatusChange(
	ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, contactIDs []string,
) (topContacts []dal4contactus.ContactEntry, cascade []dal4contactus.ContactEntry, err error) {
	topContacts = make([]dal4contactus.ContactEntry, 0, len(contactIDs))
	seen := make(map[string]bool, len(contactIDs))
	for _, contactID := range contactIDs {
		contact := dal4contactus.NewContactEntry(spaceID, contactID)
		if err = tx.Get(ctx, contact.Record); err != nil {
			return nil, nil, fmt.Errorf("failed to get contact record id=[%s]: %w", contactID, err)
		}
		topContacts = append(topContacts, contact)

		var relatedContacts []dal4contactus.ContactEntry
		relatedContacts, err = GetRelatedContacts(ctx, tx, spaceID, "child", 0, -1, []dal4contactus.ContactEntry{contact})
		if err != nil {
			return nil, nil, fmt.Errorf("failed to get descendant contacts for contact id=[%s]: %w", contactID, err)
		}

		for _, c := range append(relatedContacts, contact) {
			if !seen[c.ID] {
				seen[c.ID] = true
				cascade = append(cascade, c)
			}
		}
	}
	return topContacts, cascade, nil
}

// applyContactsStatusChange mutates and validates every changed contact in
// memory, persists them with a single batched update, and queues the space
// contacts-brief updates (applied after the whole worker returns, see
// applySpaceModuleUpdates). It must only run after every read for the whole
// request has completed.
func applyContactsStatusChange(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams,
	topContacts []dal4contactus.ContactEntry, cascade []dal4contactus.ContactEntry, status string,
) (err error) {
	// Bulk status writes bypass ContactWorker, so capture each contact's
	// original scalar authority facts before mutation. The epoch rotation below
	// is a write cause, not proof of a genuine transition.
	type statusChangedContact struct {
		contact dal4contactus.ContactEntry
		before  contract4contactus.ContactAuthorityState
	}
	contactKeys := make([]*record.Key, 0, len(cascade))
	changedContacts := make([]statusChangedContact, 0, len(cascade))
	for _, contactToUpdate := range cascade {
		if contactToUpdate.Data.Status != status {
			changedContacts = append(changedContacts, statusChangedContact{
				contact: contactToUpdate,
				before:  dal4contactus.NewContactAuthorityState(contactToUpdate.Data.ContactBase),
			})
			contactToUpdate.Data.Status = status
			contactKeys = append(contactKeys, contactToUpdate.Key)
			if err = contactToUpdate.Data.Validate(); err != nil {
				return err
			}
		}
	}
	if len(contactKeys) > 0 {
		epochs := new(briefs4contactus.ContactBase)
		epochs.RotateAuthorityGenerations()
		updates := []update.Update{
			update.ByFieldName("status", status),
			update.ByFieldName("membershipGeneration", epochs.MembershipGeneration),
			update.ByFieldName("bindingGeneration", epochs.BindingGeneration),
		}
		if status == dbmodels.StatusArchived || status == dbmodels.StatusDeleted {
			// Membership ends and the documents survive, so they keep no
			// authority role (rolesAfterMembershipEnd).
			ending := make([]dal4contactus.ContactEntry, 0, len(changedContacts))
			for _, changed := range changedContacts {
				ending = append(ending, changed.contact)
			}
			err = updateContactsEndingMembership(ctx, tx, ending, updates)
		} else {
			err = tx.UpdateMulti(ctx, contactKeys, updates)
		}
		if err != nil {
			return fmt.Errorf("failed to update contact records to set status to %v: %w", status, err)
		}
		for _, changed := range changedContacts {
			changed.contact.Data.MembershipGeneration = epochs.MembershipGeneration
			changed.contact.Data.BindingGeneration = epochs.BindingGeneration
			transitionKind := contract4contactus.ClassifyContactAuthorityTransition(&changed.before, dal4contactus.NewContactAuthorityState(changed.contact.Data.ContactBase))
			if err = dal4contactus.InsertContactAuthorityEvent(ctx, tx, params.Space.ID, changed.contact.ID, changed.contact.Data.ContactBase, params.Started, transitionKind); err != nil {
				return err
			}
		}
	}

	// Keep the space contacts brief in sync with the new status. AddSpaceModuleUpdates
	// records each update and marks the module record as changed so that
	// applySpaceModuleUpdates persists it (insert/update/delete-field) after the worker.
	switch status {
	case dbmodels.StatusArchived, dbmodels.StatusDeleted:
		for _, contactToUpdate := range cascade {
			params.AddSpaceModuleUpdates(params.SpaceModuleEntry.Data.RemoveContact(contactToUpdate.ID))
		}
	}
	return nil
}

// restoreBriefs gives every requested contact that has no brief its brief
// back, for set_contacts_status active. Each restore is gated first
// (authorizeBriefRestore), in the read phase, and is added to the in-memory
// record at once, so a second requested contact bound to the same user is a
// second binding. It only queues.
func restoreBriefs(params *dal4contactus.ContactusSpaceWorkerParams, topContacts []dal4contactus.ContactEntry) error {
	for _, contact := range topContacts {
		// Only (re)add a brief entry that is not already there -- typically
		// one a prior Archived/Deleted transition removed via RemoveContact.
		// AddContact replaces the WHOLE contacts.<id> value with the freshly
		// read ContactBrief; calling it unconditionally would silently erase
		// any field an extension had written into an ALREADY-PRESENT entry by
		// field path (not modeled on ContactBrief) every time this contact
		// was merely re-confirmed Active, even when nothing about it changed.
		if params.SpaceModuleEntry.Data.HasContact(contact.ID) {
			continue
		}
		if err := authorizeBriefRestore(params, contact); err != nil {
			return err
		}
		params.AddSpaceModuleUpdates(params.SpaceModuleEntry.Data.AddContact(contact.ID, &contact.Data.ContactBrief))
	}
	return nil
}
