package facade4contactus

// Acceptance tests for Contactus's member-removal hook
// (memberremoval4contactus), driven through the real Contactus facades.
// Verifies codegrapher-team-plan#ac:member-removal-hook-durable.

import (
	"context"
	"errors"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"slices"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/contactus/backend/memberremoval4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/require"
	"github.com/strongo/delaying"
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
}

func (q *hookQueue) ID() string          { return "hook-queue" }
func (q *hookQueue) Implementation() any { return nil }
func (q *hookQueue) EnqueueWork(_ context.Context, params delaying.Params, args ...any) error {
	if q.err != nil {
		return q.err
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
		"archived as a contact": func(ctx context.Context) error {
			return SetContactsStatus(userCtx(ctx, membershipManagerID), dto4contactus.SetContactsStatusRequest{
				ContactsRequest: dto4contactus.ContactsRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ContactIDs: []string{membershipContactID}},
				Status:          "archived",
			})
		},
		"loses the member role": func(ctx context.Context) error {
			return ArchiveContact(userCtx(ctx, membershipManagerID), targetContactRequest())
		},
		"contact deleted": func(ctx context.Context) error {
			return DeleteContact(userCtx(ctx, membershipManagerID), targetContactRequest())
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, db, queue, ext := newHookFixture(t)
			before := time.Now()
			require.NoError(t, leave(ctx))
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

// leaveForRejoin ends the target's membership in the way Contactus lets them
// rejoin through the same contact (RemoveSpaceMember deletes the contact's
// brief, after which a rejoin is a new invite and a new contact).
func leaveForRejoin(ctx context.Context) error {
	return ArchiveContact(userCtx(ctx, membershipManagerID), targetContactRequest())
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

// Archiving a stale duplicate contact still bound to a user does not end the
// membership that user holds through their current contact.
func TestMemberRemovalHook_StaleDuplicateContactIsNotADeparture(t *testing.T) {
	ctx, db := newRoleGateFixture(t)
	queue, _ := installHook(t, roleGateMemberUserID)
	writeContactDoc(t, db, roleGateOtherContactID, update.ByFieldName("userID", roleGateMemberUserID))

	require.NoError(t, SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(string(dbmodels.StatusArchived), roleGateOtherContactID)))

	require.Equal(t, dbmodels.StatusArchived, readRoleGateContact(t, db, roleGateOtherContactID).Data.Status)
	require.Empty(t, queue.tasks, "the member still holds membership through their own contact")
}

// A member bound by the brief's role alone (the document lacks it) loses
// membership when the role is stripped, and the call arrives.
func TestMemberRemovalHook_BriefOnlyRoleLoss(t *testing.T) {
	ctx, db := newRoleGateFixture(t)
	queue, ext := installHook(t, roleGateMemberUserID)
	writeContactDoc(t, db, roleGateMemberContactID, update.ByFieldName("roles", []string{}))

	require.NoError(t, ArchiveContact(userCtx(ctx, roleGateOwnerUserID), roleGateRemoval(roleGateMemberContactID)))

	require.NotContains(t, readRoleGateBriefRoles(t, db, roleGateMemberContactID), const4contactus.SpaceMemberRoleMember)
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
