package memberremoval4contactus

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	contractdal "github.com/sneat-co/sneat-ext-contracts/contactus/dal4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/delaying"
)

const (
	testSpace   coretypes.SpaceID = "space1"
	testContact string            = "contact1"
	testUser    string            = "user1"
)

type enqueued struct {
	params delaying.Params
	args   []any
}

type fakeDelayer struct {
	calls []enqueued
	err   error
}

func (f *fakeDelayer) ID() string          { return "fake" }
func (f *fakeDelayer) Implementation() any { return nil }
func (f *fakeDelayer) EnqueueWork(_ context.Context, params delaying.Params, args ...any) error {
	if f.err != nil {
		return f.err
	}
	f.calls = append(f.calls, enqueued{params: params, args: args})
	return nil
}
func (f *fakeDelayer) EnqueueWorkMulti(context.Context, delaying.Params, ...[]any) error {
	return errors.New("not used")
}

// withDelayer installs d as the hook's delayer for one test.
func withDelayer(t *testing.T, d delaying.Delayer) {
	t.Helper()
	mu.Lock()
	previous := delayer
	delayer = d
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		delayer = previous
		mu.Unlock()
	})
}

type recordingHandler struct {
	calls []MemberRemoval
	err   error
}

func (h *recordingHandler) handle(_ context.Context, removal MemberRemoval) error {
	h.calls = append(h.calls, removal)
	return h.err
}

func register(t *testing.T, extID coretypes.ExtID, h *recordingHandler) {
	t.Helper()
	t.Cleanup(RegisterHandler(extID, h.handle))
}

func TestRegisterHandler(t *testing.T) {
	noop := func(context.Context, MemberRemoval) error { return nil }
	require.PanicsWithValue(t, "memberremoval4contactus.RegisterHandler: extension ID is required", func() { RegisterHandler("", noop) })
	require.PanicsWithValue(t, "memberremoval4contactus.RegisterHandler: extension ID is required", func() { RegisterHandler(" ", noop) })
	require.PanicsWithValue(t, "memberremoval4contactus.RegisterHandler: handler is required", func() { RegisterHandler("ext", nil) })

	unregister := RegisterHandler("ext", noop)
	require.PanicsWithValue(t, `memberremoval4contactus.RegisterHandler: extension "ext" is already registered`, func() { RegisterHandler("ext", noop) })
	unregister()
	RegisterHandler("ext", noop)() // registrable again after unregistering
}

func TestInitDelays(t *testing.T) {
	d := &fakeDelayer{}
	withDelayer(t, nil)
	var key string
	var fn any
	InitDelays(func(k string, i any) delaying.Delayer {
		key, fn = k, i
		return d
	})
	require.Equal(t, "delayedContactusMemberRemoval", key)
	_, ok := fn.(func(context.Context, string, string, string, string, string, string) error)
	require.True(t, ok, "the delayed function has the string-only signature tasks serialise")
	mu.RLock()
	defer mu.RUnlock()
	require.Same(t, d, delayer)
}

func validDeparture() Departure {
	return Departure{SpaceID: testSpace, ContactID: testContact, UserID: testUser, ProofEventID: "proof"}
}

func TestEnqueue_RefusesInvalidDeparture(t *testing.T) {
	for name, mutate := range map[string]func(*Departure){
		"space":   func(d *Departure) { d.SpaceID = "" },
		"contact": func(d *Departure) { d.ContactID = " " },
		"user":    func(d *Departure) { d.UserID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			d := validDeparture()
			mutate(&d)
			require.ErrorContains(t, Enqueue(context.Background(), d), "invalid member departure")
		})
	}
}

func TestEnqueue_NothingRegistered(t *testing.T) {
	d := &fakeDelayer{}
	withDelayer(t, d)
	require.NoError(t, Enqueue(context.Background(), validDeparture()))
	require.Empty(t, d.calls)
}

func TestEnqueue_UninitializedDelayerFails(t *testing.T) {
	withDelayer(t, nil)
	register(t, "ext", &recordingHandler{})
	require.ErrorContains(t, Enqueue(context.Background(), validDeparture()), "delayer is not initialized")
}

func TestEnqueue_OneDelayedTaskPerExtension(t *testing.T) {
	d := &fakeDelayer{}
	withDelayer(t, d)
	register(t, "zeta", &recordingHandler{})
	register(t, "alpha", &recordingHandler{})
	at := time.Date(2026, 12, 11, 9, 0, 0, 123456789, time.FixedZone("x", 3600))
	defer func(f func() time.Time) { now = f }(now)
	now = func() time.Time { return at }

	require.NoError(t, Enqueue(context.Background(), validDeparture()))

	require.Len(t, d.calls, 2)
	for i, extID := range []string{"alpha", "zeta"} {
		call := d.calls[i]
		require.Equal(t, Queue, call.params.Queue())
		require.Equal(t, taskPath, call.params.Path())
		require.Equal(t, 5*time.Minute, call.params.Delay())
		require.Equal(t, []any{extID, string(testSpace), testContact, testUser, "proof", "2026-12-11T08:00:00.123456789Z"}, call.args)
	}
}

func TestEnqueue_EnqueueFailureFails(t *testing.T) {
	withDelayer(t, &fakeDelayer{err: errors.New("cloud tasks down")})
	register(t, "ext", &recordingHandler{})
	err := Enqueue(context.Background(), validDeparture())
	require.ErrorContains(t, err, `failed to enqueue member-removal task for extension "ext"`)
	require.ErrorContains(t, err, "cloud tasks down")
}

// --- delivery ---

const changedAtText = "2026-12-11T08:00:00.5Z"

func newDB(t *testing.T, records ...record.Record) (context.Context, dal.DB) {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()
	if len(records) > 0 {
		require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.InsertMulti(ctx, records)
		}))
	}
	return facade.WithSneatDB(context.Background(), db), db
}

func authorityEvent(t *testing.T, userID string, member bool, status string) (record.Record, string) {
	t.Helper()
	event := contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(testSpace), ContactID: testContact, UserID: userID,
		MembershipGeneration: strings.Repeat("a", 32), BindingGeneration: strings.Repeat("b", 32),
		Status: status, Member: member, ObservedAt: time.Now().UTC()}
	r, err := contractdal.NewAuthorityEventRecord(event)
	require.NoError(t, err)
	require.Equal(t, r.Key().String(), AuthorityEventKey(testSpace, event.ID()).String())
	return r, event.ID()
}

func spaceRecord(t *testing.T, userIDs ...string) record.Record {
	t.Helper()
	space := dbo4spaceus.NewSpaceEntry(testSpace)
	space.Data.Type = coretypes.SpaceTypeCompany
	space.Data.Title = "Acme"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = time.Now()
	space.Data.CreatedBy = "seed"
	space.Data.IncreaseVersion(time.Now(), "seed")
	space.Data.UserIDs = userIDs
	return space.Record
}

func TestDeliver_DropsMalformedPayload(t *testing.T) {
	h := &recordingHandler{}
	register(t, "ext", h)
	ctx, _ := newDB(t)
	require.NoError(t, deliver(ctx, "ext", string(testSpace), testContact, testUser, "", "not-a-time"))
	require.NoError(t, deliver(ctx, "ext", string(testSpace), testContact, "", "", changedAtText))
	require.Empty(t, h.calls)
}

func TestDeliver_UnregisteredExtensionIsRetried(t *testing.T) {
	ctx, _ := newDB(t)
	require.ErrorContains(t, deliver(ctx, "gone", string(testSpace), testContact, testUser, "", changedAtText), `no member-removal handler is registered for extension "gone"`)
}

func TestDeliver_DBUnavailableIsRetried(t *testing.T) {
	register(t, "ext", &recordingHandler{})
	ctx := facade.WithSneatDBProvider(context.Background(), func(context.Context) (dal.DB, error) { return nil, errors.New("no db") })
	require.ErrorContains(t, deliver(ctx, "ext", string(testSpace), testContact, testUser, "", changedAtText), "no db")
}

type failingGetDB struct {
	dal.DB
}

func (failingGetDB) Get(context.Context, record.Record) error { return errors.New("get failed") }

func TestDeliver_ReadFailureIsRetried(t *testing.T) {
	h := &recordingHandler{}
	register(t, "ext", h)
	ctx := facade.WithSneatDB(context.Background(), failingGetDB{DB: sneatcoretesting.NewMemoryDB()})
	for _, proof := range []string{"proof", ""} {
		require.ErrorContains(t, deliver(ctx, "ext", string(testSpace), testContact, testUser, proof, changedAtText), "get failed")
	}
	require.Empty(t, h.calls)
}

func TestDeliver_ProofEvent(t *testing.T) {
	departed, departedID := authorityEvent(t, testUser, false, string(dbmodels.StatusActive))
	archived, archivedID := authorityEvent(t, testUser, true, string(dbmodels.StatusArchived))
	rebound, reboundID := authorityEvent(t, "another", true, string(dbmodels.StatusActive))
	stillMember, stillMemberID := authorityEvent(t, testUser, true, string(dbmodels.StatusActive))
	ctx, _ := newDB(t, departed, archived, rebound, stillMember)

	for name, tc := range map[string]struct {
		proof, contact string
		wantCall       bool
	}{
		"committed removal":            {proof: departedID, contact: testContact, wantCall: true},
		"committed archive":            {proof: archivedID, contact: testContact, wantCall: true},
		"committed rebind":             {proof: reboundID, contact: testContact, wantCall: true},
		"aborted attempt":              {proof: strings.Repeat("f", 64), contact: testContact},
		"event shows membership":       {proof: stillMemberID, contact: testContact},
		"event of a different contact": {proof: departedID, contact: "contact2"},
	} {
		t.Run(name, func(t *testing.T) {
			h := &recordingHandler{}
			register(t, "ext", h)
			require.NoError(t, deliver(ctx, "ext", string(testSpace), tc.contact, testUser, tc.proof, changedAtText))
			if !tc.wantCall {
				require.Empty(t, h.calls)
				return
			}
			require.Equal(t, []MemberRemoval{{SpaceID: testSpace, UserID: testUser, ContactID: testContact,
				ChangedAt: time.Date(2026, 12, 11, 8, 0, 0, 500000000, time.UTC)}}, h.calls)
		})
	}
}

func TestDeliver_NoProofChecksSpaceUsers(t *testing.T) {
	for name, tc := range map[string]struct {
		records  func(t *testing.T) []record.Record
		wantCall bool
	}{
		"space gone":          {records: func(*testing.T) []record.Record { return nil }, wantCall: true},
		"user not in space":   {records: func(t *testing.T) []record.Record { return []record.Record{spaceRecord(t, "other")} }, wantCall: true},
		"user still in space": {records: func(t *testing.T) []record.Record { return []record.Record{spaceRecord(t, "other", testUser)} }},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, _ := newDB(t, tc.records(t)...)
			h := &recordingHandler{}
			register(t, "ext", h)
			require.NoError(t, deliver(ctx, "ext", string(testSpace), testContact, testUser, "", changedAtText))
			require.Equal(t, tc.wantCall, len(h.calls) == 1, "calls: %v", h.calls)
		})
	}
}

func TestDeliver_HandlerErrorIsRetriedUntilSuccess(t *testing.T) {
	departed, departedID := authorityEvent(t, testUser, false, string(dbmodels.StatusActive))
	ctx, _ := newDB(t, departed)
	h := &recordingHandler{err: errors.New("busy")}
	register(t, "ext", h)

	err := deliver(ctx, "ext", string(testSpace), testContact, testUser, departedID, changedAtText)
	require.ErrorContains(t, err, `member-removal handler of extension "ext" failed`)
	require.ErrorContains(t, err, "busy")

	h.err = nil
	require.NoError(t, deliver(ctx, "ext", string(testSpace), testContact, testUser, departedID, changedAtText))
	require.Len(t, h.calls, 2)
}
