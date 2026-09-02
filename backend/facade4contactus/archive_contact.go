package facade4contactus

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
)

// ArchiveContact archives space contact - e.g., hides it from the list of contacts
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

func archiveContactTxWorker(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams,
) (err error) {
	if err = params.GetRecords(ctx, tx); err != nil {
		return err
	}
	// The contact-record write is deliberately left QUEUED rather than issued
	// here. dal4contactus.RunContactWorker calls applyContactUpdates on
	// params.ContactUpdates after EVERY worker returns, so issuing
	// tx.Update(params.Contact.Record.Key(), params.ContactUpdates) here as
	// well writes the same record twice inside one transaction. That was
	// dormant only because removeContactRoles used to queue nothing into
	// ContactUpdates -- which was itself the bug that left the member role on
	// the archived contact document. See
	// TestArchiveContact_WritesContactRecordOnce.
	removeContactRoles(params)
	return nil
}
