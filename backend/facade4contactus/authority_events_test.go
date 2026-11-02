package facade4contactus

import (
	"context"
	"errors"
	"github.com/sneat-co/sneat-go-core/facade"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	eventdal "github.com/sneat-co/sneat-ext-contracts/contactus/dal4contactus"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
)

type orderedAuthorityTx struct {
	dal.ReadwriteTransaction
	wrote bool
}

func (tx *orderedAuthorityTx) GetMulti(ctx context.Context, records []record.Record) error {
	if tx.wrote {
		return errors.New("Firestore forbids reads after writes")
	}
	return tx.ReadwriteTransaction.GetMulti(ctx, records)
}
func (tx *orderedAuthorityTx) Update(ctx context.Context, key *record.Key, updates []update.Update, p ...dal.Precondition) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.Update(ctx, key, updates, p...)
}
func (tx *orderedAuthorityTx) Insert(ctx context.Context, r record.Record, p ...dal.InsertOption) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.Insert(ctx, r, p...)
}
func nativeAuthorityEvent(t *testing.T, s dal4contactus.MemberAuthority) record.Record {
	t.Helper()
	r, err := eventdal.NewAuthorityEventRecord(contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: s.SpaceID, ContactID: s.ContactID, UserID: s.UserID, MembershipGeneration: s.MembershipGeneration, BindingGeneration: s.BindingGeneration, Status: "active", Member: true, ObservedAt: time.Now().UTC()})
	require.NoError(t, err)
	return r
}
func TestNativeLegacyEnrollmentIsMetadataOnlyAtomicAndRetrySafe(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)
	request := membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)
	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), request))
	original := readMembershipContact(t, db).Data.ContactBase
	// Explicit test seed represents a legitimate pre-epoch member, not a grant.
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, readMembershipContact(t, db).Key, []update.Update{update.ByFieldName("membershipGeneration", ""), update.ByFieldName("bindingGeneration", "")})
	}))
	var attempted dal4contactus.MemberAuthority
	rollback := errors.New("product admission failed after metadata/event write")
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ordered := &orderedAuthorityTx{ReadwriteTransaction: tx}
		snapshot, e := dal4contactus.ReadCurrentMemberAuthority(ctx, ordered, testSpaceID, membershipContactID, membershipTargetID)
		require.NoError(t, e)
		require.True(t, snapshot.NeedsEnrollment)
		plan, e := dal4contactus.PrepareContactAuthorityEnrollment(ctx, ordered, testSpaceID, membershipContactID, membershipTargetID)
		require.NoError(t, e)
		attempted = plan.Snapshot()
		require.False(t, attempted.NeedsEnrollment)
		require.NoError(t, plan.Apply(ctx))
		return rollback
	})
	require.ErrorIs(t, err, rollback)
	require.Empty(t, readMembershipContact(t, db).Data.MembershipGeneration)
	require.True(t, record.IsNotFound(db.Get(ctx, nativeAuthorityEvent(t, attempted))), "rolled-back event escaped its membership transaction")
	var committed dal4contactus.MemberAuthority
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ordered := &orderedAuthorityTx{ReadwriteTransaction: tx}
		plan, e := dal4contactus.PrepareContactAuthorityEnrollment(ctx, ordered, testSpaceID, membershipContactID, membershipTargetID)
		if e != nil {
			return e
		}
		committed = plan.Snapshot()
		if e = plan.Apply(ctx); e != nil {
			return e
		}
		return plan.Apply(ctx)
	}))
	current := readMembershipContact(t, db).Data.ContactBase
	require.Equal(t, original.UserID, current.UserID)
	require.Equal(t, original.Roles, current.Roles)
	require.Equal(t, original.Status, current.Status)
	require.Equal(t, committed.MembershipGeneration, current.MembershipGeneration)
	require.NotEqual(t, attempted.MembershipGeneration, current.MembershipGeneration)
	eventRecord := nativeAuthorityEvent(t, committed)
	require.NoError(t, db.Get(ctx, eventRecord))
	require.Equal(t, contract4contactus.ContactAuthorityTransitionMetadataRepair, eventRecord.Data().(*contract4contactus.ContactAuthorityEvent).TransitionKind,
		"legacy epoch enrollment is metadata repair, not a native transition")
	eventTime := eventRecord.Data().(*contract4contactus.ContactAuthorityEvent).ObservedAt
	_, _, _, err = UpdateContact(userCtx(ctx, membershipTargetID), dto4contactus.UpdateContactRequest{ContactRequest: request.ContactRequest, Names: &person.NameFields{FirstName: "Profile only"}})
	require.NoError(t, err)
	require.NoError(t, db.Get(ctx, eventRecord))
	require.Equal(t, eventTime, eventRecord.Data().(*contract4contactus.ContactAuthorityEvent).ObservedAt)

	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), request))
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		p, e := dal4contactus.PrepareContactAuthorityEnrollment(ctx, tx, testSpaceID, membershipContactID, membershipTargetID)
		if e != nil {
			return e
		}
		return p.Apply(ctx)
	}))
	require.NoError(t, db.Get(ctx, eventRecord))
	require.Equal(t, eventTime, eventRecord.Data().(*contract4contactus.ContactAuthorityEvent).ObservedAt, "no-op rewrote immutable outbox evidence")
}

type failingAuthorityEventDB struct {
	dal.DB
	event   record.Record
	failure error
}
type failingAuthorityEventTx struct {
	dal.ReadwriteTransaction
	owner *failingAuthorityEventDB
}

func (db *failingAuthorityEventDB) RunReadwriteTransaction(ctx context.Context, work dal.RWTxWorker, options ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return work(ctx, &failingAuthorityEventTx{ReadwriteTransaction: tx, owner: db})
	}, options...)
}
func (tx *failingAuthorityEventTx) Insert(ctx context.Context, r record.Record, options ...dal.InsertOption) error {
	if strings.Contains(r.Key().String(), "/authorityEvents/") {
		tx.owner.event = r
		return tx.owner.failure
	}
	return tx.ReadwriteTransaction.Insert(ctx, r, options...)
}
func TestNativeMembershipAndOutboxRollbackTogether(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)
	failure := errors.New("outbox storage unavailable")
	failing := &failingAuthorityEventDB{DB: db, failure: failure}
	request := membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)
	err := EnsureSpaceMember(userCtx(facade.WithSneatDB(ctx, failing), membershipTargetID), request)
	require.ErrorIs(t, err, failure)
	require.NotNil(t, failing.event)
	unchanged := readMembershipContact(t, db)
	require.Empty(t, unchanged.Data.UserID)
	require.NotContains(t, unchanged.Data.Roles, "member")
	require.Empty(t, unchanged.Data.MembershipGeneration)
	require.True(t, record.IsNotFound(db.Get(ctx, failing.event)), "outbox-only partial record survived failed membership")
	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), request))
	current := readMembershipContact(t, db)
	snapshot := dal4contactus.MemberAuthority{SpaceID: string(testSpaceID), ContactID: membershipContactID, UserID: membershipTargetID, MembershipGeneration: current.Data.MembershipGeneration, BindingGeneration: current.Data.BindingGeneration}
	require.NoError(t, db.Get(ctx, nativeAuthorityEvent(t, snapshot)))
	require.NotEqual(t, failing.event.Data().(*contract4contactus.ContactAuthorityEvent).MembershipGeneration, current.Data.MembershipGeneration, "retry reused uncommitted authority")
}

func TestMalformedCurrentEpochsFailClosed(t *testing.T) {
	for _, epochs := range [][2]string{{"client_forged", ""}, {strings.Repeat("A", 32), strings.Repeat("b", 32)}, {strings.Repeat("a", 32), "bad"}} {
		t.Run(epochs[0]+epochs[1], func(t *testing.T) {
			ctx, db := newMembershipFixture(t, true)
			require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)))
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Update(ctx, readMembershipContact(t, db).Key, []update.Update{update.ByFieldName("membershipGeneration", epochs[0]), update.ByFieldName("bindingGeneration", epochs[1])})
			}))
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				_, err := dal4contactus.ReadCurrentMemberAuthority(ctx, tx, testSpaceID, membershipContactID, membershipTargetID)
				require.Error(t, err)
				_, err = dal4contactus.PrepareContactAuthorityEnrollment(ctx, tx, testSpaceID, membershipContactID, membershipTargetID)
				require.Error(t, err)
				return nil
			}))
			require.Equal(t, epochs[0], readMembershipContact(t, db).Data.MembershipGeneration)
		})
	}
}

func TestRepeatedPublicDeletePreservesAuthorityEvent(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "repeat_delete")
	request := dto4contactus.ContactRequest{ContactID: "repeat_delete"}
	request.SpaceID = testSpaceID
	require.NoError(t, DeleteContact(userCtx(ctx, testUserID), request))
	contact := dal4contactus.NewContactEntry(testSpaceID, "repeat_delete")
	require.NoError(t, db.Get(ctx, contact.Record))
	before := contact.Data.ContactBase
	event, err := eventdal.NewAuthorityEventRecord(contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(testSpaceID), ContactID: contact.ID, UserID: before.UserID, MembershipGeneration: before.MembershipGeneration, BindingGeneration: before.BindingGeneration, Status: "deleted", ObservedAt: time.Now().UTC()})
	require.NoError(t, err)
	require.NoError(t, db.Get(ctx, event))
	require.Equal(t, contract4contactus.ContactAuthorityTransitionNative, event.Data().(*contract4contactus.ContactAuthorityEvent).TransitionKind,
		"bulk delete must classify its captured status change as a native transition")
	at := event.Data().(*contract4contactus.ContactAuthorityEvent).ObservedAt
	require.NoError(t, DeleteContact(userCtx(ctx, testUserID), request))
	require.NoError(t, db.Get(ctx, contact.Record))
	require.Equal(t, before, contact.Data.ContactBase)
	require.NoError(t, db.Get(ctx, event))
	require.Equal(t, at, event.Data().(*contract4contactus.ContactAuthorityEvent).ObservedAt)
}
