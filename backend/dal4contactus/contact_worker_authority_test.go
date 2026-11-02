package dal4contactus

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

type failingGetRecordsTx struct {
	dal.ReadwriteTransaction
	err error
}

func (tx failingGetRecordsTx) Get(ctx context.Context, r record.Record) error { return tx.err }
func (tx failingGetRecordsTx) GetMulti(ctx context.Context, records []record.Record) error {
	return tx.err
}
func (tx failingGetRecordsTx) Exists(ctx context.Context, key *record.Key) (bool, error) {
	return false, tx.err
}

func TestContactWorkerParams_GetRecordsError(t *testing.T) {
	const (
		spaceID   coretypes.SpaceID = "space_cw_err"
		userID                      = "user_cw_err"
		contactID                   = "contact_cw_err"
	)
	readErr := errors.New("module read failed")
	moduleParams := NewContactusSpaceWorkerParams(facade.NewUserContext(userID), spaceID)
	params := NewContactWorkerParams(moduleParams, contactID)

	err := params.GetRecords(context.Background(), failingGetRecordsTx{err: readErr})
	require.Error(t, err)
	require.Contains(t, err.Error(), "module read failed")
}

func TestApplyContactUpdates_InitializeAuthorityWritesEvent(t *testing.T) {
	const (
		spaceID   coretypes.SpaceID = "space_cw_auth"
		userID                      = "user_cw_auth"
		contactID                   = "contact_cw_auth"
	)
	ctx := context.Background()
	db := sneatcoretesting.NewMemoryDB()
	seedContactTestSpace(t, db, spaceID, userID, contactID)

	var writes int
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ordered := &orderedAuthorityTx{ReadwriteTransaction: tx}
		moduleParams := NewContactusSpaceWorkerParams(facade.NewUserContext(userID), spaceID)
		moduleParams.Started = time.Now()
		params := NewContactWorkerParams(moduleParams, contactID)
		if err := params.GetRecords(ctx, ordered); err != nil {
			return err
		}
		params.InitializeAuthority = true
		if err := applyContactUpdates(ctx, ordered, params); err != nil {
			return err
		}
		require.False(t, params.InitializeAuthority)
		require.Nil(t, params.ContactUpdates)
		// A second flush in the same transaction must be a no-op.
		if err := applyContactUpdates(ctx, ordered, params); err != nil {
			return err
		}
		writes = ordered.writes
		return nil
	}))
	require.GreaterOrEqual(t, writes, 2, "authority initialization must update the contact and insert its event")

	contact := NewContactEntry(spaceID, contactID)
	require.NoError(t, db.Get(ctx, contact.Record))
	require.Len(t, contact.Data.MembershipGeneration, 32)
	require.Len(t, contact.Data.BindingGeneration, 32)

	storedEvent := authorityEventRecordFromBase(t, spaceID, contactID, contact.Data.ContactBase, time.Now())
	require.NoError(t, db.Get(ctx, storedEvent))
}

func TestApplyContactUpdates_AuthorityDifferenceRotates(t *testing.T) {
	const (
		spaceID   coretypes.SpaceID = "space_cw_diff"
		userID                      = "user_cw_diff"
		contactID                   = "contact_cw_diff"
	)
	ctx := context.Background()
	db := sneatcoretesting.NewMemoryDB()
	seedContactTestSpace(t, db, spaceID, userID, contactID)

	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		moduleParams := NewContactusSpaceWorkerParams(facade.NewUserContext(userID), spaceID)
		moduleParams.Started = time.Now()
		params := NewContactWorkerParams(moduleParams, contactID)
		if err := params.GetRecords(ctx, tx); err != nil {
			return err
		}
		// A native membership role transition must be observed, not mirrored.
		params.Contact.Data.Roles = []string{const4contactus.SpaceMemberRoleMember}
		return applyContactUpdates(ctx, tx, params)
	}))

	contact := NewContactEntry(spaceID, contactID)
	require.NoError(t, db.Get(ctx, contact.Record))
	require.Len(t, contact.Data.MembershipGeneration, 32)
	require.Len(t, contact.Data.BindingGeneration, 32)
}

func TestApplyContactUpdates_TransitionKindProvenance(t *testing.T) {
	const (
		spaceID   coretypes.SpaceID = "space_cw_kind"
		userID                      = "user_cw_kind"
		contactID                   = "contact_cw_kind"
	)
	ctx := context.Background()

	assertEventKind := func(t *testing.T, db dal.DB) contract4contactus.ContactAuthorityTransitionKind {
		t.Helper()
		contact := NewContactEntry(spaceID, contactID)
		require.NoError(t, db.Get(ctx, contact.Record))
		stored := authorityEventRecordFromBase(t, spaceID, contactID, contact.Data.ContactBase, time.Now())
		require.NoError(t, db.Get(ctx, stored))
		return stored.Data().(*contract4contactus.ContactAuthorityEvent).TransitionKind
	}

	t.Run("metadata_repair_when_scalar_facts_are_unchanged", func(t *testing.T) {
		db := sneatcoretesting.NewMemoryDB()
		seedContactTestSpace(t, db, spaceID, userID, contactID)

		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			moduleParams := NewContactusSpaceWorkerParams(facade.NewUserContext(userID), spaceID)
			moduleParams.Started = time.Now()
			params := NewContactWorkerParams(moduleParams, contactID)
			if err := params.GetRecords(ctx, tx); err != nil {
				return err
			}
			params.InitializeAuthority = true
			return applyContactUpdates(ctx, tx, params)
		}))

		require.Equal(t, contract4contactus.ContactAuthorityTransitionMetadataRepair, assertEventKind(t, db))
	})

	t.Run("native_when_member_fact_actually_changes", func(t *testing.T) {
		db := sneatcoretesting.NewMemoryDB()
		seedContactTestSpace(t, db, spaceID, userID, contactID)

		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			moduleParams := NewContactusSpaceWorkerParams(facade.NewUserContext(userID), spaceID)
			moduleParams.Started = time.Now()
			params := NewContactWorkerParams(moduleParams, contactID)
			if err := params.GetRecords(ctx, tx); err != nil {
				return err
			}
			params.Contact.Data.Roles = []string{const4contactus.SpaceMemberRoleMember}
			// Queue the persisted roles write exactly as native callers do. The
			// sealed authority event is keyed by the STORED member fact, so a
			// test that only mutates the in-memory DBO would look up an event
			// that was never written for the old member state.
			params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("roles", params.Contact.Data.Roles))
			return applyContactUpdates(ctx, tx, params)
		}))

		require.Equal(t, contract4contactus.ContactAuthorityTransitionNative, assertEventKind(t, db))
	})
}

func TestApplyContactUpdates_EventInsertFailureRollsBack(t *testing.T) {
	const (
		spaceID   coretypes.SpaceID = "space_cw_fail"
		userID                      = "user_cw_fail"
		contactID                   = "contact_cw_fail"
	)
	ctx := context.Background()
	db := sneatcoretesting.NewMemoryDB()
	seedContactTestSpace(t, db, spaceID, userID, contactID)

	failure := errors.New("authority event insert failed")
	failing := &authorityEventFailDB{DB: db, failure: failure}
	err := failing.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		moduleParams := NewContactusSpaceWorkerParams(facade.NewUserContext(userID), spaceID)
		moduleParams.Started = time.Now()
		params := NewContactWorkerParams(moduleParams, contactID)
		if err := params.GetRecords(ctx, tx); err != nil {
			return err
		}
		params.InitializeAuthority = true
		return applyContactUpdates(ctx, tx, params)
	})
	require.ErrorIs(t, err, failure)
	require.NotNil(t, failing.event, "the failure must come from the authority event insert")

	contact := NewContactEntry(spaceID, contactID)
	require.NoError(t, db.Get(ctx, contact.Record))
	require.Empty(t, contact.Data.MembershipGeneration, "contact metadata update must roll back with its event")
	require.Empty(t, contact.Data.BindingGeneration)
}

func TestFlushContactUpdates_PersistsQueuedChanges(t *testing.T) {
	const (
		spaceID   coretypes.SpaceID = "space_cw_flush"
		userID                      = "user_cw_flush"
		contactID                   = "contact_cw_flush"
	)
	ctx := context.Background()
	db := sneatcoretesting.NewMemoryDB()
	seedContactTestSpace(t, db, spaceID, userID, contactID)

	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		moduleParams := NewContactusSpaceWorkerParams(facade.NewUserContext(userID), spaceID)
		params := NewContactWorkerParams(moduleParams, contactID)
		params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("title", "Flushed"))
		return FlushContactUpdates(ctx, tx, params)
	}))

	contact := NewContactEntry(spaceID, contactID)
	require.NoError(t, db.Get(ctx, contact.Record))
	require.Equal(t, "Flushed", contact.Data.Title)
}
