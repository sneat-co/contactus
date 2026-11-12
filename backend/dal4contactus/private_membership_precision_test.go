package dal4contactus

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	c "github.com/sneat-co/sneat-core-modules/spaceus/contract4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/require"
)

func TestPrivateMembershipPersistedNanosecondReplay(t *testing.T) {
	db, r := privateSeed(t)
	raw := r.OccurredAt.Add(123 * time.Nanosecond)
	r.OccurredAt = raw
	expectedAdmission := raw.Truncate(time.Microsecond).Add(time.Microsecond)
	require.NoError(t, privateApply(db, r))
	require.NoError(t, privateApply(db, r), "same raw request must replay after actual owning DAL persistence")
	proof, err := privateVerify(db, r)
	require.NoError(t, err)
	require.True(t, proof.IsVerifiedByCore())
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		owner := &PrivateMembership{}
		p, e := owner.PrepareMembershipMutationInTransaction(ctx, tx, r)
		require.NoError(t, e)
		event, e := p.VerifiedEvent()
		require.NoError(t, e)
		require.Equal(t, expectedAdmission, event.OccurredAt)
		require.False(t, event.OccurredAt.Before(raw), "admission must never be backdated")
		persisted := c.VerifiedPrivateMembershipEvent{}
		er := record.NewRecordWithData(privateMembershipEventKey(r.SpaceID, r.AuthorityEventID), &persisted)
		require.NoError(t, tx.Get(ctx, er))
		require.Equal(t, expectedAdmission, persisted.OccurredAt)
		return nil
	}))
	changed := r
	changed.OccurredAt = raw.Add(time.Microsecond)
	require.ErrorIs(t, privateApply(db, changed), c.ErrPrivateMembershipStaleGeneration)
	depart := r
	depart.Action = c.PrivateMembershipMutationDepart
	depart.Roles = nil
	depart.AuthorityEventID = "nanosecond_departure"
	depart.OccurredAt = raw.Add(time.Hour)
	require.NoError(t, privateApply(db, depart))
	require.NoError(t, privateApply(db, depart))
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		p, e := (&PrivateMembership{}).PrepareMembershipMutationInTransaction(ctx, tx, depart)
		require.NoError(t, e)
		event, e := p.VerifiedEvent()
		require.NoError(t, e)
		require.Equal(t, depart.OccurredAt.Truncate(time.Microsecond), event.OccurredAt)
		return nil
	}))
	changed = depart
	changed.OccurredAt = depart.OccurredAt.Add(time.Microsecond)
	require.ErrorIs(t, privateApply(db, changed), c.ErrPrivateMembershipStaleGeneration)
	_, err = privateVerify(db, r)
	require.Error(t, err)
}

func TestPrivateMembershipGenericContactWorkerRefusesMarkedScope(t *testing.T) {
	db, r := privateSeed(t)
	require.NoError(t, privateApply(db, r))
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		params := NewContactWorkerParams(NewContactusSpaceWorkerParams(facade.NewUserContext(r.ActorUID), r.SpaceID), r.ContactID)
		require.ErrorIs(t, params.GetRecords(ctx, tx), facade.ErrForbidden)
		return nil
	}))
}
