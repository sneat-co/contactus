package dal4contactus

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	contractdal "github.com/sneat-co/sneat-ext-contracts/contactus/dal4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

const (
	authoritySpaceID   coretypes.SpaceID = "space_authority"
	authorityUserID                      = "user_authority"
	authorityContactID                   = "contact_authority"
)

// authoritySeed is the complete reciprocal native membership graph: active
// Space, active User, active member Contact and the Contactus space module
// brief. Tests deliberately corrupt exactly one part at a time so every
// reciprocal check in ReadCurrentMemberAuthority is exercised as an observable
// denial instead of a hand-built permission graph.
type authoritySeed struct {
	space   dbo4spaceus.SpaceEntry
	user    dbo4userus.UserEntry
	contact ContactEntry
	module  ContactusSpaceEntry
}

func newAuthoritySeed(t *testing.T, spaceID coretypes.SpaceID, userID, contactID string) *authoritySeed {
	t.Helper()
	now := time.Now()

	space := dbo4spaceus.NewSpaceEntry(spaceID)
	space.Data.Type = coretypes.SpaceTypeGroup
	space.Data.Title = "Authority"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = userID
	space.Data.IncreaseVersion(now, userID)
	space.Data.UserIDs = []string{userID}
	require.NoError(t, space.Data.Validate())

	brief := briefs4contactus.ContactBrief{
		Type:     briefs4contactus.ContactTypePerson,
		Gender:   dbmodels.GenderUnknown,
		AgeGroup: dbmodels.AgeGroupAdult,
		Names:    &person.NameFields{FirstName: "Authority"},
	}
	brief.UserID = userID
	brief.Roles = []string{const4contactus.SpaceMemberRoleMember}

	contact := NewContactEntry(spaceID, contactID)
	contact.Data.ContactBrief = brief
	contact.Data.UserID = userID
	contact.Data.Roles = []string{const4contactus.SpaceMemberRoleMember}
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.CreatedAt = now
	contact.Data.CreatedBy = userID
	contact.Data.IncreaseVersion(now, userID)
	require.NoError(t, contact.Data.Validate())

	module := NewContactusSpaceEntry(spaceID)
	moduleBrief := brief
	module.Data.AddContact(contactID, &moduleBrief)
	module.Data.UserIDs = []string{userID}
	require.NoError(t, module.Data.Validate())

	userData := &dbo4userus.UserDbo{
		ContactBase: briefs4contactus.ContactBase{
			ContactBrief: briefs4contactus.ContactBrief{
				Type:     briefs4contactus.ContactTypePerson,
				Gender:   dbmodels.GenderUnknown,
				AgeGroup: dbmodels.AgeGroupAdult,
				Names:    &person.NameFields{FirstName: "Authority"},
			},
			Status: dbmodels.StatusActive,
		},
		Created: dbmodels.CreatedInfo{
			Client: dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"},
		},
		SpaceIDs: []string{string(spaceID)},
		Spaces: map[string]*dbo4userus.UserSpaceBrief{
			string(spaceID): {
				SpaceBrief: dbo4spaceus.SpaceBrief{
					Type:   coretypes.SpaceTypeGroup,
					Status: dbmodels.StatusActive,
				},
				UserContactID: contactID,
				Roles:         []string{const4contactus.SpaceMemberRoleMember},
			},
		},
	}
	userData.CountryID = with.UnknownCountryID
	user := dbo4userus.NewUserEntryWithDbo(userID, userData)
	require.NoError(t, user.Data.Validate())

	return &authoritySeed{space: space, user: user, contact: contact, module: module}
}

func (s *authoritySeed) insert(t *testing.T, db dal.DB) {
	t.Helper()
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.InsertMulti(ctx, []record.Record{s.space.Record, s.user.Record, s.contact.Record, s.module.Record})
	}))
}

func readAuthority(t *testing.T, db dal.DB, spaceID coretypes.SpaceID, contactID, userID string) (MemberAuthority, error) {
	t.Helper()
	var (
		snapshot MemberAuthority
		readErr  error
	)
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		snapshot, readErr = ReadCurrentMemberAuthority(ctx, tx, spaceID, contactID, userID)
		return nil
	}))
	return snapshot, readErr
}

// unusedReadTx / unusedWriteTx are only passed to calls that must reject the
// identity before touching the transaction.
type unusedReadTx struct{ dal.ReadTransaction }
type unusedWriteTx struct{ dal.ReadwriteTransaction }

type readMultiErrorTx struct {
	dal.ReadTransaction
	err error
}

func (tx readMultiErrorTx) GetMulti(context.Context, []record.Record) error { return tx.err }

// authoritySnapshotTx applies a bounded corruption to the records read inside
// one transaction. It lets a test persist a model-valid membership graph and
// then expose an inconsistent snapshot, which is how corrupt stored data must
// be denied without weakening UserDbo validation in the fixture itself.
type authoritySnapshotTx struct {
	dal.ReadTransaction
	mutate func([]record.Record)
}

func (tx *authoritySnapshotTx) GetMulti(ctx context.Context, records []record.Record) error {
	if err := tx.ReadTransaction.GetMulti(ctx, records); err != nil {
		return err
	}
	if tx.mutate != nil {
		tx.mutate(records)
	}
	return nil
}

func TestReadCurrentMemberAuthority_InvalidIdentity(t *testing.T) {
	validTx := unusedReadTx{}
	for _, tc := range []struct {
		name      string
		tx        dal.ReadTransaction
		spaceID   coretypes.SpaceID
		contactID string
		userID    string
	}{
		{name: "nil_transaction", tx: nil, spaceID: authoritySpaceID, contactID: authorityContactID, userID: authorityUserID},
		{name: "invalid_space", tx: validTx, spaceID: "bad space", contactID: authorityContactID, userID: authorityUserID},
		{name: "invalid_contact", tx: validTx, spaceID: authoritySpaceID, contactID: "bad-contact", userID: authorityUserID},
		{name: "empty_user", tx: validTx, spaceID: authoritySpaceID, contactID: authorityContactID, userID: ""},
		{name: "padded_user", tx: validTx, spaceID: authoritySpaceID, contactID: authorityContactID, userID: " " + authorityUserID},
		{name: "slash_user", tx: validTx, spaceID: authoritySpaceID, contactID: authorityContactID, userID: "user/other"},
		{name: "backslash_user", tx: validTx, spaceID: authoritySpaceID, contactID: authorityContactID, userID: "user\\other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot, err := ReadCurrentMemberAuthority(context.Background(), tc.tx, tc.spaceID, tc.contactID, tc.userID)
			require.Error(t, err)
			require.Contains(t, err.Error(), "invalid native membership identity")
			require.Equal(t, MemberAuthority{}, snapshot)
		})
	}
}

func TestReadCurrentMemberAuthority_GetMultiFailure(t *testing.T) {
	readErr := errors.New("authority read failed")
	snapshot, err := ReadCurrentMemberAuthority(context.Background(), readMultiErrorTx{err: readErr}, authoritySpaceID, authorityContactID, authorityUserID)
	require.ErrorIs(t, err, readErr)
	require.Equal(t, MemberAuthority{}, snapshot)
}

func TestReadCurrentMemberAuthority_ReciprocalSuccessAndMissingEpochs(t *testing.T) {
	t.Run("blank_legacy_epochs_are_metadata_only", func(t *testing.T) {
		db := sneatcoretesting.NewMemoryDB()
		seed := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
		seed.insert(t, db)

		snapshot, err := readAuthority(t, db, authoritySpaceID, authorityContactID, authorityUserID)
		require.NoError(t, err)
		require.Equal(t, string(authoritySpaceID), snapshot.SpaceID)
		require.Equal(t, authorityContactID, snapshot.ContactID)
		require.Equal(t, authorityUserID, snapshot.UserID)
		require.Empty(t, snapshot.MembershipGeneration)
		require.Empty(t, snapshot.BindingGeneration)
		require.True(t, snapshot.NeedsEnrollment)
	})

	t.Run("both_epochs_present_are_not_enrollment", func(t *testing.T) {
		db := sneatcoretesting.NewMemoryDB()
		seed := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
		seed.contact.Data.RotateAuthorityGenerations()
		seed.insert(t, db)

		snapshot, err := readAuthority(t, db, authoritySpaceID, authorityContactID, authorityUserID)
		require.NoError(t, err)
		require.Equal(t, seed.contact.Data.MembershipGeneration, snapshot.MembershipGeneration)
		require.Equal(t, seed.contact.Data.BindingGeneration, snapshot.BindingGeneration)
		require.False(t, snapshot.NeedsEnrollment)
	})
}

func TestReadCurrentMemberAuthority_MismatchesFailClosed(t *testing.T) {
	cases := []struct {
		name string
		// mutate changes the fixture before insert. It must leave a model-valid
		// UserDbo so the denial is produced by ReadCurrentMemberAuthority rather
		// than by seed validation.
		mutate func(*authoritySeed)
		// corruptSnapshot changes records after a valid insert. It is used only
		// for stored shapes UserDbo.Validate() itself cannot represent.
		corruptSnapshot func([]record.Record)
	}{
		{name: "space_not_active", mutate: func(s *authoritySeed) { s.space.Data.Status = dbmodels.StatusArchived }},
		{name: "user_not_active", mutate: func(s *authoritySeed) { s.user.Data.Status = dbmodels.StatusArchived }},
		{name: "user_merged", mutate: func(s *authoritySeed) { s.user.Data.MergedIntoUserID = "other_user" }},
		{name: "contact_not_active", mutate: func(s *authoritySeed) { s.contact.Data.Status = dbmodels.StatusArchived }},
		{name: "contact_bound_to_other_user", mutate: func(s *authoritySeed) { s.contact.Data.UserID = "other_user" }},
		{name: "contact_lacks_member_role", mutate: func(s *authoritySeed) { s.contact.Data.Roles = nil }},
		{name: "space_lacks_user", mutate: func(s *authoritySeed) { s.space.Data.UserIDs = nil }},
		// A user with no spaces is self-consistent and valid, but is not a
		// reciprocal membership of this space.
		{name: "user_lacks_space", mutate: func(s *authoritySeed) {
			s.user.Data.SpaceIDs = nil
			s.user.Data.Spaces = nil
		}},
		// SpaceIDs cannot list the space without a matching Spaces key, so an
		// inconsistent stored user record is exposed through the read snapshot.
		{name: "user_brief_missing", corruptSnapshot: func(records []record.Record) {
			for _, r := range records {
				if user, ok := r.Data().(*dbo4userus.UserDbo); ok {
					delete(user.Spaces, string(authoritySpaceID))
				}
			}
		}},
		{name: "user_brief_other_contact", mutate: func(s *authoritySeed) {
			s.user.Data.Spaces[string(authoritySpaceID)].UserContactID = "other_contact"
		}},
		// A valid non-member role keeps the user record valid while failing the
		// member-role proof.
		{name: "user_brief_lacks_member_role", mutate: func(s *authoritySeed) {
			s.user.Data.Spaces[string(authoritySpaceID)].Roles = []string{const4contactus.SpaceMemberRoleOwner}
		}},
		{name: "module_brief_missing", mutate: func(s *authoritySeed) { s.module.Data.Contacts = nil }},
		{name: "module_brief_other_user", mutate: func(s *authoritySeed) {
			s.module.Data.Contacts[authorityContactID].UserID = "other_user"
		}},
		{name: "module_brief_lacks_member_role", mutate: func(s *authoritySeed) {
			s.module.Data.Contacts[authorityContactID].Roles = nil
		}},
		{name: "module_lacks_user", mutate: func(s *authoritySeed) { s.module.Data.UserIDs = nil }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := sneatcoretesting.NewMemoryDB()
			seed := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
			if tc.mutate != nil {
				tc.mutate(seed)
			}
			seed.insert(t, db)

			var (
				snapshot MemberAuthority
				readErr  error
			)
			require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				snapshot, readErr = ReadCurrentMemberAuthority(ctx, &authoritySnapshotTx{ReadTransaction: tx, mutate: tc.corruptSnapshot}, authoritySpaceID, authorityContactID, authorityUserID)
				return nil
			}))
			require.Error(t, readErr)
			require.Contains(t, readErr.Error(), "current reciprocal membership is unproved")
			require.Equal(t, MemberAuthority{}, snapshot)
		})
	}
}

func TestReadCurrentMemberAuthority_MalformedEpochsFailClosed(t *testing.T) {
	valid := strings.Repeat("a", 32)
	validOther := strings.Repeat("b", 32)
	for _, tc := range []struct {
		name    string
		member  string
		binding string
	}{
		{name: "corrupt_membership_blank_binding", member: "client_forged", binding: ""},
		{name: "blank_membership_corrupt_binding", member: "", binding: "client_forged"},
		{name: "uppercase_epochs", member: strings.Repeat("A", 32), binding: strings.Repeat("B", 32)},
		{name: "valid_membership_corrupt_binding", member: valid, binding: "bad"},
		{name: "corrupt_membership_valid_binding", member: "bad", binding: validOther},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := sneatcoretesting.NewMemoryDB()
			seed := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
			seed.contact.Data.MembershipGeneration = tc.member
			seed.contact.Data.BindingGeneration = tc.binding
			seed.insert(t, db)

			snapshot, err := readAuthority(t, db, authoritySpaceID, authorityContactID, authorityUserID)
			require.Error(t, err)
			require.Contains(t, err.Error(), "invalid current native authority epoch")
			require.Equal(t, MemberAuthority{}, snapshot)

			require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				plan, prepareErr := PrepareContactAuthorityEnrollment(ctx, tx, authoritySpaceID, authorityContactID, authorityUserID)
				require.Error(t, prepareErr)
				require.Nil(t, plan)
				return nil
			}))
		})
	}
}

func TestPrepareContactAuthorityEnrollment_ReadFailure(t *testing.T) {
	plan, err := PrepareContactAuthorityEnrollment(context.Background(), unusedWriteTx{}, authoritySpaceID, "bad-contact", authorityUserID)
	require.Error(t, err)
	require.Nil(t, plan)
}

func TestPreparedContactAuthorityEnrollment_ApplyInvalidEvent(t *testing.T) {
	// A malformed event must be refused before any transaction write.
	plan := &PreparedContactAuthorityEnrollment{
		snapshot: MemberAuthority{SpaceID: string(authoritySpaceID), ContactID: authorityContactID},
		event: contract4contactus.ContactAuthorityEvent{
			V:          1,
			SpaceID:    string(authoritySpaceID),
			ContactID:  authorityContactID,
			Status:     "not-a-status",
			ObservedAt: time.Now().UTC(),
		},
	}
	require.Error(t, plan.Apply(context.Background()))
}

func TestPreparedContactAuthorityEnrollment_AtomicRollbackAndRetry(t *testing.T) {
	ctx := context.Background()
	db := sneatcoretesting.NewMemoryDB()
	seed := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
	seed.insert(t, db)
	original := seed.contact.Data.ContactBase

	rollback := errors.New("product admission failed after metadata/event write")
	var (
		legacy    MemberAuthority
		attempted MemberAuthority
	)
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ordered := &orderedAuthorityTx{ReadwriteTransaction: tx}
		var readErr error
		legacy, readErr = ReadCurrentMemberAuthority(ctx, ordered, authoritySpaceID, authorityContactID, authorityUserID)
		require.NoError(t, readErr)
		require.True(t, legacy.NeedsEnrollment, "the stored authority must still prove legacy enrollment")
		require.Empty(t, legacy.MembershipGeneration)
		require.Empty(t, legacy.BindingGeneration)
		plan, prepareErr := PrepareContactAuthorityEnrollment(ctx, ordered, authoritySpaceID, authorityContactID, authorityUserID)
		require.NoError(t, prepareErr)
		attempted = plan.Snapshot()
		require.False(t, attempted.NeedsEnrollment, "the prepared plan carries the new enrolled tuple")
		require.NoError(t, plan.Apply(ctx))
		return rollback
	})
	require.ErrorIs(t, err, rollback)

	rolledBack := NewContactEntry(authoritySpaceID, authorityContactID)
	require.NoError(t, db.Get(ctx, rolledBack.Record))
	require.Empty(t, rolledBack.Data.MembershipGeneration)
	require.Empty(t, rolledBack.Data.BindingGeneration)
	require.True(t, record.IsNotFound(db.Get(ctx, authorityEventRecord(t, attempted))),
		"rolled-back event escaped its membership transaction")

	var committed MemberAuthority
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ordered := &orderedAuthorityTx{ReadwriteTransaction: tx}
		plan, prepareErr := PrepareContactAuthorityEnrollment(ctx, ordered, authoritySpaceID, authorityContactID, authorityUserID)
		if prepareErr != nil {
			return prepareErr
		}
		committed = plan.Snapshot()
		if err := plan.Apply(ctx); err != nil {
			return err
		}
		return plan.Apply(ctx) // retry is a no-op
	}))

	current := NewContactEntry(authoritySpaceID, authorityContactID)
	require.NoError(t, db.Get(ctx, current.Record))
	require.Equal(t, original.UserID, current.Data.UserID)
	require.Equal(t, original.Roles, current.Data.Roles)
	require.Equal(t, original.Status, current.Data.Status)
	require.Equal(t, committed.MembershipGeneration, current.Data.MembershipGeneration)
	require.Equal(t, committed.BindingGeneration, current.Data.BindingGeneration)
	require.NotEqual(t, attempted.MembershipGeneration, committed.MembershipGeneration)

	storedEvent := authorityEventRecord(t, committed)
	require.NoError(t, db.Get(ctx, storedEvent))
	eventTime := storedEvent.Data().(*contract4contactus.ContactAuthorityEvent).ObservedAt

	// Fully enrolled authority performs no writes and keeps immutable evidence.
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ordered := &orderedAuthorityTx{ReadwriteTransaction: tx}
		plan, prepareErr := PrepareContactAuthorityEnrollment(ctx, ordered, authoritySpaceID, authorityContactID, authorityUserID)
		require.NoError(t, prepareErr)
		require.False(t, plan.Snapshot().NeedsEnrollment)
		if err := plan.Apply(ctx); err != nil {
			return err
		}
		require.Equal(t, 0, ordered.writes, "fully enrolled authority must not write")
		return nil
	}))
	require.NoError(t, db.Get(ctx, storedEvent))
	require.Equal(t, eventTime, storedEvent.Data().(*contract4contactus.ContactAuthorityEvent).ObservedAt,
		"retry rewrote immutable outbox evidence")
}

func TestPreparedContactAuthorityEnrollment_UpdateFailure(t *testing.T) {
	ctx := context.Background()
	db := sneatcoretesting.NewMemoryDB()
	seed := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
	seed.insert(t, db)

	updateErr := errors.New("contact metadata update failed")
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		failing := &authorityFailingTx{ReadwriteTransaction: tx, updateErr: updateErr}
		plan, prepareErr := PrepareContactAuthorityEnrollment(ctx, failing, authoritySpaceID, authorityContactID, authorityUserID)
		require.NoError(t, prepareErr)
		return plan.Apply(ctx)
	})
	require.ErrorIs(t, err, updateErr)
}

func TestPreparedContactAuthorityEnrollment_InsertFailure(t *testing.T) {
	ctx := context.Background()
	db := sneatcoretesting.NewMemoryDB()
	seed := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
	seed.insert(t, db)

	insertErr := errors.New("authority event insert failed")
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		failing := &authorityFailingTx{ReadwriteTransaction: tx, insertEventErr: insertErr}
		plan, prepareErr := PrepareContactAuthorityEnrollment(ctx, failing, authoritySpaceID, authorityContactID, authorityUserID)
		require.NoError(t, prepareErr)
		return plan.Apply(ctx)
	})
	require.ErrorIs(t, err, insertErr)

	// The metadata update from the same failed transaction must roll back.
	current := NewContactEntry(authoritySpaceID, authorityContactID)
	require.NoError(t, db.Get(ctx, current.Record))
	require.Empty(t, current.Data.MembershipGeneration)
}

func TestInsertContactAuthorityEvent_ValidAndInvalid(t *testing.T) {
	ctx := context.Background()
	db := sneatcoretesting.NewMemoryDB()
	seedTestSpace(t, db, authoritySpaceID, authorityUserID)
	at := time.Now().UTC()
	base := briefs4contactus.ContactBase{
		ContactBrief: briefs4contactus.ContactBrief{
			Type:     briefs4contactus.ContactTypePerson,
			Gender:   dbmodels.GenderUnknown,
			AgeGroup: dbmodels.AgeGroupAdult,
			Names:    &person.NameFields{FirstName: "Event"},
			Roles:    []string{const4contactus.SpaceMemberRoleMember},
		},
		Status: dbmodels.StatusActive,
	}
	base.UserID = authorityUserID
	base.RotateAuthorityGenerations()

	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return InsertContactAuthorityEvent(ctx, tx, authoritySpaceID, authorityContactID, base, at)
	}))

	stored := authorityEventRecordFromBase(t, authoritySpaceID, authorityContactID, base, at.Add(time.Hour))
	require.NoError(t, db.Get(ctx, stored), "event identity must be stable across retries")

	require.Error(t, InsertContactAuthorityEvent(ctx, unusedWriteTx{}, authoritySpaceID, "bad-contact", base, at))
	require.Error(t, InsertContactAuthorityEvent(ctx, unusedWriteTx{}, authoritySpaceID, authorityContactID, briefs4contactus.ContactBase{}, at))

	insertErr := errors.New("authority event insert failed")
	failing := &authorityFailingTx{ReadwriteTransaction: unusedWriteTx{}, insertEventErr: insertErr}
	require.ErrorIs(t, InsertContactAuthorityEvent(ctx, failing, authoritySpaceID, authorityContactID, base, at), insertErr)
}

func authorityEventRecord(t *testing.T, snapshot MemberAuthority) record.Record {
	t.Helper()
	event := contract4contactus.ContactAuthorityEvent{
		V:                    1,
		SpaceID:              snapshot.SpaceID,
		ContactID:            snapshot.ContactID,
		UserID:               snapshot.UserID,
		MembershipGeneration: snapshot.MembershipGeneration,
		BindingGeneration:    snapshot.BindingGeneration,
		Status:               string(dbmodels.StatusActive),
		Member:               true,
		ObservedAt:           time.Now().UTC(),
	}
	r, err := contractdal.NewAuthorityEventRecord(event)
	require.NoError(t, err)
	return r
}

func authorityEventRecordFromBase(t *testing.T, spaceID coretypes.SpaceID, contactID string, base briefs4contactus.ContactBase, at time.Time) record.Record {
	t.Helper()
	event := contract4contactus.ContactAuthorityEvent{
		V:                    1,
		SpaceID:              string(spaceID),
		ContactID:            contactID,
		UserID:               base.UserID,
		MembershipGeneration: base.MembershipGeneration,
		BindingGeneration:    base.BindingGeneration,
		Status:               string(base.Status),
		Member:               slices.Contains(base.Roles, const4contactus.SpaceMemberRoleMember),
		ObservedAt:           at.UTC(),
	}
	r, err := contractdal.NewAuthorityEventRecord(event)
	require.NoError(t, err)
	return r
}

// orderedAuthorityTx enforces the Firestore rule that a transaction may not
// read after it has written, and counts writes so no-op enrollment is
// observable.
type orderedAuthorityTx struct {
	dal.ReadwriteTransaction
	wrote  bool
	writes int
}

func (tx *orderedAuthorityTx) Get(ctx context.Context, r record.Record) error {
	if tx.wrote {
		return errors.New("Firestore forbids reads after writes")
	}
	return tx.ReadwriteTransaction.Get(ctx, r)
}

func (tx *orderedAuthorityTx) GetMulti(ctx context.Context, records []record.Record) error {
	if tx.wrote {
		return errors.New("Firestore forbids reads after writes")
	}
	return tx.ReadwriteTransaction.GetMulti(ctx, records)
}

func (tx *orderedAuthorityTx) Update(ctx context.Context, key *record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	tx.wrote = true
	tx.writes++
	return tx.ReadwriteTransaction.Update(ctx, key, updates, preconditions...)
}

func (tx *orderedAuthorityTx) Insert(ctx context.Context, r record.Record, options ...dal.InsertOption) error {
	tx.wrote = true
	tx.writes++
	return tx.ReadwriteTransaction.Insert(ctx, r, options...)
}

type authorityFailingTx struct {
	dal.ReadwriteTransaction
	updateErr      error
	insertEventErr error
}

func (tx *authorityFailingTx) Update(ctx context.Context, key *record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	if tx.updateErr != nil {
		return tx.updateErr
	}
	return tx.ReadwriteTransaction.Update(ctx, key, updates, preconditions...)
}

func (tx *authorityFailingTx) Insert(ctx context.Context, r record.Record, options ...dal.InsertOption) error {
	if tx.insertEventErr != nil && strings.Contains(r.Key().String(), "/authorityEvents/") {
		return tx.insertEventErr
	}
	return tx.ReadwriteTransaction.Insert(ctx, r, options...)
}

// authorityEventFailDB fails only immutable authority-event inserts, so the
// native mutation's rollback can be observed on the real in-memory DB.
type authorityEventFailDB struct {
	dal.DB
	failure error
	event   record.Record
}

type authorityEventFailTx struct {
	dal.ReadwriteTransaction
	owner *authorityEventFailDB
}

func (db *authorityEventFailDB) RunReadwriteTransaction(ctx context.Context, work dal.RWTxWorker, options ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return work(ctx, &authorityEventFailTx{ReadwriteTransaction: tx, owner: db})
	}, options...)
}

func (tx *authorityEventFailTx) Insert(ctx context.Context, r record.Record, options ...dal.InsertOption) error {
	if strings.Contains(r.Key().String(), "/authorityEvents/") {
		tx.owner.event = r
		return tx.owner.failure
	}
	return tx.ReadwriteTransaction.Insert(ctx, r, options...)
}
