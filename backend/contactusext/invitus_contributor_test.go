package contactusext

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

const (
	invitusUserID                    = "invitususer"
	invitusSpaceID coretypes.SpaceID = "invitusspace"
)

// newInvitusFixture seeds an active family space plus a contactus space-module
// record holding one contact "A", then writes an extension-owned field into
// contact A's brief BY RAW FIELD PATH.
//
// That last write is the whole point of the fixture: contacts.A.ext is
// invisible to dbo4contactus.ContactusSpaceDbo, so it survives only as long as
// nothing rewrites the whole contacts.A value from the decoded (lossy) struct.
func newInvitusFixture(t *testing.T, briefA *briefs4contactus.ContactBrief) (facade.ContextWithUser, dal.DB, *record.Key) {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()
	now := time.Now()

	space := dbo4spaceus.NewSpaceEntry(invitusSpaceID)
	space.Data.Type = coretypes.SpaceTypeFamily
	space.Data.Title = "Invitus test space"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = invitusUserID
	space.Data.IncreaseVersion(now, invitusUserID)
	space.Data.UserIDs = []string{invitusUserID}
	require.NoError(t, space.Data.Validate())

	module := dal4contactus.NewContactusSpaceEntry(invitusSpaceID)
	module.Data.AddContact("A", briefA)
	require.NoError(t, module.Data.Validate())

	require.NoError(t, db.RunReadwriteTransaction(context.Background(),
		func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.InsertMulti(ctx, []record.Record{space.Record, module.Record})
		}))

	moduleKey := dal4contactus.NewContactusSpaceKey(invitusSpaceID)
	require.NoError(t, db.RunReadwriteTransaction(context.Background(),
		func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, moduleKey, []update.Update{
				update.ByFieldPath([]string{"contacts", "A", "ext", "someExtensionModule"}, map[string]any{"flag": true}),
			})
		}))

	ctx := facade.NewContextWithUserID(facade.WithSneatDB(context.Background(), db), invitusUserID)
	return ctx, db, moduleKey
}

func newInvitusTestBrief(firstName string) *briefs4contactus.ContactBrief {
	return &briefs4contactus.ContactBrief{
		Type:     briefs4contactus.ContactTypePerson,
		Gender:   dbmodels.GenderTypeOther,
		AgeGroup: dbmodels.AgeGroupUnknown,
		Names:    &person.NameFields{FirstName: firstName},
	}
}

// readRawContacts reads the contactus space-module record as an untyped map, so
// fields an extension wrote by raw field path (and therefore absent from
// dbo4contactus.ContactusSpaceDbo) are visible to assertions.
func readRawContacts(t *testing.T, db dal.DB, moduleKey *record.Key) map[string]any {
	t.Helper()
	var raw map[string]any
	require.NoError(t, db.Get(context.Background(), record.NewRecordWithData(moduleKey, &raw)))
	contactsRaw, ok := raw["contacts"].(map[string]any)
	require.True(t, ok, "raw module record has no usable \"contacts\" map: %#v", raw["contacts"])
	return contactsRaw
}

// queuedSpaceModuleUpdates reaches into the concrete session to read what the
// worker queued. The batch is what dal4spaceus.applySpaceModuleUpdates flushes
// as ONE tx.Update, so it is the exact list the Firestore client would
// validate.
func queuedSpaceModuleUpdates(t *testing.T, session facade4invitus.SpaceContactsSession) []update.Update {
	t.Helper()
	s, ok := session.(*spaceContactsSession)
	require.True(t, ok, "unexpected session type %T", session)
	return s.params.SpaceModuleUpdates
}

// TestInvitusSpaceContactsSession_AddContact_ExistingContactLeavesLeafUpdatesToCaller
// is the regression test for the production-breaking shape of
// spaceContactsSession.AddContact: it drives the EXACT sequence the only
// production caller performs.
//
// That caller is facade4invitus's updateContactusSpaceRecord (reached from
// ClaimPersonalInvite, i.e. the mainline "join a space" flow). For the contact
// the invite points at -- which is ALREADY in the brief map -- it does, in one
// transaction:
//
//	session.AddSpaceModuleUserID(uid)
//	session.AddContact(contactID, m)
//	session.AppendSpaceModuleUpdates(session.AddSpaceModuleUserID(uid)...)
//	session.AppendSpaceModuleUpdates(update.ByFieldPath({"contacts", contactID, "userID"}, uid))
//	if m.AddRole(role) { session.AppendSpaceModuleUpdates(update.ByFieldPath({"contacts", contactID, "roles"}, m.Roles)) }
//
// When AddContact queued the whole contacts.<id> value unconditionally, that
// batch held both contacts.<id> and its own children. Overlapping paths in one
// update are illegal: the in-memory DB fails with `field path segment "A" is
// not a map (got *briefs4contactus.ContactBrief)`, and the Firestore client
// rejects the batch client-side, before any RPC, with `field path [contacts A]
// cannot be used in the same update as [contacts A userID]`. Every personal
// invite claim would have failed in production.
//
// The fix leaves the leaf updates to the caller for a contact that is already
// present, so this test asserts three things at once: the transaction
// succeeds, the queued batch is a legal single Firestore update, and the
// caller's leaf writes land without destroying the extension-owned
// contacts.A.ext the whole-value write would have replaced.
func TestInvitusSpaceContactsSession_AddContact_ExistingContactLeavesLeafUpdatesToCaller(t *testing.T) {
	const claimedUserID = "claimeduid"

	ctx, db, moduleKey := newInvitusFixture(t, newInvitusTestBrief("Invitee"))

	var queued []update.Update
	worker := func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, session facade4invitus.SpaceContactsSession) error {
		if err := session.GetRecords(ctx, tx); err != nil {
			return err
		}
		// Verbatim shape of facade4invitus.updateContactusSpaceRecord.
		for contactID, m := range session.Contacts() {
			if contactID != "A" {
				continue
			}
			m.UserID = claimedUserID
			session.AddSpaceModuleUserID(claimedUserID)
			session.AddContact(contactID, m)
			session.AppendSpaceModuleUpdates(session.AddSpaceModuleUserID(claimedUserID)...)
			session.AppendSpaceModuleUpdates(
				update.ByFieldPath([]string{"contacts", contactID, "userID"}, claimedUserID))
			if m.AddRole(const4contactus.SpaceMemberRoleMember) {
				session.AppendSpaceModuleUpdates(
					update.ByFieldPath([]string{"contacts", contactID, "roles"}, m.Roles))
			}
			break
		}
		queued = queuedSpaceModuleUpdates(t, session)
		return nil
	}

	err := invitusContactusAccess{}.RunSpaceContactsTx(ctx, dto4spaceus.SpaceRequest{SpaceID: invitusSpaceID}, worker)

	// PRIMARY assertion: the structural one, on the final batch at the choke
	// point. It is checked FIRST and independently of whether the in-memory DB
	// happened to accept the write, because the in-memory DB is order-permissive
	// where Firestore is not -- see fieldPathPrefixConflict.
	requireNoFieldPathPrefixConflicts(t, queued)

	// SECONDARY: the behaviour that structure buys.
	require.NoError(t, err, "the claim-shaped RunSpaceContactsTx must succeed")

	contactsRaw := readRawContacts(t, db, moduleKey)
	aRaw, ok := contactsRaw["A"].(map[string]any)
	require.True(t, ok, "contacts[\"A\"] is missing or not an object: %#v", contactsRaw["A"])

	_, ok = aRaw["ext"]
	require.True(t, ok,
		"contact A's extension-owned brief field (contacts.A.ext) was erased by a claim-shaped AddContact; contacts.A = %#v", aRaw)
	require.Equal(t, claimedUserID, aRaw["userID"],
		"the caller's contacts.A.userID leaf write did not land; contacts.A = %#v", aRaw)
	require.Contains(t, aRaw["roles"], const4contactus.SpaceMemberRoleMember,
		"the caller's contacts.A.roles leaf write did not land; contacts.A = %#v", aRaw)
}

// TestInvitusSpaceContactsSession_AddContact_NewContactIsPersisted covers the
// other half of the guard: a contact the brief map does NOT have yet must
// still be written.
//
// Nothing else in the invitus flow queues a new contact's brief, and
// facade4invitus.SpaceContactsSession.AddContact is void (its signature is
// fixed by sneat-core-modules, outside this repo), so the update.Update that
// dbo4contactus's Data.AddContact returns cannot be handed back to the caller
// -- it has to be queued by the adapter. Before that was done, the write was
// silently dropped: Data.AddContact mutates the in-memory map without marking
// the record changed, so dal4spaceus.applySpaceModuleUpdates took its "nothing
// queued, nothing changed" no-op branch and the new brief never reached the DB.
//
// The write queued for a NEW contact is scoped to contacts.<id>, so it also
// must not disturb an unrelated contact's extension-owned brief field, and it
// must not conflict with anything else in the batch.
func TestInvitusSpaceContactsSession_AddContact_NewContactIsPersisted(t *testing.T) {
	ctx, db, moduleKey := newInvitusFixture(t, newInvitusTestBrief("Sibling"))

	briefB := newInvitusTestBrief("New")
	var queued []update.Update
	worker := func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, session facade4invitus.SpaceContactsSession) error {
		if err := session.GetRecords(ctx, tx); err != nil {
			return err
		}
		session.AddContact("B", briefB)
		queued = queuedSpaceModuleUpdates(t, session)
		return nil
	}
	err := invitusContactusAccess{}.RunSpaceContactsTx(ctx, dto4spaceus.SpaceRequest{SpaceID: invitusSpaceID}, worker)
	requireNoFieldPathPrefixConflicts(t, queued)
	require.NoError(t, err, "RunSpaceContactsTx/AddContact must succeed")

	contactsRaw := readRawContacts(t, db, moduleKey)

	aRaw, ok := contactsRaw["A"].(map[string]any)
	require.True(t, ok, "contacts[\"A\"] is missing or not an object: %#v", contactsRaw["A"])
	_, ok = aRaw["ext"]
	require.True(t, ok,
		"contact A's extension-owned brief field (contacts.A.ext) was erased by adding contact B; contacts.A = %#v", aRaw)

	_, ok = contactsRaw["B"]
	require.True(t, ok, "new contact B's own brief is missing from the space module record: %#v", contactsRaw)
}

func TestMemberContact_Methods(t *testing.T) {
	entry := dal4contactus.NewContactEntry("space1", "contact1")
	entry.Data.Emails = map[string]*with.CommunicationChannelProps{"test@example.com": {}}
	entry.Data.Phones = map[string]*with.CommunicationChannelProps{"+1234567890": {}}
	m := memberContact{entry: entry}
	require.Equal(t, "contact1", m.ID())
	require.Equal(t, entry.Key, m.Key())
	require.Equal(t, entry.Record, m.Record())
	require.Equal(t, &entry.Data.ContactBase, m.ContactBase())
	require.Equal(t, entry.Data.Emails, m.Emails())
	require.Equal(t, entry.Data.Phones, m.Phones())
}

func TestSpaceContactsSession_Methods(t *testing.T) {
	briefA := newInvitusTestBrief("SessionTester")
	ctx, db, _ := newInvitusFixture(t, briefA)

	contactA := dal4contactus.NewContactEntry(invitusSpaceID, "A")
	contactA.Data.ContactBrief = *briefA
	contactA.Data.Status = dbmodels.StatusActive
	contactA.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contactA.Data.CreatedAt = time.Now()
	contactA.Data.CreatedBy = invitusUserID
	contactA.Data.IncreaseVersion(time.Now(), invitusUserID)
	require.NoError(t, contactA.Data.Validate())
	contactB := dal4contactus.NewContactEntry(invitusSpaceID, "B")
	*contactB.Data = *contactA.Data
	contactB.Data.UserID = "bound_user"
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.InsertMulti(ctx, []record.Record{contactA.Record, contactB.Record})
	}))

	access := invitusContactusAccess{}
	err := access.RunSpaceContactsTx(ctx, dto4spaceus.SpaceRequest{SpaceID: invitusSpaceID}, func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, session facade4invitus.SpaceContactsSession) error {
		require.NoError(t, session.GetRecords(ctx, tx))
		require.NotNil(t, session.Space())
		require.Equal(t, invitusSpaceID, session.Space().ID)

		session.AddSpaceModuleUserID(invitusUserID)
		id, brief := session.GetContactBriefByUserID(invitusUserID)
		_ = id
		_ = brief

		require.ElementsMatch(t, []string{invitusUserID}, session.SpaceModuleUserIDs())
		require.True(t, session.SpaceModuleRecordExists())
		require.NotNil(t, session.SpaceModuleKey())
		require.NoError(t, session.SpaceModuleRecordError())

		session.AppendSpaceUpdates(update.ByFieldName("title", "Updated title"))

		newMember := session.NewMemberContact("contact_new")
		require.Equal(t, "contact_new", newMember.ID())

		loaded, err := session.LoadMemberContact(ctx, tx, "A")
		require.NoError(t, err)
		require.Equal(t, "A", loaded.ID())

		_, err = session.LoadMemberContact(ctx, tx, "non_existent")
		require.Error(t, err)

		// B's document is bound to a user: loadable only while its brief
		// names the same user.
		_, err = session.LoadMemberContact(ctx, tx, "B")
		require.ErrorIs(t, err, facade.ErrForbidden, "no brief")
		session.Contacts()["B"] = &briefs4contactus.ContactBrief{UserID: "another_user"}
		_, err = session.LoadMemberContact(ctx, tx, "B")
		require.ErrorIs(t, err, facade.ErrForbidden, "the brief names someone else")
		session.Contacts()["B"].UserID = "bound_user"
		loaded, err = session.LoadMemberContact(ctx, tx, "B")
		require.NoError(t, err)
		require.Equal(t, "B", loaded.ID())

		return nil
	})
	require.NoError(t, err)
}

func TestInvitusContactusAccess_RunReadonlySpaceContactsTx(t *testing.T) {
	briefA := newInvitusTestBrief("ReadOnlyTester")
	ctx, _, _ := newInvitusFixture(t, briefA)

	access := invitusContactusAccess{}
	userCtx := facade.NewUserContext(invitusUserID)
	err := access.RunReadonlySpaceContactsTx(ctx, userCtx, dto4spaceus.SpaceRequest{SpaceID: invitusSpaceID}, func(ctx context.Context, tx dal.ReadTransaction, session facade4invitus.SpaceContactsSession) error {
		require.NotNil(t, session)
		require.Equal(t, invitusSpaceID, session.Space().ID)
		return nil
	})
	require.NoError(t, err)
}

func TestInvitusContactusAccess_RunContactTx(t *testing.T) {
	briefA := newInvitusTestBrief("ContactTxTester")
	ctx, db, _ := newInvitusFixture(t, briefA)

	contactA := dal4contactus.NewContactEntry(invitusSpaceID, "A")
	contactA.Data.ContactBrief = *briefA
	contactA.Data.Status = dbmodels.StatusActive
	contactA.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contactA.Data.CreatedAt = time.Now()
	contactA.Data.CreatedBy = invitusUserID
	contactA.Data.IncreaseVersion(time.Now(), invitusUserID)
	require.NoError(t, contactA.Data.Validate())
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, contactA.Record)
	}))

	access := invitusContactusAccess{}
	req := facade4invitus.ContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: invitusSpaceID},
		ContactID:    "A",
	}
	err := access.RunContactTx(ctx, req, func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, session facade4invitus.ContactSession) error {
		require.NotNil(t, session.Contact())
		require.Equal(t, "A", session.Contact().ID())

		inviteID := "invite123"
		channel := dbo4invitus.InviteChannel("email")
		session.AppendContactAddInviteBrief(inviteID, invitusUserID, channel, time.Now())

		_ = session.GetContactInviteBriefByChannelAndInviterUserID(channel, invitusUserID)
		session.AppendContactDeleteInviteBrief(inviteID)
		return nil
	})
	require.NoError(t, err)
}

func TestInvitusContactusAccess_GetSpaceMemberContactBrief(t *testing.T) {
	briefA := newInvitusTestBrief("BriefGetter")
	_, db, _ := newInvitusFixture(t, briefA)

	contactA := dal4contactus.NewContactEntry(invitusSpaceID, "A")
	contactA.Data.ContactBrief = *briefA
	contactA.Data.Status = dbmodels.StatusActive
	contactA.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contactA.Data.CreatedAt = time.Now()
	contactA.Data.CreatedBy = invitusUserID
	contactA.Data.IncreaseVersion(time.Now(), invitusUserID)
	require.NoError(t, contactA.Data.Validate())
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, contactA.Record)
	}))

	access := invitusContactusAccess{}
	brief, err := access.GetSpaceMemberContactBrief(context.Background(), db, invitusSpaceID, "A")
	require.NoError(t, err)
	require.NotNil(t, brief)
	require.Equal(t, "BriefGetter", brief.Names.FirstName)

	_, err = access.GetSpaceMemberContactBrief(context.Background(), db, invitusSpaceID, "missing")
	require.Error(t, err)
}
