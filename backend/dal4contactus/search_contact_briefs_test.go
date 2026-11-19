package dal4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

func seedSearchBriefs(t *testing.T, ctx context.Context, db dal.DB) {
	t.Helper()
	module := struct {
		Contacts map[string]map[string]any `json:"contacts"`
	}{map[string]map[string]any{
		"c_ann":   {"title": "Ann Lee", "type": "person", "userID": "u_ann"},
		"c_anne2": {"title": "anne", "type": "person"},
		"c_anne1": {"title": "Anne", "type": "person"},
		"c_dan":   {"title": "Dan", "type": "person", "roles": []string{"member"}},
		"c_ex":    {"title": "Anna Ex", "type": "person", "roles": []string{"ex-member"}},
		"c_excl":  {"title": "Anna Excluded", "type": "person", "roles": []string{"excluded"}},
		"c_shop":  {"title": "Anchor Shop", "type": "company"},
		"c_bob":   {"title": "Bob", "type": "person"},
		"c_nil":   nil,
		"c_blank": {"type": "person"},
		"c_named": {"type": "person", "names": map[string]any{"fullName": "Danny Named"}},
	}}
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(NewContactusSpaceKey("space1"), &module))
	}))
}

func TestSearchSpaceContactBriefs(t *testing.T) {
	ctx, db := sneatcoretesting.ContextWithMemoryDB(t.Context())

	t.Run("no_contactus_record", func(t *testing.T) {
		out, err := SearchSpaceContactBriefs(ctx, db, "space1", SpaceContactQuery{Text: "an", Limit: 5})
		require.NoError(t, err)
		require.Empty(t, out)
	})
	seedSearchBriefs(t, ctx, db)
	t.Run("current_persons_by_title_then_id", func(t *testing.T) {
		out, err := SearchSpaceContactBriefs(ctx, db, "space1", SpaceContactQuery{Text: " AN ", Limit: 10, PersonsOnly: true})
		require.NoError(t, err)
		require.Equal(t, []SpaceContactMatch{
			{ContactID: "c_ann", Title: "Ann Lee", Type: "person", UserID: "u_ann"},
			{ContactID: "c_anne1", Title: "Anne", Type: "person"},
			{ContactID: "c_anne2", Title: "anne", Type: "person"},
			{ContactID: "c_dan", Title: "Dan", Type: "person"},
			{ContactID: "c_named", Title: "Danny Named", Type: "person"},
		}, out, "a brief with neither title nor names is skipped; names stand in for a missing title")
	})
	t.Run("persons_only_drops_a_company", func(t *testing.T) {
		out, err := SearchSpaceContactBriefs(ctx, db, "space1", SpaceContactQuery{Text: "anchor", Limit: 10, PersonsOnly: true})
		require.NoError(t, err)
		require.Empty(t, out)
	})
	t.Run("any_type_without_persons_only", func(t *testing.T) {
		out, err := SearchSpaceContactBriefs(ctx, db, "space1", SpaceContactQuery{Text: "anchor", Limit: 10})
		require.NoError(t, err)
		require.Equal(t, []SpaceContactMatch{{ContactID: "c_shop", Title: "Anchor Shop", Type: "company"}}, out)
	})
	t.Run("limit", func(t *testing.T) {
		out, err := SearchSpaceContactBriefs(ctx, db, "space1", SpaceContactQuery{Text: "an", Limit: 2, PersonsOnly: true})
		require.NoError(t, err)
		require.Len(t, out, 2)
		require.Equal(t, "c_ann", out[0].ContactID)
	})
	t.Run("nil_tx_uses_context_db", func(t *testing.T) {
		out, err := SearchSpaceContactBriefs(ctx, nil, "space1", SpaceContactQuery{Text: "bob", Limit: 1})
		require.NoError(t, err)
		require.Equal(t, []SpaceContactMatch{{ContactID: "c_bob", Title: "Bob", Type: "person"}}, out)
	})
	t.Run("blank_text_or_no_limit_matches_nothing", func(t *testing.T) {
		for _, q := range []SpaceContactQuery{{Text: "  ", Limit: 5}, {Text: "an", Limit: 0}} {
			out, err := SearchSpaceContactBriefs(ctx, db, "space1", q)
			require.NoError(t, err)
			require.Empty(t, out)
		}
	})
	t.Run("read_error", func(t *testing.T) {
		fault := errors.New("read failed")
		_, err := SearchSpaceContactBriefs(ctx, failingSession{err: fault}, "space1", SpaceContactQuery{Text: "an", Limit: 5})
		require.ErrorIs(t, err, fault)
	})
}

// failingSession fails every Get; no other method is called.
type failingSession struct {
	dal.ReadSession
	err error
}

func (s failingSession) Get(context.Context, record.Record) error { return s.err }
