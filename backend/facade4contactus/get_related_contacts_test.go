package facade4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/stretchr/testify/require"
)

type mockRelatedTx struct {
	dal.ReadTransaction
	calls       int
	failOnCall  int
	getMultiErr error
}

func (m *mockRelatedTx) GetMulti(ctx context.Context, records []record.Record) error {
	m.calls++
	if m.calls == m.failOnCall {
		return m.getMultiErr
	}
	// For 1st call: populate records with child that has another child
	if m.calls == 1 {
		for _, r := range records {
			if data, ok := r.Data().(*dbo4contactus.ContactDbo); ok {
				grandChildBrief := &briefs4contactus.ContactBrief{}
				grandChildBrief.RelatedAs = RelatedAsChild
				data.Contacts = map[string]*briefs4contactus.ContactBrief{
					string(testSpaceID) + "_grandchild": grandChildBrief,
				}
			}
		}
	}
	return nil
}

func TestGetRelatedContacts(t *testing.T) {
	ctx := context.Background()

	t.Run("unknown relatedAs returns error", func(t *testing.T) {
		_, err := GetRelatedContacts(ctx, nil, testSpaceID, "unsupported", 0, -1, nil)
		require.Error(t, err)
		require.Contains(t, err.Error(), "unknown relatedAs")
	})

	t.Run("indirect related contacts error", func(t *testing.T) {
		// contact has child, child has grandchild, GetMulti fails on grandchild (call 2)
		parent := dal4contactus.NewContactEntry(testSpaceID, "parent")
		childBrief := &briefs4contactus.ContactBrief{}
		childBrief.RelatedAs = RelatedAsChild
		parent.Data.Contacts = map[string]*briefs4contactus.ContactBrief{
			string(testSpaceID) + "_child": childBrief,
		}

		tx := &mockRelatedTx{
			failOnCall:  2,
			getMultiErr: errors.New("grandchild fetch failed"),
		}

		_, err := GetRelatedContacts(ctx, tx, testSpaceID, RelatedAsChild, 0, -1, []dal4contactus.ContactEntry{parent})
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to get indirectly related contacts")
	})

	t.Run("RelatedAsParent supported", func(t *testing.T) {
		child := dal4contactus.NewContactEntry(testSpaceID, "child")
		parentBrief := &briefs4contactus.ContactBrief{}
		parentBrief.RelatedAs = RelatedAsParent
		child.Data.Contacts = map[string]*briefs4contactus.ContactBrief{
			string(testSpaceID) + "_parent": parentBrief,
		}

		tx := &mockRelatedTx{}
		related, err := GetRelatedContacts(ctx, tx, testSpaceID, RelatedAsParent, 0, 1, []dal4contactus.ContactEntry{child})
		require.NoError(t, err)
		require.Len(t, related, 1)
	})
}

// recordingRelatedTx serves contact reads from a fixed map and records which
// contact IDs were read.
type recordingRelatedTx struct {
	dal.ReadTransaction
	children map[string]map[string]*briefs4contactus.ContactBrief
	read     []string
}

func (m *recordingRelatedTx) GetMulti(_ context.Context, records []record.Record) error {
	for _, r := range records {
		id := r.Key().ID.(string)
		m.read = append(m.read, id)
		r.SetError(nil)
		r.Data().(*dbo4contactus.ContactDbo).Contacts = m.children[id]
	}
	return nil
}

func childOf() *briefs4contactus.ContactBrief {
	brief := &briefs4contactus.ContactBrief{}
	brief.RelatedAs = RelatedAsChild
	return brief
}

// Carbon review B2: every sibling is returned, not only the last one appended,
// and a key of another space is never followed as a contact of this one.
func TestGetRelatedContacts_EverySiblingOfThisSpaceOnly(t *testing.T) {
	parent := dal4contactus.NewContactEntry(testSpaceID, "parent")
	parent.Data.Contacts = map[string]*briefs4contactus.ContactBrief{
		string(testSpaceID) + "_child1": childOf(),
		string(testSpaceID) + "_child2": childOf(),
		// Same contact ID in ANOTHER space: must not become testSpaceID's
		// ownercontact.
		"otherspace_ownercontact": childOf(),
	}
	tx := &recordingRelatedTx{children: map[string]map[string]*briefs4contactus.ContactBrief{
		"child2": {string(testSpaceID) + "_grand_child": childOf()},
	}}
	related, err := GetRelatedContacts(context.Background(), tx, testSpaceID, RelatedAsChild, 0, -1,
		[]dal4contactus.ContactEntry{parent})
	require.NoError(t, err)
	ids := make([]string, 0, len(related))
	for _, c := range related {
		require.Equal(t, string(testSpaceID), c.Key.Parent().Parent().ID, "every related contact is of this space")
		ids = append(ids, c.ID)
	}
	require.ElementsMatch(t, []string{"child1", "child2", "grand_child"}, ids)
	require.NotContains(t, tx.read, "ownercontact")
}

// A key without this space's prefix, or with nothing after it, is skipped. The
// old split-on-first-separator read "space1_" as contact "" and panicked in
// NewContactEntry.
func TestGetRelatedContacts_SkipsMalformedKeys(t *testing.T) {
	parent := dal4contactus.NewContactEntry(testSpaceID, "parent")
	parent.Data.Contacts = map[string]*briefs4contactus.ContactBrief{
		"ownercontact":            childOf(),
		string(testSpaceID) + "_": childOf(),
	}
	tx := &recordingRelatedTx{}
	related, err := GetRelatedContacts(context.Background(), tx, testSpaceID, RelatedAsChild, 0, -1,
		[]dal4contactus.ContactEntry{parent})
	require.NoError(t, err)
	require.Empty(t, related)
	require.Empty(t, tx.read)
}
