package dal4contactus

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedTestSpace(t *testing.T, db dal.DB, spaceID coretypes.SpaceID, userID string) {
	t.Helper()
	now := time.Now()
	space := dbo4spaceus.NewSpaceEntry(spaceID)
	space.Data.Type = coretypes.SpaceTypeGroup
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = userID
	space.Data.UserIDs = []string{userID}
	space.Data.IncreaseVersion(now, userID)
	require.NoError(t, space.Data.Validate())

	module := NewContactusSpaceEntry(spaceID)
	module.Data.UserIDs = []string{userID}
	require.NoError(t, module.Data.Validate())

	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.InsertMulti(ctx, []record.Record{space.Record, module.Record})
	}))
}

func TestContactusSpaceWorker(t *testing.T) {
	const (
		spaceID coretypes.SpaceID = "space_worker_test"
		userID                    = "user_worker_test"
	)

	db := sneatcoretesting.NewMemoryDB()
	seedTestSpace(t, db, spaceID, userID)

	userCtx := facade.NewUserContext(userID)
	ctxWithUser := facade.NewContextWithUserID(facade.WithSneatDB(context.Background(), db), userID)

	t.Run("NewContactusSpaceWorkerParams", func(t *testing.T) {
		params := NewContactusSpaceWorkerParams(userCtx, spaceID)
		require.NotNil(t, params)
		assert.Equal(t, const4contactus.ExtensionID, params.SpaceModuleEntry.ID)
		assert.Equal(t, spaceID, params.Space.ID)
	})

	t.Run("RunReadonlyContactusSpaceWorker", func(t *testing.T) {
		req := dto4spaceus.SpaceRequest{SpaceID: spaceID}
		ctxWithDB := facade.WithSneatDB(context.Background(), db)
		err := RunReadonlyContactusSpaceWorker(ctxWithDB, userCtx, req, func(ctx context.Context, tx dal.ReadTransaction, params *ContactusSpaceWorkerParams) error {
			assert.Equal(t, spaceID, params.Space.ID)
			return nil
		})
		assert.NoError(t, err)
	})

	t.Run("RunContactusSpaceWorker", func(t *testing.T) {
		req := dto4spaceus.SpaceRequest{SpaceID: spaceID}
		err := RunContactusSpaceWorker(ctxWithUser, req, func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ContactusSpaceWorkerParams) error {
			assert.Equal(t, spaceID, params.Space.ID)
			return nil
		})
		assert.NoError(t, err)
	})

	t.Run("RunContactusSpaceWorkerTx", func(t *testing.T) {
		err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return RunContactusSpaceWorkerTx(ctxWithUser, tx, spaceID, func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ContactusSpaceWorkerParams) error {
				assert.Equal(t, spaceID, params.Space.ID)
				return nil
			})
		})
		assert.NoError(t, err)
	})

	t.Run("RunContactusSpaceWorkerNoUpdate", func(t *testing.T) {
		err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return RunContactusSpaceWorkerNoUpdate(ctxWithUser, tx, spaceID, func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ContactusSpaceWorkerParams) error {
				assert.Equal(t, spaceID, params.Space.ID)
				return nil
			})
		})
		assert.NoError(t, err)
	})
}
