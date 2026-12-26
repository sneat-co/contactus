package dal4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

func TestUserSpaceContacts_Note(t *testing.T) {
	const spaceID coretypes.SpaceID = "space_note"
	user := &dbo4userus.UserDbo{Spaces: map[string]*dbo4userus.UserSpaceBrief{string(spaceID): {UserContactID: "c1"}}}
	evidence := UserSpaceContacts{}
	evidence.Note(spaceID, "u1", user)
	evidence.Note("space_other", "u2", user)
	require.Equal(t, UserSpaceContacts{"u1": "c1", "u2": ""}, evidence)
}

func TestMembershipHolders(t *testing.T) {
	memberDoc := func(userID string, status dbmodels.Status) briefs4contactus.ContactBase {
		doc := briefs4contactus.ContactBase{Status: status}
		doc.UserID = userID
		doc.Roles = []string{const4contactus.SpaceMemberRoleMember}
		return doc
	}
	active := dbmodels.StatusActive
	for name, tc := range map[string]struct {
		doc   briefs4contactus.ContactBase
		brief *briefs4contactus.ContactBrief
		want  []string
	}{
		"nothing bound":             {},
		"active member document":    {doc: memberDoc("u1", active), want: []string{"u1"}},
		"archived member document":  {doc: memberDoc("u1", dbmodels.StatusArchived)},
		"member brief":              {brief: memberBrief("u2", true), want: []string{"u2"}},
		"brief without the role":    {brief: memberBrief("u2", false)},
		"both name the same user":   {doc: memberDoc("u1", active), brief: memberBrief("u1", true), want: []string{"u1"}},
		"they name different users": {doc: memberDoc("u1", active), brief: memberBrief("u2", true), want: []string{"u1", "u2"}},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.want, MembershipHolders(tc.doc, tc.brief))
		})
	}
}

type failingGetMultiTx struct {
	dal.ReadwriteTransaction
}

func (failingGetMultiTx) GetMulti(context.Context, []record.Record) error {
	return errors.New("get multi failed")
}

func TestReadUserSpaceContacts(t *testing.T) {
	const spaceID coretypes.SpaceID = "space_evidence"
	db := sneatcoretesting.NewMemoryDB()
	seed := newAuthoritySeed(t, spaceID, "user_evidence", "contact_evidence")
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, seed.user.Record)
	}))

	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		evidence, err := ReadUserSpaceContacts(ctx, tx, spaceID)
		require.NoError(t, err)
		require.Empty(t, evidence, "no users")

		evidence, err = ReadUserSpaceContacts(ctx, tx, spaceID, "", "")
		require.NoError(t, err)
		require.Empty(t, evidence, "blank users are skipped")

		evidence, err = ReadUserSpaceContacts(ctx, tx, spaceID, "user_evidence", "", "user_missing", "user_evidence")
		require.NoError(t, err)
		require.Equal(t, UserSpaceContacts{"user_evidence": "contact_evidence"}, evidence, "a missing user record is no evidence")

		_, err = ReadUserSpaceContacts(ctx, failingGetMultiTx{ReadwriteTransaction: tx}, spaceID, "user_evidence")
		require.ErrorContains(t, err, "get multi failed")
		return nil
	}))
}

func TestContactWorkerParams_MembershipEvidence(t *testing.T) {
	const spaceID coretypes.SpaceID = "space_worker_evidence"
	db := sneatcoretesting.NewMemoryDB()
	seed := newAuthoritySeed(t, spaceID, "user_worker_evidence", "contact_worker_evidence")
	seed.insert(t, db)

	newParams := func() *ContactWorkerParams {
		return NewContactWorkerParams(NewContactusSpaceWorkerParams(facade.NewUserContext("user_worker_evidence"), spaceID), "contact_worker_evidence")
	}
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		params := newParams()
		require.NoError(t, params.GetRecords(ctx, tx))
		require.NoError(t, params.ReadMembershipEvidence(ctx, tx))
		require.Equal(t, UserSpaceContacts{"user_worker_evidence": "contact_worker_evidence"}, params.userContacts)

		params = newParams()
		params.NoteUserRecord("user_worker_evidence", seed.user.Data)
		params.NoteUserRecord("user_other", &dbo4userus.UserDbo{})
		require.Equal(t, UserSpaceContacts{"user_worker_evidence": "contact_worker_evidence", "user_other": ""}, params.userContacts)

		params = newParams()
		params.SetUserContacts(UserSpaceContacts{"user_other": ""})
		require.Equal(t, UserSpaceContacts{"user_other": ""}, params.userContacts)

		// ReadUser reads a record once, and reuses the evidence reads.
		params = newParams()
		failing := failingGetMultiTx{ReadwriteTransaction: tx}
		_, err := params.ReadUser(ctx, failing, "user_worker_evidence")
		require.ErrorContains(t, err, "get multi failed")
		user, err := params.ReadUser(ctx, tx, "user_worker_evidence")
		require.NoError(t, err)
		require.True(t, user.Record.Exists())
		user, err = params.ReadUser(ctx, failing, "user_worker_evidence")
		require.NoError(t, err)
		require.True(t, user.Record.Exists())
		user, err = params.ReadUser(ctx, tx, "user_missing")
		require.NoError(t, err)
		require.False(t, user.Record.Exists())

		params = newParams()
		require.ErrorContains(t, params.ReadUsersEvidence(ctx, failing, "user_worker_evidence"), "get multi failed")
		require.NoError(t, params.ReadUsersEvidence(ctx, tx, "user_worker_evidence"))
		_, err = params.ReadUser(ctx, failing, "user_worker_evidence")
		require.NoError(t, err)
		return nil
	}))
}
