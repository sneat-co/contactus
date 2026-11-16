package facade4contactus

import (
	"context"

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
	if err = params.GetRecords(ctx, tx); err != nil {
		return err
	}
	if err = dal4contactus.ValidateCallerBindings(ctx, tx, params.Space.ID, params.SpaceModuleEntry.Data, params.UserID()); err != nil {
		return err
	}
	if err = params.Space.Data.Validate(); err != nil {
		return err
	}
	// A soft delete: status "deleted" on the contact and its whole child
	// cascade, which ends every membership among them through the one routine
	// set_contacts_status deleted uses (changeContactsStatus ->
	// endMemberships). The contacts are read the way set_contacts_status and
	// archive_contact read them (collectContactsForStatusChange): a missing
	// contact fails the read phase, before any write (Carbon review minor 9,
	// round 5), and a contact reachable twice is handled once.
	topContacts, cascade, err := collectContactsForStatusChange(ctx, tx, params.Space.ID, []string{contactID})
	if err != nil {
		return err
	}
	return changeContactsStatus(ctx, tx, params, topContacts, cascade, dbmodels.StatusDeleted)
}
