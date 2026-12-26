package facade4contactus

// Acceptance tests for Contactus's member-removal hook
// (memberremoval4contactus), driven through the real Contactus facades.
// Verifies codegrapher-team-plan#ac:member-removal-hook-durable.

import (
	"context"
	"errors"
	"fmt"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"slices"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo/recordset"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/contactus/backend/memberremoval4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/delaying"
	"github.com/strongo/strongoapp/person"
)

const hookTestExtID = "seatext"

type hookTask struct {
	params delaying.Params
	args   []string
}

// hookQueue stands in for Cloud Tasks: it keeps every enqueued task and
// delivers one on demand through the hook's real delayed function.
type hookQueue struct {
	deliver func(ctx context.Context, extID, spaceID, contactID, userID, proofEventID, changedAt string) error
	tasks   []hookTask
	err     error
	failAt  int // when set, the failAt-th enqueue fails
	calls   int
}

func (q *hookQueue) ID() string          { return "hook-queue" }
func (q *hookQueue) Implementation() any { return nil }
func (q *hookQueue) EnqueueWork(_ context.Context, params delaying.Params, args ...any) error {
	if q.err != nil {
		return q.err
	}
	if q.calls++; q.calls == q.failAt {
		return fmt.Errorf("enqueue %d failed", q.calls)
	}
	task := hookTask{params: params}
	for _, arg := range args {
		task.args = append(task.args, arg.(string))
	}
	q.tasks = append(q.tasks, task)
	return nil
}
func (q *hookQueue) EnqueueWorkMulti(context.Context, delaying.Params, ...[]any) error {
	return errors.New("not used")
}

func (q *hookQueue) run(ctx context.Context, task hookTask) error {
	a := task.args
	return q.deliver(ctx, a[0], a[1], a[2], a[3], a[4], a[5])
}

func (task hookTask) changedAt(t *testing.T) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339Nano, task.args[5])
	require.NoError(t, err)
	return at
}

// seatExtension is a fake extension holding paid seats. Like CodeGrapher, it
// releases only a seat assigned before the change time, so it is idempotent
// and keeps a seat assigned after a rejoin.
type seatExtension struct {
	seats    map[string]time.Time // userID -> assigned at
	calls    []memberremoval4contactus.MemberRemoval
	releases int
	failures int // the next calls that fail
}

func (e *seatExtension) handle(_ context.Context, removal memberremoval4contactus.MemberRemoval) error {
	e.calls = append(e.calls, removal)
	if e.failures > 0 {
		e.failures--
		return errors.New("extension temporarily unavailable")
	}
	if assignedAt, ok := e.seats[removal.UserID]; ok && assignedAt.Before(removal.ChangedAt) {
		delete(e.seats, removal.UserID)
		e.releases++
	}
	return nil
}

// installHook registers the fake extension, holding a seat for each of
// seatedUserIDs assigned long before anything else happens, and the fake
// queue.
func installHook(t *testing.T, seatedUserIDs ...string) (*hookQueue, *seatExtension) {
	t.Helper()
	queue := &hookQueue{}
	memberremoval4contactus.InitDelays(func(key string, fn any) delaying.Delayer {
		queue.deliver = fn.(func(context.Context, string, string, string, string, string, string) error)
		return queue
	})
	ext := &seatExtension{seats: map[string]time.Time{}}
	for _, userID := range seatedUserIDs {
		ext.seats[userID] = time.Now().Add(-time.Hour)
	}
	t.Cleanup(memberremoval4contactus.RegisterHandler(hookTestExtID, ext.handle))
	return queue, ext
}

// newHookFixture registers the fake extension and the fake queue, and joins
// the target user to the membership fixture's Space, with a seat assigned
// long before anything else happens.
func newHookFixture(t *testing.T) (context.Context, dal.DB, *hookQueue, *seatExtension) {
	t.Helper()
	ctx, db := newMembershipFixture(t, true)
	queue, ext := installHook(t, membershipTargetID)

	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)))
	require.Empty(t, queue.tasks, "joining enqueues nothing")
	requireTargetIsMember(t, db, true)
	return ctx, db, queue, ext
}

func requireTargetIsMember(t *testing.T, db dal.DB, want bool) {
	t.Helper()
	contact := readMembershipContact(t, db)
	isMember := contact.Data.Status == "active" && slices.Contains(contact.Data.Roles, const4contactus.SpaceMemberRoleMember)
	require.Equal(t, want, isMember, "target contact: status=%s roles=%v", contact.Data.Status, contact.Data.Roles)
}

func targetContactRequest() dto4contactus.ContactRequest {
	return dto4contactus.ContactRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ContactID: membershipContactID}
}

func removeTarget(ctx context.Context) error {
	return RemoveSpaceMember(userCtx(ctx, membershipManagerID), targetContactRequest())
}

func requireOneHookTask(t *testing.T, queue *hookQueue, before, after time.Time) hookTask {
	t.Helper()
	require.Len(t, queue.tasks, 1, "one task per registered extension")
	task := queue.tasks[0]
	require.Equal(t, memberremoval4contactus.Queue, task.params.Queue())
	require.Equal(t, 5*time.Minute, task.params.Delay())
	require.Equal(t, []string{hookTestExtID, string(testSpaceID), membershipContactID, membershipTargetID}, task.args[:4])
	require.NotEmpty(t, task.args[4], "the task names the authority event that proves the commit")
	changedAt := task.changedAt(t)
	require.False(t, changedAt.Before(before.Truncate(time.Microsecond)), "change time %s is inside the transaction (after %s)", changedAt, before)
	require.False(t, changedAt.After(after), "change time %s is inside the transaction (before %s)", changedAt, after)
	return task
}

// AC member-removal-hook-durable: removal, archive and loss of the member role
// each give at least one call naming the Space, the user and the change time,
// retried until the extension succeeds; a repeated call changes nothing more.
func TestMemberRemovalHook_EveryWayOfLeaving(t *testing.T) {
	for name, leave := range map[string]func(ctx context.Context) error{
		"removed from the space": removeTarget,
		"archived as a status": func(ctx context.Context) error {
			return SetContactsStatus(userCtx(ctx, membershipManagerID), dto4contactus.SetContactsStatusRequest{
				ContactsRequest: dto4contactus.ContactsRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ContactIDs: []string{membershipContactID}},
				Status:          "archived",
			})
		},
		"archived with archive_contact": func(ctx context.Context) error {
			return ArchiveContact(userCtx(ctx, membershipManagerID), targetContactRequest())
		},
		"contact deleted": func(ctx context.Context) error {
			return DeleteContact(userCtx(ctx, membershipManagerID), targetContactRequest())
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, db, queue, ext := newHookFixture(t)
			before := time.Now()
			require.NoError(t, leave(facade.WithSneatDB(ctx, readsBeforeWritesDB{DB: db})))
			after := time.Now()
			requireTargetIsMember(t, db, false)
			task := requireOneHookTask(t, queue, before, after)
			require.Empty(t, ext.calls, "nothing is called inside the Contactus code path")

			ext.failures = 1
			require.Error(t, queue.run(ctx, task), "a failed call is returned so the task is retried")
			require.Equal(t, 1, len(ext.seats), "the failed call released nothing")
			require.NoError(t, queue.run(ctx, task), "the retried task succeeds")
			require.NoError(t, queue.run(ctx, task), "a repeated delivery is harmless")

			require.Len(t, ext.calls, 3)
			for _, call := range ext.calls {
				require.Equal(t, memberremoval4contactus.MemberRemoval{SpaceID: testSpaceID, UserID: membershipTargetID, ContactID: membershipContactID, ChangedAt: task.changedAt(t)}, call)
			}
			require.Equal(t, 1, ext.releases)
			require.Empty(t, ext.seats)
		})
	}
}

// abortingDB runs each read-write transaction's worker in full and then fails
// the transaction, as a commit that never happened.
type abortingDB struct {
	dal.DB
}

var errCommitFailed = errors.New("commit failed")

func (db abortingDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := f(ctx, tx); err != nil {
			return err
		}
		return errCommitFailed
	}, options...)
}

// readsBeforeWritesDB fails any read that follows a write in the same
// read-write transaction, as Firestore does. The memory DB does not.
type readsBeforeWritesDB struct {
	dal.DB
}

var errReadAfterWrite = errors.New("read after write in a transaction")

func (db readsBeforeWritesDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, &readsBeforeWritesTx{ReadwriteTransaction: tx})
	}, options...)
}

type readsBeforeWritesTx struct {
	dal.ReadwriteTransaction
	wrote bool
}

func (tx *readsBeforeWritesTx) read() error {
	if tx.wrote {
		return errReadAfterWrite
	}
	return nil
}

func (tx *readsBeforeWritesTx) Get(ctx context.Context, r record.Record) error {
	if err := tx.read(); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.Get(ctx, r)
}

func (tx *readsBeforeWritesTx) Exists(ctx context.Context, key *record.Key) (bool, error) {
	if err := tx.read(); err != nil {
		return false, err
	}
	return tx.ReadwriteTransaction.Exists(ctx, key)
}

func (tx *readsBeforeWritesTx) GetMulti(ctx context.Context, records []record.Record) error {
	if err := tx.read(); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.GetMulti(ctx, records)
}

func (tx *readsBeforeWritesTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if err := tx.read(); err != nil {
		return nil, err
	}
	return tx.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, query)
}

func (tx *readsBeforeWritesTx) ExecuteQueryToRecordsetReader(ctx context.Context, query dal.Query, options ...recordset.Option) (dal.RecordsetReader, error) {
	if err := tx.read(); err != nil {
		return nil, err
	}
	return tx.ReadwriteTransaction.ExecuteQueryToRecordsetReader(ctx, query, options...)
}

func (tx *readsBeforeWritesTx) Set(ctx context.Context, r record.Record) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.Set(ctx, r)
}

func (tx *readsBeforeWritesTx) SetMulti(ctx context.Context, records []record.Record) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.SetMulti(ctx, records)
}

func (tx *readsBeforeWritesTx) Insert(ctx context.Context, r record.Record, opts ...dal.InsertOption) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.Insert(ctx, r, opts...)
}

func (tx *readsBeforeWritesTx) InsertMulti(ctx context.Context, records []record.Record, opts ...dal.InsertOption) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.InsertMulti(ctx, records, opts...)
}

func (tx *readsBeforeWritesTx) Update(ctx context.Context, key *record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.Update(ctx, key, updates, preconditions...)
}

func (tx *readsBeforeWritesTx) UpdateRecord(ctx context.Context, r record.Record, updates []update.Update, preconditions ...dal.Precondition) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.UpdateRecord(ctx, r, updates, preconditions...)
}

func (tx *readsBeforeWritesTx) UpdateMulti(ctx context.Context, keys []*record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.UpdateMulti(ctx, keys, updates, preconditions...)
}

func (tx *readsBeforeWritesTx) Delete(ctx context.Context, key *record.Key) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.Delete(ctx, key)
}

func (tx *readsBeforeWritesTx) DeleteMulti(ctx context.Context, keys []*record.Key) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.DeleteMulti(ctx, keys)
}

func TestReadsBeforeWritesDB(t *testing.T) {
	db := readsBeforeWritesDB{DB: sneatcoretesting.NewMemoryDB()}
	key := dal4contactus.NewContactKey(testSpaceID, "guard")
	r := func() record.Record { return dal4contactus.NewContactEntry(testSpaceID, "guard").Record }
	ctx := context.Background()
	writes := map[string]func(tx dal.ReadwriteTransaction) error{
		"set":          func(tx dal.ReadwriteTransaction) error { return tx.Set(ctx, r()) },
		"set multi":    func(tx dal.ReadwriteTransaction) error { return tx.SetMulti(ctx, []record.Record{r()}) },
		"insert":       func(tx dal.ReadwriteTransaction) error { return tx.Insert(ctx, r()) },
		"insert multi": func(tx dal.ReadwriteTransaction) error { return tx.InsertMulti(ctx, []record.Record{r()}) },
		"update":       func(tx dal.ReadwriteTransaction) error { return tx.Update(ctx, key, nil) },
		"update record": func(tx dal.ReadwriteTransaction) error {
			return tx.UpdateRecord(ctx, r(), nil)
		},
		"update multi": func(tx dal.ReadwriteTransaction) error { return tx.UpdateMulti(ctx, []*record.Key{key}, nil) },
		"delete":       func(tx dal.ReadwriteTransaction) error { return tx.Delete(ctx, key) },
		"delete multi": func(tx dal.ReadwriteTransaction) error { return tx.DeleteMulti(ctx, []*record.Key{key}) },
	}
	reads := map[string]func(tx dal.ReadwriteTransaction) error{
		"get":       func(tx dal.ReadwriteTransaction) error { return tx.Get(ctx, r()) },
		"get multi": func(tx dal.ReadwriteTransaction) error { return tx.GetMulti(ctx, []record.Record{r()}) },
		"exists": func(tx dal.ReadwriteTransaction) error {
			_, err := tx.Exists(ctx, key)
			return err
		},
		"records reader": func(tx dal.ReadwriteTransaction) error {
			_, err := tx.ExecuteQueryToRecordsReader(ctx, nil)
			return err
		},
		"recordset reader": func(tx dal.ReadwriteTransaction) error {
			_, err := tx.ExecuteQueryToRecordsetReader(ctx, nil)
			return err
		},
	}
	for writeName, write := range writes {
		t.Run(writeName, func(t *testing.T) {
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				_ = tx.Get(ctx, r())
				_, _ = tx.Exists(ctx, key)
				_ = write(tx)
				for readName, read := range reads {
					require.ErrorIs(t, read(tx), errReadAfterWrite, readName)
				}
				return nil
			}))
		})
	}
}

func requireNoAuthorityEvent(t *testing.T, db dal.DB, task hookTask) {
	t.Helper()
	event := new(contract4contactus.ContactAuthorityEvent)
	err := db.Get(context.Background(), record.NewRecordWithData(memberremoval4contactus.AuthorityEventKey(testSpaceID, task.args[4]), event))
	require.True(t, record.IsNotFound(err), "the aborted attempt's authority event must not exist, got %v", err)
}

// AC member-removal-hook-durable: the task queued by a failed transaction
// finds the member still present and calls nothing.
func TestMemberRemovalHook_FailedTransactionCallsNothing(t *testing.T) {
	ctx, db, queue, ext := newHookFixture(t)
	abortCtx := facade.WithSneatDB(ctx, abortingDB{DB: db})

	require.ErrorIs(t, removeTarget(abortCtx), errCommitFailed)

	requireTargetIsMember(t, db, true)
	require.Len(t, queue.tasks, 1, "the attempt enqueued its task before failing")
	requireNoAuthorityEvent(t, db, queue.tasks[0])
	require.NoError(t, queue.run(ctx, queue.tasks[0]))
	require.Empty(t, ext.calls)
	require.Len(t, ext.seats, 1)
}

// Plan Task 20: an aborted and a committed removal attempt together give one
// effective seat release, whichever task runs first.
func TestMemberRemovalHook_AbortedAndCommittedAttemptsReleaseOnce(t *testing.T) {
	for name, order := range map[string][]int{"aborted task first": {0, 1}, "committed task first": {1, 0}} {
		t.Run(name, func(t *testing.T) {
			ctx, db, queue, ext := newHookFixture(t)
			require.ErrorIs(t, removeTarget(facade.WithSneatDB(ctx, abortingDB{DB: db})), errCommitFailed)
			require.NoError(t, removeTarget(ctx))
			require.Len(t, queue.tasks, 2)
			requireNoAuthorityEvent(t, db, queue.tasks[0])

			for _, i := range order {
				require.NoError(t, queue.run(ctx, queue.tasks[i]))
			}
			require.Len(t, ext.calls, 1, "only the committed attempt calls the extension")
			require.Equal(t, 1, ext.releases)
			require.Empty(t, ext.seats)
		})
	}
}

// leaveForRejoin ends the target's membership and restores their contact, so
// that they can rejoin through it. The restore gives no access by itself: the
// rejoin is the separate EnsureSpaceMember call.
func leaveForRejoin(ctx context.Context) error {
	if err := ArchiveContact(userCtx(ctx, membershipManagerID), targetContactRequest()); err != nil {
		return err
	}
	return SetContactsStatus(userCtx(ctx, membershipManagerID), statusRequest(string(dbmodels.StatusActive), membershipContactID))
}

// Plan Task 20: a removal and a rejoin before the task runs. The call still
// arrives (the member was not a member for a while after the change time);
// the old seat is released and a seat assigned after the rejoin is kept.
func TestMemberRemovalHook_RemovalAndRejoinBeforeDispatch(t *testing.T) {
	t.Run("without a fresh seat", func(t *testing.T) {
		ctx, db, queue, ext := newHookFixture(t)
		require.NoError(t, leaveForRejoin(ctx))
		require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)))
		requireTargetIsMember(t, db, true)
		require.Len(t, queue.tasks, 1, "rejoining enqueues nothing")

		require.NoError(t, queue.run(ctx, queue.tasks[0]))
		require.Len(t, ext.calls, 1)
		require.Equal(t, 1, ext.releases, "the seat assigned before the removal is released")
		require.Empty(t, ext.seats)
	})
	t.Run("with a fresh seat", func(t *testing.T) {
		ctx, db, queue, ext := newHookFixture(t)
		require.NoError(t, leaveForRejoin(ctx))
		require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)))
		requireTargetIsMember(t, db, true)
		require.Len(t, queue.tasks, 1)
		freshSeat := queue.tasks[0].changedAt(t).Add(time.Second)
		ext.seats[membershipTargetID] = freshSeat // reassigned after the rejoin

		require.NoError(t, queue.run(ctx, queue.tasks[0]))
		require.NoError(t, queue.run(ctx, queue.tasks[0]), "a redelivery keeps it too")
		require.Len(t, ext.calls, 2)
		require.Zero(t, ext.releases)
		require.Equal(t, map[string]time.Time{membershipTargetID: freshSeat}, ext.seats, "the seat assigned after the rejoin is kept")
	})
}

// A departure is never committed without its tasks: an enqueue failure fails
// the removing transaction.
func TestMemberRemovalHook_EnqueueFailureFailsTheRemoval(t *testing.T) {
	ctx, db, queue, _ := newHookFixture(t)
	queue.err = errors.New("cloud tasks unavailable")
	require.ErrorContains(t, removeTarget(ctx), "cloud tasks unavailable")
	requireTargetIsMember(t, db, true)
	require.Contains(t, readMembershipSpace(t, db).Data.UserIDs, membershipTargetID)
}

// writeContactDoc changes a contact document directly, to set up drift.
func writeContactDoc(t *testing.T, db dal.DB, contactID string, updates ...update.Update) {
	t.Helper()
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4contactus.NewContactKey(testSpaceID, contactID), updates)
	}))
}

func roleGateRemoval(contactID string) dto4contactus.ContactRequest {
	return dto4contactus.ContactRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ContactID: contactID}
}

// A member bound only by a brief (the contact document is missing) and
// removed from the Space gets the call even after rejoining before dispatch;
// an aborted attempt still calls nothing.
func TestMemberRemovalHook_BriefOnlyRemoval(t *testing.T) {
	setUp := func(t *testing.T) (context.Context, dal.DB, *hookQueue, *seatExtension) {
		ctx, db := newRemoveMemberFixture(t)
		require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Delete(ctx, dal4contactus.NewContactKey(testSpaceID, roleGateMemberContactID))
		}))
		queue, ext := installHook(t, roleGateMemberUserID)
		return ctx, db, queue, ext
	}
	t.Run("committed, then rejoined before dispatch", func(t *testing.T) {
		ctx, db, queue, ext := setUp(t)
		require.NoError(t, RemoveSpaceMember(userCtx(ctx, roleGateOwnerUserID), roleGateRemoval(roleGateMemberContactID)))
		require.NotContains(t, readSpaceUserIDs(t, db), roleGateMemberUserID)
		require.Len(t, queue.tasks, 1)
		require.Equal(t, []string{hookTestExtID, string(testSpaceID), roleGateMemberContactID, roleGateMemberUserID}, queue.tasks[0].args[:4])

		require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, dbo4spaceus.NewSpaceKey(testSpaceID), []update.Update{
				update.ByFieldName("userIDs", []string{roleGateOwnerUserID, roleGateMemberUserID})})
		}))
		require.NoError(t, queue.run(ctx, queue.tasks[0]))
		require.Len(t, ext.calls, 1, "the rejoin does not hide the committed departure")
		require.Equal(t, 1, ext.releases)
	})
	t.Run("aborted", func(t *testing.T) {
		ctx, db, queue, ext := setUp(t)
		require.ErrorIs(t, RemoveSpaceMember(userCtx(facade.WithSneatDB(ctx, abortingDB{DB: db}), roleGateOwnerUserID), roleGateRemoval(roleGateMemberContactID)), errCommitFailed)
		require.Contains(t, readSpaceUserIDs(t, db), roleGateMemberUserID)
		require.Len(t, queue.tasks, 1)
		requireNoAuthorityEvent(t, db, queue.tasks[0])
		require.NoError(t, queue.run(ctx, queue.tasks[0]))
		require.Empty(t, ext.calls)
	})
}

// Ending a stale duplicate contact still bound to a user does not end the
// membership that user holds through the contact their own user record names,
// whichever writer ends it. Without that record the departure is emitted: a
// brief alone never suppresses one.
func TestMemberRemovalHook_StaleDuplicateContact(t *testing.T) {
	end := map[string]func(ctx context.Context) error{
		"status archived": func(ctx context.Context) error {
			return SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(string(dbmodels.StatusArchived), roleGateOtherContactID))
		},
		"deleted": func(ctx context.Context) error {
			return DeleteContact(userCtx(ctx, roleGateOwnerUserID), roleGateRemoval(roleGateOtherContactID))
		},
		"archived": func(ctx context.Context) error {
			return ArchiveContact(userCtx(ctx, roleGateOwnerUserID), roleGateRemoval(roleGateOtherContactID))
		},
		"removed": func(ctx context.Context) error {
			return RemoveSpaceMember(userCtx(ctx, roleGateOwnerUserID), roleGateRemoval(roleGateOtherContactID))
		},
	}
	for name, endDuplicate := range end {
		t.Run(name, func(t *testing.T) {
			for _, ownRecord := range []bool{true, false} {
				t.Run(fmt.Sprintf("own record %v", ownRecord), func(t *testing.T) {
					ctx, db := newRoleGateFixture(t)
					queue, _ := installHook(t, roleGateMemberUserID)
					writeContactDoc(t, db, roleGateOtherContactID,
						update.ByFieldName("userID", roleGateMemberUserID),
						update.ByFieldName("roles", []string{const4contactus.SpaceMemberRoleMember}))
					if ownRecord {
						seedUserRecord(t, db, roleGateMemberUserID, roleGateMemberContactID)
					}

					require.NoError(t, endDuplicate(facade.WithSneatDB(ctx, readsBeforeWritesDB{DB: db})))

					if ownRecord {
						require.Empty(t, queue.tasks, "the member still holds membership through their own contact")
						return
					}
					require.Len(t, queue.tasks, 1, "no evidence: the departure is emitted")
					require.Equal(t, []string{hookTestExtID, string(testSpaceID), roleGateOtherContactID, roleGateMemberUserID}, queue.tasks[0].args[:4])
				})
			}
		})
	}
}

// A member bound by the brief's role alone (the document lacks it) loses
// membership when the contact is archived, and the call arrives.
func TestMemberRemovalHook_BriefOnlyRoleLoss(t *testing.T) {
	ctx, db := newRoleGateFixture(t)
	queue, ext := installHook(t, roleGateMemberUserID)
	writeContactDoc(t, db, roleGateMemberContactID, update.ByFieldName("roles", []string{}))

	require.NoError(t, ArchiveContact(userCtx(ctx, roleGateOwnerUserID), roleGateRemoval(roleGateMemberContactID)))

	require.NotContains(t, readContactsModule(t, db).Data.Contacts, roleGateMemberContactID)
	require.Len(t, queue.tasks, 1)
	require.Equal(t, roleGateMemberUserID, queue.tasks[0].args[3])
	require.NoError(t, queue.run(ctx, queue.tasks[0]))
	require.Equal(t, 1, ext.releases)
}

// Archiving a contact whose document is already archived still removes its
// member brief, which ends the membership the brief held.
func TestMemberRemovalHook_StatusCascadeRemovesAMemberBrief(t *testing.T) {
	ctx, db := newRoleGateFixture(t)
	queue, ext := installHook(t, roleGateMemberUserID)
	writeContactDoc(t, db, roleGateMemberContactID, update.ByFieldName("status", dbmodels.StatusArchived))

	require.NoError(t, SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(string(dbmodels.StatusArchived), roleGateMemberContactID)))

	require.Len(t, queue.tasks, 1)
	require.Equal(t, roleGateMemberUserID, queue.tasks[0].args[3])
	require.NoError(t, queue.run(ctx, queue.tasks[0]))
	require.Equal(t, 1, ext.releases)
}

// Deleting a contact whose document is already deleted still removes its
// member brief, which ends the membership the brief held.
func TestMemberRemovalHook_DeleteRemovesAMemberBriefOfADeletedDocument(t *testing.T) {
	ctx, db := newRoleGateFixture(t)
	queue, ext := installHook(t, roleGateMemberUserID)
	writeContactDoc(t, db, roleGateMemberContactID, update.ByFieldName("status", dbmodels.StatusDeleted))

	require.NoError(t, DeleteContact(userCtx(ctx, roleGateOwnerUserID), roleGateRemoval(roleGateMemberContactID)))

	require.Len(t, queue.tasks, 1)
	require.NoError(t, queue.run(ctx, queue.tasks[0]))
	require.Equal(t, 1, ext.releases)
}

// Deleting a contact deletes its descendants and removes the brief of each,
// so a member among the descendants leaves the Space and the call arrives.
func TestMemberRemovalHook_DeleteCascadeRemovesDescendantBriefs(t *testing.T) {
	ctx, db := newRoleGateFixture(t)
	queue, ext := installHook(t, roleGateMemberUserID)
	child := &briefs4contactus.ContactBrief{}
	child.RelatedAs = RelatedAsChild
	writeContactDoc(t, db, roleGateOtherContactID, update.ByFieldPath([]string{"contacts", roleGateMemberContactID}, child))

	require.NoError(t, DeleteContact(userCtx(facade.WithSneatDB(ctx, readsBeforeWritesDB{DB: db}), roleGateOwnerUserID), roleGateRemoval(roleGateOtherContactID)))

	require.Equal(t, dbmodels.StatusDeleted, readRoleGateContact(t, db, roleGateMemberContactID).Data.Status)
	module := readContactsModule(t, db)
	require.NotContains(t, module.Data.Contacts, roleGateOtherContactID)
	require.NotContains(t, module.Data.Contacts, roleGateMemberContactID, "the descendant's brief is removed too")
	require.Contains(t, module.Data.Contacts, roleGateOwnerContactID)
	require.Len(t, queue.tasks, 1)
	require.Equal(t, []string{hookTestExtID, string(testSpaceID), roleGateMemberContactID, roleGateMemberUserID}, queue.tasks[0].args[:4])
	require.NoError(t, queue.run(ctx, queue.tasks[0]))
	require.Equal(t, 1, ext.releases)
}

// A departure is never committed without every extension's task: when the
// second extension's enqueue fails, the removing transaction fails.
func TestMemberRemovalHook_SecondEnqueueFailureFailsTheRemoval(t *testing.T) {
	ctx, db, queue, _ := newHookFixture(t)
	t.Cleanup(memberremoval4contactus.RegisterHandler("zzext", func(context.Context, memberremoval4contactus.MemberRemoval) error { return nil }))
	queue.failAt = 2
	require.ErrorContains(t, removeTarget(ctx), "enqueue 2 failed")
	require.Len(t, queue.tasks, 1, "the first extension's task was enqueued")
	requireTargetIsMember(t, db, true)
	require.Contains(t, readMembershipSpace(t, db).Data.UserIDs, membershipTargetID)
	requireNoAuthorityEvent(t, db, queue.tasks[0])
}

// failingUserReadsDB fails, in every read-write transaction, a multi-read of
// user records: the member-removal hook's evidence read.
type failingUserReadsDB struct {
	dal.DB
}

func (db failingUserReadsDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, failingUserReadsTx{ReadwriteTransaction: tx})
	}, options...)
}

type failingUserReadsTx struct {
	dal.ReadwriteTransaction
}

func (tx failingUserReadsTx) GetMulti(ctx context.Context, records []record.Record) error {
	if len(records) > 0 && records[0].Key().Collection() == dbo4userus.Kind {
		return errors.New("user records unavailable")
	}
	return tx.ReadwriteTransaction.GetMulti(ctx, records)
}

// A writer that cannot read the departing user's evidence fails rather than
// guess, and writes nothing.
func TestMemberRemovalHook_EvidenceReadFailureFailsTheChange(t *testing.T) {
	for name, leave := range map[string]func(ctx context.Context) error{
		"archive": func(ctx context.Context) error {
			return ArchiveContact(userCtx(ctx, membershipManagerID), targetContactRequest())
		},
		"delete": func(ctx context.Context) error {
			return DeleteContact(userCtx(ctx, membershipManagerID), targetContactRequest())
		},
		"archive status": func(ctx context.Context) error {
			return SetContactsStatus(userCtx(ctx, membershipManagerID), statusRequest(string(dbmodels.StatusArchived), membershipContactID))
		},
		"remove": func(ctx context.Context) error {
			return RemoveSpaceMember(userCtx(ctx, membershipManagerID), targetContactRequest())
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, db, queue, _ := newHookFixture(t)
			require.ErrorContains(t, leave(facade.WithSneatDB(ctx, failingUserReadsDB{DB: db})), "user records unavailable")
			requireTargetIsMember(t, db, true)
			require.Empty(t, queue.tasks)
		})
	}
}

// Copying a document's roles onto its brief can strip a member role the
// request never named. That ends a membership and triggers the hook, so it
// takes the membership-ending authority like every other route.
func TestMemberRemovalHook_RoleEditThatEndsAMembership(t *testing.T) {
	t.Run("an ordinary member is refused", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		queue, _ := installHook(t)
		writeContactDoc(t, db, roleGateOwnerContactID, update.ByFieldName("roles", []string{}))

		_, _, _, err := UpdateContact(userCtx(facade.WithSneatDB(ctx, readsBeforeWritesDB{DB: db}), roleGateMemberUserID),
			setRolesRequest(roleGateOwnerContactID, []string{"volunteer"}, nil))

		require.ErrorIs(t, err, facade.ErrForbidden)
		require.ErrorContains(t, err, "manage space membership")
		require.Contains(t, readRoleGateBriefRoles(t, db, roleGateOwnerContactID), const4contactus.SpaceMemberRoleMember)
		require.Empty(t, queue.tasks)
	})
	t.Run("a manager's edit ends it and the call arrives", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		queue, ext := installHook(t, roleGateMemberUserID)
		writeContactDoc(t, db, roleGateMemberContactID, update.ByFieldName("roles", []string{}))

		_, _, _, err := UpdateContact(userCtx(facade.WithSneatDB(ctx, readsBeforeWritesDB{DB: db}), roleGateOwnerUserID),
			setRolesRequest(roleGateMemberContactID, []string{"volunteer"}, nil))

		require.NoError(t, err)
		require.NotContains(t, readRoleGateBriefRoles(t, db, roleGateMemberContactID), const4contactus.SpaceMemberRoleMember)
		require.Len(t, queue.tasks, 1)
		require.Equal(t, roleGateMemberUserID, queue.tasks[0].args[3])
		require.NoError(t, queue.run(ctx, queue.tasks[0]))
		require.Equal(t, 1, ext.releases)
	})
	// A stale contact whose brief binds the member (its document lacks the
	// role) loses member when a manager edits its roles; the member still
	// belongs through their own contact when their user record says so.
	staleBrief := func(t *testing.T) (context.Context, dal.DB) {
		ctx, db := newRoleGateFixture(t)
		moduleKey := dbo4spaceus.NewSpaceModuleKey(testSpaceID, const4contactus.ExtensionID)
		require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, moduleKey, []update.Update{update.ByFieldPath([]string{"contacts", roleGateOtherContactID, "userID"}, roleGateMemberUserID)})
		}))
		writeContactDoc(t, db, roleGateOtherContactID, update.ByFieldName("roles", []string{}))
		return ctx, db
	}
	for _, ownRecord := range []bool{true, false} {
		t.Run(fmt.Sprintf("a stale brief, own record %v", ownRecord), func(t *testing.T) {
			ctx, db := staleBrief(t)
			queue, _ := installHook(t)
			if ownRecord {
				seedUserRecord(t, db, roleGateMemberUserID, roleGateMemberContactID)
			}

			_, _, _, err := UpdateContact(userCtx(facade.WithSneatDB(ctx, readsBeforeWritesDB{DB: db}), roleGateOwnerUserID),
				setRolesRequest(roleGateOtherContactID, []string{"volunteer"}, nil))

			require.NoError(t, err)
			require.NotContains(t, readRoleGateBriefRoles(t, db, roleGateOtherContactID), const4contactus.SpaceMemberRoleMember)
			if ownRecord {
				require.Empty(t, queue.tasks, "the member still holds membership through their own contact")
				return
			}
			require.Len(t, queue.tasks, 1, "no evidence: the departure is emitted")
			require.Equal(t, roleGateMemberUserID, queue.tasks[0].args[3])
		})
	}
	t.Run("an evidence read failure fails the edit", func(t *testing.T) {
		ctx, db := staleBrief(t)
		queue, _ := installHook(t)

		_, _, _, err := UpdateContact(userCtx(facade.WithSneatDB(ctx, failingUserReadsDB{DB: db}), roleGateOwnerUserID),
			setRolesRequest(roleGateOtherContactID, []string{"volunteer"}, nil))

		require.ErrorContains(t, err, "user records unavailable")
		require.Contains(t, readRoleGateBriefRoles(t, db, roleGateOtherContactID), const4contactus.SpaceMemberRoleMember)
		require.NotContains(t, readRoleGateContact(t, db, roleGateOtherContactID).Data.Roles, "volunteer")
		require.Empty(t, queue.tasks)
	})
	t.Run("an edit that keeps the member role needs no extra authority", func(t *testing.T) {
		ctx, _ := newRoleGateFixture(t)
		queue, _ := installHook(t)

		_, _, _, err := UpdateContact(userCtx(ctx, roleGateMemberUserID),
			setRolesRequest(roleGateMemberContactID, []string{"volunteer"}, nil))

		require.NoError(t, err)
		require.Empty(t, queue.tasks)
	})
}

// Creating a contact at a fixed ID must not replace a brief that binds a
// member (its document missing): that would end the membership without its
// gate, its evidence or the hook.
func TestMemberRemovalHook_FixedIDCreateCannotReplaceAMemberBrief(t *testing.T) {
	ctx, db := newRoleGateFixture(t)
	queue, _ := installHook(t)
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, dal4contactus.NewContactKey(testSpaceID, roleGateMemberContactID))
	}))
	request := dto4contactus.CreateContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		Status:       dbmodels.StatusActive,
		Type:         briefs4contactus.ContactTypePerson,
		Person: &dto4contactus.CreatePersonRequest{
			ContactBase: briefs4contactus.ContactBase{
				Status: dbmodels.StatusActive,
				ContactBrief: briefs4contactus.ContactBrief{
					Type:     briefs4contactus.ContactTypePerson,
					Gender:   dbmodels.GenderFemale,
					AgeGroup: dbmodels.AgeGroupAdult,
					Names:    &person.NameFields{FirstName: "Anna"},
				},
			},
		},
		ContactID: roleGateMemberContactID,
	}

	_, err := CreateContact(userCtx(ctx, roleGateOwnerUserID), false, request)

	require.ErrorIs(t, err, facade.ErrBadRequest)
	require.ErrorContains(t, err, "already has a brief that binds a member")
	require.Contains(t, readRoleGateBriefRoles(t, db, roleGateMemberContactID), const4contactus.SpaceMemberRoleMember)
	require.Empty(t, queue.tasks)
}
