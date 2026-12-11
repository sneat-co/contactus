package dal4contactus

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/memberremoval4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/delaying"
)

type hookDelayer struct {
	tasks [][]any
	err   error
}

func (d *hookDelayer) ID() string          { return "hook" }
func (d *hookDelayer) Implementation() any { return nil }
func (d *hookDelayer) EnqueueWork(_ context.Context, _ delaying.Params, args ...any) error {
	if d.err != nil {
		return d.err
	}
	d.tasks = append(d.tasks, args)
	return nil
}
func (d *hookDelayer) EnqueueWorkMulti(context.Context, delaying.Params, ...[]any) error {
	return errors.New("not used")
}

// withMemberRemovalHook registers a no-op extension and routes the hook's
// tasks into the returned delayer.
func withMemberRemovalHook(t *testing.T) *hookDelayer {
	t.Helper()
	d := &hookDelayer{}
	memberremoval4contactus.InitDelays(func(string, any) delaying.Delayer { return d })
	t.Cleanup(memberremoval4contactus.RegisterHandler("dalhookext", func(context.Context, memberremoval4contactus.MemberRemoval) error { return nil }))
	return d
}

func TestDepartedUserIDs(t *testing.T) {
	active := string(dbmodels.StatusActive)
	member := contract4contactus.ContactAuthorityState{UserID: "u1", Status: active, Member: true}
	for name, tc := range map[string]struct {
		before   *contract4contactus.ContactAuthorityState
		after    contract4contactus.ContactAuthorityState
		declared []string
		want     []string
	}{
		"no before":        {after: member},
		"still a member":   {before: &member, after: member},
		"loses the role":   {before: &member, after: contract4contactus.ContactAuthorityState{UserID: "u1", Status: active}, want: []string{"u1"}},
		"archived":         {before: &member, after: contract4contactus.ContactAuthorityState{UserID: "u1", Status: "archived", Member: true}, want: []string{"u1"}},
		"rebound":          {before: &member, after: contract4contactus.ContactAuthorityState{UserID: "u2", Status: active, Member: true}, want: []string{"u1"}},
		"was not a member": {before: &contract4contactus.ContactAuthorityState{UserID: "u1", Status: active}, after: contract4contactus.ContactAuthorityState{UserID: "u1", Status: "deleted"}},
		"was archived":     {before: &contract4contactus.ContactAuthorityState{UserID: "u1", Status: "archived", Member: true}, after: contract4contactus.ContactAuthorityState{UserID: "u1", Status: "deleted", Member: true}},
		"was unbound":      {before: &contract4contactus.ContactAuthorityState{Status: active, Member: true}, after: contract4contactus.ContactAuthorityState{Status: "deleted", Member: true}},
		"declared, deduplicated": {before: &member, after: contract4contactus.ContactAuthorityState{UserID: "u1", Status: active},
			declared: []string{"u1", "", "u3", "u3"}, want: []string{"u1", "u3"}},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.want, departedUserIDs(tc.before, tc.after, tc.declared))
		})
	}
}

func TestRecordContactAuthorityTransition_DepartureEnqueuedWithEventProof(t *testing.T) {
	const spaceID coretypes.SpaceID = "space_hook_record"
	hook := withMemberRemovalHook(t)
	db := sneatcoretesting.NewMemoryDB()
	before := contract4contactus.ContactAuthorityState{UserID: "u1", Status: string(dbmodels.StatusActive), Member: true}
	base := briefs4contactus.ContactBase{Status: dbmodels.StatusArchived}
	base.UserID = "u1"
	base.Roles = []string{const4contactus.SpaceMemberRoleMember}
	base.RotateAuthorityGenerations()

	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return RecordContactAuthorityTransition(ctx, tx, spaceID, "c1", &before, base, time.Now())
	}))

	require.Len(t, hook.tasks, 1)
	require.Equal(t, []any{"dalhookext", string(spaceID), "c1", "u1"}, hook.tasks[0][:4])
	event := new(contract4contactus.ContactAuthorityEvent)
	require.NoError(t, db.Get(context.Background(), record.NewRecordWithData(memberremoval4contactus.AuthorityEventKey(spaceID, hook.tasks[0][4].(string)), event)),
		"the task's proof names the event the transaction inserted")
	require.Equal(t, contract4contactus.ContactAuthorityTransitionNative, event.TransitionKind)

	hook.err = errors.New("enqueue failed")
	require.ErrorContains(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		base.RotateAuthorityGenerations()
		return RecordContactAuthorityTransition(ctx, tx, spaceID, "c1", &before, base, time.Now())
	}), "enqueue failed")
}

func TestApplyContactUpdates_DeclaredDepartureUsesEventProof(t *testing.T) {
	const spaceID coretypes.SpaceID = "space_hook_declared"
	const (
		userID    = "user_hook_declared"
		contactID = "contact_hook_declared"
	)
	hook := withMemberRemovalHook(t)
	db := sneatcoretesting.NewMemoryDB()
	seedContactTestSpace(t, db, spaceID, userID, contactID)

	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		moduleParams := NewContactusSpaceWorkerParams(facade.NewUserContext(userID), spaceID)
		params := NewContactWorkerParams(moduleParams, contactID)
		if err := params.GetRecords(ctx, tx); err != nil {
			return err
		}
		// The seeded contact names no user, as a drifted brief-only binding.
		params.MembershipChanged = true
		params.AddDepartedUser("brief_user")
		if err := applyContactUpdates(ctx, tx, params); err != nil {
			return err
		}
		require.Nil(t, params.departedUserIDs)
		return applyContactUpdates(ctx, tx, params) // a second flush enqueues nothing more
	}))
	require.Len(t, hook.tasks, 1)
	require.Equal(t, "brief_user", hook.tasks[0][3])
	require.NotEmpty(t, hook.tasks[0][4])
}

func TestApplyContactUpdates_DepartureWithoutContactRecord(t *testing.T) {
	const spaceID coretypes.SpaceID = "space_hook_norecord"
	const userID = "user_hook_norecord"
	hook := withMemberRemovalHook(t)
	db := sneatcoretesting.NewMemoryDB()
	seedTestSpace(t, db, spaceID, userID)

	run := func() error {
		return db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			moduleParams := NewContactusSpaceWorkerParams(facade.NewUserContext(userID), spaceID)
			params := NewContactWorkerParams(moduleParams, "missing_contact")
			if err := params.GetRecords(ctx, tx); err != nil {
				return err
			}
			require.False(t, params.Contact.Record.Exists())
			params.AddDepartedUser("gone_user")
			params.AddDepartedUser("gone_user")
			if err := applyContactUpdates(ctx, tx, params); err != nil {
				return err
			}
			require.Nil(t, params.departedUserIDs)
			return applyContactUpdates(ctx, tx, params)
		})
	}
	require.NoError(t, run())
	require.Equal(t, [][]any{{"dalhookext", string(spaceID), "missing_contact", "gone_user", "", hook.tasks[0][5]}}, hook.tasks,
		"no event exists, so the task carries no proof and checks the Space's users")

	hook.err = errors.New("enqueue failed")
	require.ErrorContains(t, run(), "enqueue failed")
}
