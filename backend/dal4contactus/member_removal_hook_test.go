package dal4contactus

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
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

func memberBrief(userID string, member bool) *briefs4contactus.ContactBrief {
	brief := &briefs4contactus.ContactBrief{}
	brief.UserID = userID
	if member {
		brief.Roles = []string{const4contactus.SpaceMemberRoleMember}
	}
	return brief
}

func TestContactDeparture_DepartedUsers(t *testing.T) {
	active := string(dbmodels.StatusActive)
	member := contract4contactus.ContactAuthorityState{UserID: "u1", Status: active, Member: true}
	notMember := contract4contactus.ContactAuthorityState{UserID: "u1", Status: active}
	bound := briefMembership{userID: "u1", member: true}
	for name, tc := range map[string]struct {
		departure contactDeparture
		others    map[string]*briefs4contactus.ContactBrief
		want      []string
	}{
		"no before":                   {departure: contactDeparture{docAfter: member}},
		"still a member":              {departure: contactDeparture{docBefore: &member, docAfter: member, briefBefore: bound, briefAfter: bound}},
		"document loses the role":     {departure: contactDeparture{docBefore: &member, docAfter: notMember}, want: []string{"u1"}},
		"archived":                    {departure: contactDeparture{docBefore: &member, docAfter: contract4contactus.ContactAuthorityState{UserID: "u1", Status: "archived", Member: true}}, want: []string{"u1"}},
		"rebound":                     {departure: contactDeparture{docBefore: &member, docAfter: contract4contactus.ContactAuthorityState{UserID: "u2", Status: active, Member: true}}, want: []string{"u1"}},
		"was not a member":            {departure: contactDeparture{docBefore: &notMember, docAfter: contract4contactus.ContactAuthorityState{UserID: "u1", Status: "deleted"}}},
		"was unbound":                 {departure: contactDeparture{docBefore: &contract4contactus.ContactAuthorityState{Status: active, Member: true}, docAfter: contract4contactus.ContactAuthorityState{Status: "deleted", Member: true}}},
		"brief loses the role":        {departure: contactDeparture{briefBefore: bound, briefAfter: briefMembership{userID: "u1"}}, want: []string{"u1"}},
		"brief removed":               {departure: contactDeparture{briefBefore: bound}, want: []string{"u1"}},
		"brief rebound":               {departure: contactDeparture{briefBefore: bound, briefAfter: briefMembership{userID: "u2", member: true}}, want: []string{"u1"}},
		"brief was not a member":      {departure: contactDeparture{briefBefore: briefMembership{userID: "u1"}}},
		"document and brief disagree": {departure: contactDeparture{docBefore: &member, docAfter: notMember, briefBefore: briefMembership{userID: "u2", member: true}}, want: []string{"u1", "u2"}},
		"own record names another member contact":      {departure: contactDeparture{contactID: "c1", docBefore: &member, docAfter: notMember, briefBefore: bound, userContacts: UserSpaceContacts{"u1": "c2"}}, others: map[string]*briefs4contactus.ContactBrief{"c2": memberBrief("u1", true)}},
		"another member brief alone never suppresses":  {departure: contactDeparture{contactID: "c1", docBefore: &member, docAfter: notMember, briefBefore: bound}, others: map[string]*briefs4contactus.ContactBrief{"c2": memberBrief("u1", true)}, want: []string{"u1"}},
		"own record names this contact":                {departure: contactDeparture{contactID: "c1", docBefore: &member, docAfter: notMember, userContacts: UserSpaceContacts{"u1": "c1"}}, others: map[string]*briefs4contactus.ContactBrief{"c2": memberBrief("u1", true)}, want: []string{"u1"}},
		"own record names no contact":                  {departure: contactDeparture{contactID: "c1", docBefore: &member, docAfter: notMember, userContacts: UserSpaceContacts{"u1": ""}}, want: []string{"u1"}},
		"own contact without the role":                 {departure: contactDeparture{contactID: "c1", docBefore: &member, docAfter: notMember, userContacts: UserSpaceContacts{"u1": "c2"}}, others: map[string]*briefs4contactus.ContactBrief{"c2": memberBrief("u1", false)}, want: []string{"u1"}},
		"own contact bound to someone else":            {departure: contactDeparture{contactID: "c1", docBefore: &member, docAfter: notMember, userContacts: UserSpaceContacts{"u1": "c2"}}, others: map[string]*briefs4contactus.ContactBrief{"c2": memberBrief("u9", true)}, want: []string{"u1"}},
		"own contact has no brief":                     {departure: contactDeparture{contactID: "c1", docBefore: &member, docAfter: notMember, userContacts: UserSpaceContacts{"u1": "c2"}}, others: map[string]*briefs4contactus.ContactBrief{"c2": nil}, want: []string{"u1"}},
		"lost access despite own record, deduplicated": {departure: contactDeparture{contactID: "c1", lostAccess: []string{"u1", "", "u3", "u3"}, docBefore: &member, docAfter: notMember, userContacts: UserSpaceContacts{"u1": "c2"}}, others: map[string]*briefs4contactus.ContactBrief{"c2": memberBrief("u1", true)}, want: []string{"u1", "u3"}},
	} {
		t.Run(name, func(t *testing.T) {
			module := &dbo4contactus.ContactusSpaceDbo{}
			module.Contacts = tc.others
			require.Equal(t, tc.want, tc.departure.departedUsers(module))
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
	module := &dbo4contactus.ContactusSpaceDbo{}

	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return RecordContactAuthorityTransition(ctx, tx, module, nil, spaceID, "c1", &before, memberBrief("u1", true), base, time.Now())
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
		return RecordContactAuthorityTransition(ctx, tx, module, nil, spaceID, "c1", &before, nil, base, time.Now())
	}), "enqueue failed")
}

func TestApplyContactUpdates_UserWhoLostAccessUsesEventProof(t *testing.T) {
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
		params.AddUserWhoLostAccess("brief_user")
		if err := applyContactUpdates(ctx, tx, params); err != nil {
			return err
		}
		require.Nil(t, params.lostAccessUserIDs)
		return applyContactUpdates(ctx, tx, params) // a second flush enqueues nothing more
	}))
	require.Len(t, hook.tasks, 1)
	require.Equal(t, "brief_user", hook.tasks[0][3])
	require.NotEmpty(t, hook.tasks[0][4])
}

// A departure through a brief whose contact has no document is recorded by
// an authority event of its own, the commit proof for the hook's tasks.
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
			params.AddUserWhoLostAccess("gone_user")
			if err := applyContactUpdates(ctx, tx, params); err != nil {
				return err
			}
			return applyContactUpdates(ctx, tx, params)
		})
	}
	require.NoError(t, run())
	require.Len(t, hook.tasks, 1)
	require.Equal(t, []any{"dalhookext", string(spaceID), "missing_contact", "gone_user"}, hook.tasks[0][:4])
	event := new(contract4contactus.ContactAuthorityEvent)
	require.NoError(t, db.Get(context.Background(), record.NewRecordWithData(memberremoval4contactus.AuthorityEventKey(spaceID, hook.tasks[0][4].(string)), event)))
	require.Equal(t, contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(spaceID), ContactID: "missing_contact",
		MembershipGeneration: event.MembershipGeneration, BindingGeneration: event.BindingGeneration, Status: "deleted",
		ObservedAt: event.ObservedAt, TransitionKind: contract4contactus.ContactAuthorityTransitionNative}, *event)

	hook.err = errors.New("enqueue failed")
	require.ErrorContains(t, run(), "enqueue failed")
}

// failingInsertTx fails every insert, as a transaction whose event write fails.
type failingInsertTx struct {
	dal.ReadwriteTransaction
}

func (failingInsertTx) Insert(context.Context, record.Record, ...dal.InsertOption) error {
	return errors.New("insert failed")
}

func TestApplyContactUpdates_DepartureEventInsertFailureFails(t *testing.T) {
	const spaceID coretypes.SpaceID = "space_hook_insertfail"
	const userID = "user_hook_insertfail"
	withMemberRemovalHook(t)
	db := sneatcoretesting.NewMemoryDB()
	seedTestSpace(t, db, spaceID, userID)
	require.ErrorContains(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		params := NewContactWorkerParams(NewContactusSpaceWorkerParams(facade.NewUserContext(userID), spaceID), "missing_contact")
		if err := params.GetRecords(ctx, tx); err != nil {
			return err
		}
		params.AddUserWhoLostAccess("gone_user")
		return applyContactUpdates(ctx, failingInsertTx{ReadwriteTransaction: tx}, params)
	}), "insert failed")
}
