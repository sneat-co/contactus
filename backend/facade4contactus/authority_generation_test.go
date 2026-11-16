package facade4contactus

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/strongo/strongoapp/person"
	"testing"

	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/stretchr/testify/require"
)

func TestNativeMembershipEpochsArchiveAndRejoin(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)
	require.Empty(t, readMembershipContact(t, db).Data.MembershipGeneration)
	request := membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)
	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), request))
	first := readMembershipContact(t, db).Data.ContactBase
	require.Len(t, first.MembershipGeneration, 32)
	require.Len(t, first.BindingGeneration, 32)
	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), request))
	noop := readMembershipContact(t, db).Data.ContactBase
	require.Equal(t, first.MembershipGeneration, noop.MembershipGeneration, "no-op ensure must not re-enroll")
	require.Equal(t, first.BindingGeneration, noop.BindingGeneration)
	forgedBinding := membershipRequest(dto4contactus.SpaceMembershipByManager, membershipManagerID)
	require.Error(t, EnsureSpaceMember(userCtx(ctx, membershipManagerID), forgedBinding))
	require.Equal(t, first.BindingGeneration, readMembershipContact(t, db).Data.BindingGeneration, "refused rebind must not advance authority")
	require.NoError(t, ArchiveContact(userCtx(ctx, membershipManagerID), dto4contactus.ContactRequest{SpaceRequest: request.SpaceRequest, ContactID: membershipContactID}))
	archived := readMembershipContact(t, db).Data.ContactBase
	require.NotEqual(t, first.MembershipGeneration, archived.MembershipGeneration)
	require.NotEqual(t, first.BindingGeneration, archived.BindingGeneration)
	// archive_contact archives the contact as set_contacts_status archived
	// does, and ensure_space_member admits only onto an active contact: the
	// contact is reactivated before the user rejoins.
	require.Error(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), request), "no rejoin onto an archived contact")
	require.NoError(t, SetContactsStatus(userCtx(ctx, membershipManagerID), dto4contactus.SetContactsStatusRequest{
		ContactsRequest: dto4contactus.ContactsRequest{SpaceRequest: request.SpaceRequest, ContactIDs: []string{membershipContactID}}, Status: "active"}))
	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), request))
	rejoined := readMembershipContact(t, db).Data.ContactBase
	require.NotEqual(t, archived.MembershipGeneration, rejoined.MembershipGeneration)
	require.NotEqual(t, first.MembershipGeneration, rejoined.MembershipGeneration, "leave/rejoin must not restore an old admission epoch")
	require.NoError(t, RemoveSpaceMember(userCtx(ctx, membershipManagerID), dto4contactus.ContactRequest{SpaceRequest: request.SpaceRequest, ContactID: membershipContactID}))
	removed := readMembershipContact(t, db).Data.ContactBase
	require.NotEqual(t, rejoined.MembershipGeneration, removed.MembershipGeneration)
	require.NotEqual(t, rejoined.BindingGeneration, removed.BindingGeneration)
}

func TestNativeStatusRestoreAndDeleteRotateEpochs(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)
	request := membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)
	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), request))
	first := readMembershipContact(t, db).Data.ContactBase
	statusRequest := dto4contactus.SetContactsStatusRequest{ContactsRequest: dto4contactus.ContactsRequest{SpaceRequest: request.SpaceRequest, ContactIDs: []string{membershipContactID}}, Status: "archived"}
	require.NoError(t, SetContactsStatus(userCtx(ctx, membershipManagerID), statusRequest))
	archived := readMembershipContact(t, db).Data.ContactBase
	require.NotEqual(t, first.MembershipGeneration, archived.MembershipGeneration)
	statusRequest.Status = "active"
	require.NoError(t, SetContactsStatus(userCtx(ctx, membershipManagerID), statusRequest))
	restored := readMembershipContact(t, db).Data.ContactBase
	require.NotEqual(t, archived.MembershipGeneration, restored.MembershipGeneration)
	require.NotEqual(t, first.BindingGeneration, restored.BindingGeneration)
	require.NoError(t, DeleteContact(userCtx(ctx, membershipManagerID), request.ContactRequest))
	deleted := readMembershipContact(t, db).Data.ContactBase
	require.Equal(t, "deleted", string(deleted.Status))
	require.NotEqual(t, restored.MembershipGeneration, deleted.MembershipGeneration)
	require.NotEqual(t, restored.BindingGeneration, deleted.BindingGeneration)
}

type authorityWriteDB struct {
	dal.DB
	t          *testing.T
	contactKey string
	writes     int
}
type authorityWriteTx struct {
	dal.ReadwriteTransaction
	db *authorityWriteDB
}

func (d *authorityWriteDB) RunReadwriteTransaction(ctx context.Context, work dal.RWTxWorker, options ...dal.TransactionOption) error {
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return work(ctx, &authorityWriteTx{ReadwriteTransaction: tx, db: d})
	}, options...)
}
func (tx *authorityWriteTx) Update(ctx context.Context, key *record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	if key.String() == tx.db.contactKey {
		tx.db.writes++
		require.NoError(tx.db.t, fieldPathPrefixConflict(updates), "contact update must be a legal single Firestore field batch")
	}
	return tx.ReadwriteTransaction.Update(ctx, key, updates, preconditions...)
}
func TestPublicUpdateContactPreservesEpochsAndWritesOnce(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)
	request := membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)
	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), request))
	before := readMembershipContact(t, db).Data.ContactBase
	observed := &authorityWriteDB{DB: db, t: t, contactKey: readMembershipContact(t, db).Key.String()}
	ctx = facade.WithSneatDB(ctx, observed)
	_, _, _, err := UpdateContact(userCtx(ctx, membershipTargetID), dto4contactus.UpdateContactRequest{ContactRequest: request.ContactRequest, Names: &person.NameFields{FirstName: "Edited profile"}})
	require.NoError(t, err)
	require.Equal(t, 1, observed.writes)
	after := readMembershipContact(t, db).Data.ContactBase
	require.Equal(t, before.MembershipGeneration, after.MembershipGeneration)
	require.Equal(t, before.BindingGeneration, after.BindingGeneration)
	// A non-membership role is not a leave/rejoin event either.
	observed.writes = 0
	_, _, _, err = UpdateContact(userCtx(ctx, membershipManagerID), dto4contactus.UpdateContactRequest{ContactRequest: request.ContactRequest, Roles: &dto4contactus.SetRolesRequest{Add: []string{"contributor"}}})
	require.NoError(t, err)
	require.Equal(t, 1, observed.writes)
	after = readMembershipContact(t, db).Data.ContactBase
	require.Equal(t, before.MembershipGeneration, after.MembershipGeneration)
	require.Equal(t, before.BindingGeneration, after.BindingGeneration)
	// archive_contact (now set_contacts_status archived for one contact)
	// rotates the epochs and writes the contact once.
	observed.writes = 0
	require.NoError(t, ArchiveContact(userCtx(ctx, membershipManagerID), request.ContactRequest))
	require.Equal(t, 1, observed.writes)
	archived := readMembershipContact(t, db).Data.ContactBase
	require.NotEqual(t, after.MembershipGeneration, archived.MembershipGeneration)
	require.NotEqual(t, after.BindingGeneration, archived.BindingGeneration)
}

func TestLegacyProfileEditDoesNotEnrollAuthority(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)
	request := membershipRequest(dto4contactus.SpaceMembershipByManager, "")
	_, _, _, err := UpdateContact(userCtx(ctx, membershipManagerID), dto4contactus.UpdateContactRequest{ContactRequest: request.ContactRequest, Names: &person.NameFields{FirstName: "Profile only"}})
	require.NoError(t, err)
	contact := readMembershipContact(t, db)
	require.Empty(t, contact.Data.MembershipGeneration)
	require.Empty(t, contact.Data.BindingGeneration)
}
