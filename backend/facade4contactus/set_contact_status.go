package facade4contactus

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"slices"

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
	if err = dal4contactus.ValidateCallerBindings(ctx, tx, params.Space.ID, params.SpaceModuleEntry.Data, params.UserID()); err != nil {
		return err
	}

	topContacts, cascade, err := collectContactsForStatusChange(ctx, tx, params.Space.ID, contactIDs)
	if err != nil {
		return err
	}
	return changeContactsStatus(ctx, tx, params, topContacts, cascade, status)
}

// changeContactsStatus sets status on every contact of cascade (the
// requested topContacts and their child cascades, read already), for
// set_contacts_status, archive_contact and delete_contact.
//
// archived and deleted end the membership of EVERY contact of the cascade
// through the one routine (endMemberships, briefs removed), including a
// contact already in that status that still holds authority, a brief, a
// listing or a user brief (Carbon review M6, round 3). The other status,
// active, reverses an ended membership: every contact it reactivates needs a
// membership manager (authorizeContactChange, reversesEnd), and it gives a
// brief back to every requested contact and every contact it reactivates
// (restoreBriefs).
func changeContactsStatus(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams,
	topContacts, cascade []dal4contactus.ContactEntry, status string,
) (err error) {
	changesStatus := func(contact dal4contactus.ContactEntry) bool { return contact.Data.Status != status }
	before := make(map[string]contract4contactus.ContactAuthorityState, len(cascade))
	for _, contact := range cascade {
		before[contact.ID] = dal4contactus.NewContactAuthorityState(contact.Data.ContactBase)
	}
	var writes []contactStatusWrite
	if status == dbmodels.StatusArchived || status == dbmodels.StatusDeleted {
		var ended []endedMembership
		if ended, err = endMemberships(ctx, tx, params, cascade, true, changesStatus); err != nil {
			return err
		}
		for _, e := range ended {
			writes = append(writes, contactStatusWrite{contact: e.contact, before: before[e.contact.ID], rolesDropped: e.rolesDropped})
		}
	} else {
		var changing []dal4contactus.ContactEntry
		for _, contact := range cascade {
			if changesStatus(contact) {
				changing = append(changing, contact)
				writes = append(writes, contactStatusWrite{contact: contact, before: before[contact.ID]})
			}
		}
		// The one other status is active (SetContactsStatusRequest.Validate):
		// reactivating reverses an ended membership (invariant 2 of
		// user_binding.go), bound or not.
		for _, contact := range changing {
			if err = authorizeContactChange(params, contact, reversesEnd); err != nil {
				return err
			}
		}
		if err = restoreBriefs(params, append(slices.Clone(topContacts), changing...)); err != nil {
			return err
		}
	}
	return writeContactsStatus(ctx, tx, params, writes, status)
}

// contactStatusWrite is one contact document changeContactsStatus writes,
// with its authority state before the change.
type contactStatusWrite struct {
	contact      dal4contactus.ContactEntry
	before       contract4contactus.ContactAuthorityState
	rolesDropped bool
}

// writeContactsStatus writes every contact of writes once -- its status where
// it changes, its roles where endMemberships dropped any, new authority epochs
// -- and its authority event. Contacts whose only change is the status share
// one tx.UpdateMulti. It only writes.
func writeContactsStatus(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams,
	writes []contactStatusWrite, status string,
) error {
	if len(writes) == 0 {
		return nil
	}
	epochs := new(briefs4contactus.ContactBase)
	epochs.RotateAuthorityGenerations()
	epochUpdates := []update.Update{
		update.ByFieldName("membershipGeneration", epochs.MembershipGeneration),
		update.ByFieldName("bindingGeneration", epochs.BindingGeneration),
	}
	statusOnly := make([]*record.Key, 0, len(writes))
	for _, w := range writes {
		updates := slices.Clone(epochUpdates)
		statusChanges := w.contact.Data.Status != status
		if statusChanges {
			w.contact.Data.Status = status
			updates = append(updates, update.ByFieldName("status", status))
		}
		if err := w.contact.Data.Validate(); err != nil {
			return err
		}
		if !w.rolesDropped && statusChanges {
			statusOnly = append(statusOnly, w.contact.Key)
			continue
		}
		if w.rolesDropped {
			updates = append(updates, update.ByFieldName("roles", w.contact.Data.Roles))
		}
		if err := tx.Update(ctx, w.contact.Key, updates); err != nil {
			return fmt.Errorf("failed to update contact record to set status to %v: %w", status, err)
		}
	}
	if len(statusOnly) > 0 {
		if err := tx.UpdateMulti(ctx, statusOnly, append(slices.Clone(epochUpdates), update.ByFieldName("status", status))); err != nil {
			return fmt.Errorf("failed to update contact records to set status to %v: %w", status, err)
		}
	}
	for _, w := range writes {
		w.contact.Data.MembershipGeneration = epochs.MembershipGeneration
		w.contact.Data.BindingGeneration = epochs.BindingGeneration
		transitionKind := contract4contactus.ClassifyContactAuthorityTransition(&w.before, dal4contactus.NewContactAuthorityState(w.contact.Data.ContactBase))
		if err := dal4contactus.InsertContactAuthorityEvent(ctx, tx, params.Space.ID, w.contact.ID, w.contact.Data.ContactBase, params.Started, transitionKind); err != nil {
			return err
		}
	}
	return nil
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

// restoreBriefs gives every one of contacts (the requested ones and the ones
// set_contacts_status active reactivates) that has no brief its brief back. Each restore is gated first
// (authorizeBriefRestore), in the read phase, and is added to the in-memory
// record at once, so a second requested contact bound to the same user is a
// second binding. It only queues.
func restoreBriefs(params *dal4contactus.ContactusSpaceWorkerParams, contacts []dal4contactus.ContactEntry) error {
	for _, contact := range contacts {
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
		params.AddSpaceModuleUpdates(params.SpaceModuleEntry.Data.AddContact(contact.ID, restoredBrief(contact, nil)))
	}
	return nil
}

// restoredBrief is the brief a contact that has none gets back from its
// document (restoreBriefs, update_contact's rebuild): the document's brief
// fields, and roles built as a NEW copy by the one role-write primitive
// (roleWrite.fresh), from the document with no brief beside it, so it carries
// no authority-conferring role (an ended contact never brings authority back;
// a manager grants it again explicitly through update_contact) but one the
// same request granted, gated, and the document holds (granted).
func restoredBrief(contact dal4contactus.ContactEntry, granted []string) *briefs4contactus.ContactBrief {
	grant := roleWrite{grant: slices.DeleteFunc(slices.Clone(granted), func(role string) bool {
		return !slices.Contains(contact.Data.Roles, role)
	})}
	brief := contact.Data.ContactBrief
	brief.Roles = grant.fresh(briefCopy, contact.Data.Roles, nil)
	return &brief
}
