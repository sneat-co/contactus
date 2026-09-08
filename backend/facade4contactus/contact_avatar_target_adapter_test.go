// Copyright 2026 Sneat.app

package facade4contactus

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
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
}
