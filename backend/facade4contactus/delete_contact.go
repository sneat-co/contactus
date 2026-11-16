package facade4contactus

import (
	"context"
	"fmt"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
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

	// A soft delete: status "deleted" on the contact and its whole child
	// cascade, which ends every membership among them through the one routine
	// set_contacts_status deleted uses (changeContactsStatus ->
	// endMemberships). A contact reachable twice is handled once.
	cascade := make([]dal4contactus.ContactEntry, 0, len(subContacts)+1)
	for _, candidate := range append(subContacts, contact) {
		if !slices.ContainsFunc(cascade, func(c dal4contactus.ContactEntry) bool { return c.ID == candidate.ID }) {
			cascade = append(cascade, candidate)
		}
	}
	return changeContactsStatus(ctx, tx, params, []dal4contactus.ContactEntry{contact}, cascade, dbmodels.StatusDeleted)
}
