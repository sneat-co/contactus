package dal4contactus

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
)

type ContactusSpaceWorkerParams = dal4spaceus.ModuleSpaceWorkerParams[*dbo4contactus.ContactusSpaceDbo]

func NewContactusSpaceWorkerParams(userCtx facade.UserContext, spaceID coretypes.SpaceID) *ContactusSpaceWorkerParams {
	spaceWorkerParams := dal4spaceus.NewSpaceWorkerParams(userCtx, spaceID)
	return dal4spaceus.NewSpaceModuleWorkerParams(const4contactus.ExtensionID, spaceWorkerParams, new(dbo4contactus.ContactusSpaceDbo))
}

func RunReadonlyContactusSpaceWorker(
	ctx context.Context,
	userCtx facade.UserContext,
	request dto4spaceus.SpaceRequest,
	worker func(ctx context.Context, tx dal.ReadTransaction, params *ContactusSpaceWorkerParams) (err error),
) error {
	return dal4spaceus.RunReadonlyModuleSpaceWorker(ctx, userCtx, request, const4contactus.ExtensionID, new(dbo4contactus.ContactusSpaceDbo), worker)
}

type ContactusModuleWorker = func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ContactusSpaceWorkerParams) (err error)

func RunContactusSpaceWorker(
	ctx facade.ContextWithUser,
	request dto4spaceus.SpaceRequest,
	worker ContactusModuleWorker,
) error {
	return dal4spaceus.RunModuleSpaceWorkerWithUserCtx(ctx, request.SpaceID, const4contactus.ExtensionID,
		new(dbo4contactus.ContactusSpaceDbo), FreshContactusRecordPerAttempt(worker))
}

// FreshContactusRecordPerAttempt makes every transaction attempt of worker
// start from the STORED contactus space record.
//
// The shared runner (dal4spaceus.RunModuleSpaceWorkerWithUserCtx, and
// CreateSpaceItem on top of it) is given one module DBO per call and rewraps
// that same pointer on every attempt; its own comment names this as a known
// gap. Re-reading the record into it does not undo an aborted attempt: neither
// the Firestore decoder nor the memory adapter deletes a map entry that is not
// in the document, and a missing document is not decoded at all. So a brief an
// aborted attempt added in memory (set_contacts_status active, update_contact
// rebuilding a missing brief, create_contact) was still there on the retry,
// which then skipped writing it, or read it as an existing binding.
//
// The first attempt runs on the runner's fresh DBO as it is. Every later one
// gets a new DBO, read again in this attempt's transaction: one extra read,
// only on a retry.
func FreshContactusRecordPerAttempt(worker ContactusModuleWorker) ContactusModuleWorker {
	retried := false
	return func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ContactusSpaceWorkerParams) error {
		if retried {
			params.SpaceModuleEntry = NewContactusSpaceEntry(params.Space.ID)
			if err := tx.GetMulti(ctx, []record.Record{params.SpaceModuleEntry.Record}); err != nil {
				return fmt.Errorf("failed to re-read the contactus space record for a retried attempt: %w", err)
			}
		}
		retried = true
		return worker(ctx, tx, params)
	}
}

func RunContactusSpaceWorkerTx(
	ctx facade.ContextWithUser,
	tx dal.ReadwriteTransaction,
	spaceID coretypes.SpaceID,
	worker ContactusModuleWorker,
) error {
	return dal4spaceus.RunModuleSpaceWorkerTx(ctx, tx, spaceID, const4contactus.ExtensionID, new(dbo4contactus.ContactusSpaceDbo), worker)
}

func RunContactusSpaceWorkerNoUpdate(
	ctx facade.ContextWithUser,
	tx dal.ReadwriteTransaction,
	spaceID coretypes.SpaceID,
	worker ContactusModuleWorker,
) error {
	return dal4spaceus.RunModuleSpaceWorkerNoUpdates(ctx, tx, spaceID, const4contactus.ExtensionID, new(dbo4contactus.ContactusSpaceDbo), worker)
}
