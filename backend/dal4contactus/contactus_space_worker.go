package dal4contactus

import (
	"context"
	"fmt"

	"github.com/dal-go/record"

	"github.com/dal-go/dalgo/dal"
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
	return dal4spaceus.RunModuleSpaceWorkerWithUserCtx(ctx, request.SpaceID, const4contactus.ExtensionID, new(dbo4contactus.ContactusSpaceDbo), FreshModulePerAttempt(worker))
}

// FreshModulePerAttempt wraps worker so every retried transaction attempt
// runs on a module record read into a fresh ContactusSpaceDbo.
//
// sneat-core-modules' RunModuleSpaceWorkerWithUserCtx (and CreateSpaceItem
// on top of it) builds fresh params per attempt but decodes the module
// document into the ONE data object it was given. A worker edits that object
// in memory (a brief added by AddContact, a userID dropped); when the attempt
// is aborted and retried, Firestore's decoder merges map entries into the
// existing maps instead of replacing them, so a brief from the aborted attempt
// could survive, the retry would skip re-creating it, and an active document
// would commit without its brief. The first attempt uses the object as read;
// each later one reads the module document again into a new object, an
// extra read paid only on a retry. (The reuse itself is in core-modules.)
func FreshModulePerAttempt(worker ContactusModuleWorker) ContactusModuleWorker {
	attempt := 0
	return func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ContactusSpaceWorkerParams) error {
		if attempt++; attempt > 1 {
			entry := record.NewDataWithID(params.SpaceModuleEntry.ID, params.SpaceModuleEntry.Key, new(dbo4contactus.ContactusSpaceDbo))
			if err := tx.GetMulti(ctx, []record.Record{entry.Record}); err != nil {
				return fmt.Errorf("failed to re-read the contactus module record for a retried attempt: %w", err)
			}
			params.SpaceModuleEntry = entry
		}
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
