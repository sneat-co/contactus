// Copyright 2026 Sneat.app

package facade4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-ext-contracts/media/models4media"
	"github.com/stretchr/testify/require"
)

func TestContactAvatarTargetAdapter_ProjectsAndReadsSpaceOverride(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "contact1")
	adapter := ContactAvatarTargetAdapter{}
	target := models4media.Target{
		Scope:   models4media.TargetScopeSpace,
		SpaceID: string(testSpaceID),
		Type:    "contact",
		ID:      "contact1",
	}

	// Current is intentionally a separate read-only transaction phase. The
	// Firestore DALgo profile rejects a read after a write in one transaction.
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		current, err := adapter.Current(ctx, tx, target, "avatar")
		require.NoError(t, err)
		require.Nil(t, current)
		return nil
	}))

	want := &models4media.Ref{
		MediaID: "space-contact-avatar",
		Crop:    &models4media.Crop{CenterX: .5, CenterY: .5, Zoom: 1},
	}
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return adapter.Set(ctx, tx, target, "avatar", want)
	}))

	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		current, err := adapter.Current(ctx, tx, target, "avatar")
		require.NoError(t, err)
		require.Equal(t, want, current)
		return nil
	}))
}

func TestContactAvatarTargetAdapter_RejectsOtherTargetsAndRoles(t *testing.T) {
	adapter := ContactAvatarTargetAdapter{}
	validTarget := models4media.Target{
		Scope:   models4media.TargetScopeSpace,
		SpaceID: "space1",
		Type:    "contact",
		ID:      "contact1",
	}

	_, err := adapter.Current(context.Background(), nil, validTarget, "photo")
	require.Error(t, err)

	validTarget.Type = "asset"
	_, err = adapter.Current(context.Background(), nil, validTarget, "avatar")
	require.Error(t, err)

	invalidTarget := models4media.Target{}
	_, err = adapter.Current(context.Background(), nil, invalidTarget, "avatar")
	require.Error(t, err)

	t.Run("Current get error", func(t *testing.T) {
		tx := &mockAvatarTx{getErr: errors.New("get failed")}
		target := models4media.Target{
			Scope:   models4media.TargetScopeSpace,
			SpaceID: "space1",
			Type:    "contact",
			ID:      "c1",
		}
		_, err := adapter.Current(context.Background(), tx, target, "avatar")
		require.Error(t, err)
		require.Contains(t, err.Error(), "get contact avatar target")
	})

	t.Run("Set invalid target", func(t *testing.T) {
		err := adapter.Set(context.Background(), nil, invalidTarget, "avatar", nil)
		require.Error(t, err)
	})

	t.Run("Set invalid ref", func(t *testing.T) {
		target := models4media.Target{
			Scope:   models4media.TargetScopeSpace,
			SpaceID: "space1",
			Type:    "contact",
			ID:      "c1",
		}
		invalidRef := &models4media.Ref{MediaID: ""}
		err := adapter.Set(context.Background(), nil, target, "avatar", invalidRef)
		require.Error(t, err)
		require.Contains(t, err.Error(), "validate contact avatar media ref")
	})

	t.Run("Set first update fails", func(t *testing.T) {
		tx := &mockAvatarTx{failOnUpdateCall: 1}
		target := models4media.Target{
			Scope:   models4media.TargetScopeSpace,
			SpaceID: "space1",
			Type:    "contact",
			ID:      "c1",
		}
		ref := &models4media.Ref{MediaID: "media1"}
		err := adapter.Set(context.Background(), tx, target, "avatar", ref)
		require.Error(t, err)
		require.Contains(t, err.Error(), "set contact avatar media ref")
	})

	t.Run("Set second update fails", func(t *testing.T) {
		tx := &mockAvatarTx{failOnUpdateCall: 2}
		target := models4media.Target{
			Scope:   models4media.TargetScopeSpace,
			SpaceID: "space1",
			Type:    "contact",
			ID:      "c1",
		}
		ref := &models4media.Ref{MediaID: "media1"}
		err := adapter.Set(context.Background(), tx, target, "avatar", ref)
		require.Error(t, err)
		require.Contains(t, err.Error(), "set contact avatar brief ref")
	})
}

type mockAvatarTx struct {
	dal.ReadwriteTransaction
	getErr           error
	updateCalls      int
	failOnUpdateCall int
}

func (m *mockAvatarTx) Get(ctx context.Context, record record.Record) error {
	if m.getErr != nil {
		return m.getErr
	}
	return nil
}

func (m *mockAvatarTx) Update(ctx context.Context, key *record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	m.updateCalls++
	if m.updateCalls == m.failOnUpdateCall {
		return errors.New("simulated update failure")
	}
	return nil
}
