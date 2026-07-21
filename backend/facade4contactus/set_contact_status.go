package facade4contactus

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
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

func setContactsStatusTxWorker(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams,
	contactIDs []string, status string,
) (err error) {
	for _, contactID := range contactIDs {
		if err := setContactStatusTxWorker(ctx, tx, params, contactID, status); err != nil {
			return fmt.Errorf("failed to set status for contact id=[%s]: %w", contactID, err)
		}
	}
	return nil
}

func setContactStatusTxWorker(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams,
	contactID string, status string,
) (err error) {
	contact := dal4contactus.NewContactEntry(params.Space.ID, contactID)
	if err = tx.Get(ctx, contact.Record); err != nil {
		return fmt.Errorf("failed to get contact record: %w", err)
	}

	// The space module record (contacts brief) must be retrieved from the
	// database before we can query params.SpaceModuleEntry.Record.Exists() or
	// apply updates to it; without this it panics ("check if record exists
	// before it was retrieved").
	if err = params.GetRecords(ctx, tx); err != nil {
		return fmt.Errorf("failed to get space contacts brief record: %w", err)
	}

	var relatedContacts []dal4contactus.ContactEntry

	relatedContacts, err = GetRelatedContacts(ctx, tx, params.Space.ID, "child", 0, -1, []dal4contactus.ContactEntry{contact})
	if err != nil {
		return fmt.Errorf("failed to get descendant contacts: %w", err)
	}
	contactsToUpdate := append(relatedContacts, contact)
	contactKeys := make([]*record.Key, 0, len(contactsToUpdate))
	for _, contactToUpdate := range contactsToUpdate {
		if contactToUpdate.Data.Status != status {
			contactToUpdate.Data.Status = status
			contactKeys = append(contactKeys, contactToUpdate.Key)
			if err := contactToUpdate.Data.Validate(); err != nil {
				return err
			}
		}
	}
	if len(contactKeys) > 0 {
		if err := tx.UpdateMulti(ctx, contactKeys, []update.Update{
			update.ByFieldName("status", status),
		}); err != nil {
			return fmt.Errorf("failed to update contact records to set status to %v: %w", status, err)
		}
	}

	// Keep the space contacts brief in sync with the new status. AddSpaceModuleUpdates
	// records each update and marks the module record as changed so that
	// applySpaceModuleUpdates persists it (insert/update/delete-field) after the worker.
	switch status {
	case dbmodels.StatusArchived, dbmodels.StatusDeleted:
		for _, contactToUpdate := range contactsToUpdate {
			params.AddSpaceModuleUpdates(params.SpaceModuleEntry.Data.RemoveContact(contactToUpdate.ID))
		}
	case dbmodels.StatusActive:
		params.AddSpaceModuleUpdates(params.SpaceModuleEntry.Data.AddContact(contact.ID, &contact.Data.ContactBrief))
	}
	return nil
}
