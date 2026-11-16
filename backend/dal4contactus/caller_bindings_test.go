package dal4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

func TestContactWorkerRejectsSplitCallerBeforeTargetWork(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	seedContactTestSpace(t, db, "space1", "caller", "target")
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		brief := &briefs4contactus.ContactBrief{UserID: "caller"}
		return tx.Update(ctx, NewContactusSpaceEntry("space1").Key, []update.Update{update.ByFieldPath([]string{"contacts", "missingcaller"}, brief)})
	}))
	params := NewContactWorkerParams(NewContactusSpaceWorkerParams(facade.NewUserContext("caller"), "space1"), "target")
	err := db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return params.GetRecords(ctx, tx)
	})
	require.ErrorIs(t, err, facade.ErrForbidden)
	require.Nil(t, params.authorityBefore, "target authority must not be accepted after a caller-source failure")
}

type callerBindingReader struct {
	dal.ReadSession
	get func(record.Record) error
}

func (r callerBindingReader) Get(_ context.Context, rec record.Record) error { return r.get(rec) }

func TestCallerBindingsReadEverySourceInStableOrder(t *testing.T) {
	t.Parallel()
	module := &dbo4contactus.ContactusSpaceDbo{}
	module.Contacts = map[string]*briefs4contactus.ContactBrief{"z": {UserID: "caller"}, "a": {UserID: "caller"}, "nil": nil, "other": {UserID: "other"}}
	var read []string
	reader := callerBindingReader{get: func(rec record.Record) error {
		read = append(read, rec.Key().ID.(string))
		rec.SetError(nil)
		data := rec.Data().(*dbo4contactus.ContactDbo)
		data.Status = dbmodels.StatusActive
		if len(read) == 1 {
			data.UserID = "caller"
		}
		return nil
	}}
	require.NoError(t, ValidateCallerBindings(context.Background(), reader, "space1", module, "caller"))
	require.Equal(t, []string{"a", "z"}, read)
	require.NoError(t, ValidateCallerBindings(context.Background(), callerBindingReader{}, "space1", nil, ""))
}

func TestCallerBindingsFailClosedOnMissingInactiveOrSplitSource(t *testing.T) {
	t.Parallel()
	fault := errors.New("read failed")
	for _, name := range []string{"missing-error", "missing-without-error", "inactive", "split", "read-error"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			module := &dbo4contactus.ContactusSpaceDbo{}
			module.Contacts = map[string]*briefs4contactus.ContactBrief{"a": {UserID: "caller"}}
			reader := callerBindingReader{get: func(rec record.Record) error {
				rec.SetError(nil)
				data := rec.Data().(*dbo4contactus.ContactDbo)
				data.Status = dbmodels.StatusActive
				switch name {
				case "missing-error":
					return record.ErrRecordNotFound
				case "missing-without-error":
					rec.SetError(record.ErrRecordNotFound)
				case "inactive":
					data.Status = dbmodels.StatusArchived
				case "split":
					data.UserID = "another"
				case "read-error":
					return fault
				}
				return nil
			}}
			err := ValidateCallerBindings(context.Background(), reader, "space1", module, "caller")
			if name == "read-error" {
				require.ErrorIs(t, err, fault)
			} else {
				require.ErrorIs(t, err, facade.ErrForbidden)
			}
		})
	}
}
