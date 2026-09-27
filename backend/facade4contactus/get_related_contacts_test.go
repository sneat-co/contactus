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
	calls        int
	failOnCall   int
	getMultiErr  error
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
					"grandchild": grandChildBrief,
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
			"child": childBrief,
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
			"parent": parentBrief,
		}

		tx := &mockRelatedTx{}
		related, err := GetRelatedContacts(ctx, tx, testSpaceID, RelatedAsParent, 0, 1, []dal4contactus.ContactEntry{child})
		require.NoError(t, err)
		require.Len(t, related, 1)
	})
}
