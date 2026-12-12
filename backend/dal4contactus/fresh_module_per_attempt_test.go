package dal4contactus

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/require"
)

// rereadTx serves the module record as stored, decoding into the record's
// own data object; err fails the read.
type rereadTx struct {
	dal.ReadwriteTransaction
	stored map[string]*briefs4contactus.ContactBrief
	err    error
	reads  *int
}

func (tx rereadTx) GetMulti(_ context.Context, records []record.Record) error {
	*tx.reads++
	if tx.err != nil {
		return tx.err
	}
	for _, r := range records {
		data := r.Data().(*dbo4contactus.ContactusSpaceDbo)
		for id, brief := range tx.stored {
			data.AddContact(id, brief)
		}
		r.SetError(nil)
	}
	return nil
}

func TestFreshModulePerAttempt(t *testing.T) {
	ctx := facade.NewContextWithUserID(context.Background(), "u1")
	stored := map[string]*briefs4contactus.ContactBrief{"c1": {}}

	t.Run("a retried attempt runs on a freshly read module object", func(t *testing.T) {
		params := NewContactusSpaceWorkerParams(ctx.User(), "space1")
		reads := 0
		tx := rereadTx{stored: stored, reads: &reads}
		var seen []*dbo4contactus.ContactusSpaceDbo
		var atEntry [][]string
		worker := FreshModulePerAttempt(func(_ facade.ContextWithUser, _ dal.ReadwriteTransaction, params *ContactusSpaceWorkerParams) error {
			seen = append(seen, params.SpaceModuleEntry.Data)
			atEntry = append(atEntry, slices.Sorted(maps.Keys(params.SpaceModuleEntry.Data.Contacts)))
			// An aborted attempt's in-memory edit.
			params.SpaceModuleEntry.Data.AddContact("stale", &briefs4contactus.ContactBrief{})
			return nil
		})
		require.NoError(t, worker(ctx, tx, params))
		require.Equal(t, 0, reads, "the first attempt uses the object core-modules read")
		require.NoError(t, worker(ctx, tx, params))
		require.Equal(t, 1, reads)
		require.Len(t, seen, 2)
		require.NotSame(t, seen[0], seen[1])
		require.True(t, params.SpaceModuleEntry.Record.Exists())
		require.Equal(t, []string{"c1"}, atEntry[1], "the aborted attempt's brief must not survive")
	})

	t.Run("a failed re-read fails the attempt before the worker runs", func(t *testing.T) {
		params := NewContactusSpaceWorkerParams(ctx.User(), "space1")
		reads := 0
		errRead := errors.New("read failed")
		calls := 0
		worker := FreshModulePerAttempt(func(facade.ContextWithUser, dal.ReadwriteTransaction, *ContactusSpaceWorkerParams) error {
			calls++
			return nil
		})
		require.NoError(t, worker(ctx, rereadTx{err: errRead, reads: &reads}, params))
		require.ErrorIs(t, worker(ctx, rereadTx{err: errRead, reads: &reads}, params), errRead)
		require.Equal(t, 1, calls)
	})
}
