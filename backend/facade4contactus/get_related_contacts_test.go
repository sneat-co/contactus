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
			r.SetError(nil)
			if data, ok := r.Data().(*dbo4contactus.ContactDbo); ok {
				data.ParentID = "parent"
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

		tx := &recordingRelatedTx{docs: map[string]relatedDoc{
			"parent": {contacts: map[string]*briefs4contactus.ContactBrief{string(testSpaceID) + "_child": childOf()}},
		}}
		related, err := GetRelatedContacts(ctx, tx, testSpaceID, RelatedAsParent, 0, 1, []dal4contactus.ContactEntry{child})
		require.NoError(t, err)
		require.Len(t, related, 1)
	})
}

// relatedDoc is a stored contact as recordingRelatedTx serves it.
type relatedDoc struct {
	parentID string
	contacts map[string]*briefs4contactus.ContactBrief
}

// recordingRelatedTx serves contact reads from a fixed map, reports any other
// contact as not found, and records which contact IDs were read.
type recordingRelatedTx struct {
	dal.ReadTransaction
	docs map[string]relatedDoc
	read []string
}

func (m *recordingRelatedTx) GetMulti(_ context.Context, records []record.Record) error {
	for _, r := range records {
		id := r.Key().ID.(string)
		m.read = append(m.read, id)
		doc, found := m.docs[id]
		if !found {
			r.SetError(record.ErrRecordNotFound)
			continue
		}
		r.SetError(nil)
		data := r.Data().(*dbo4contactus.ContactDbo)
		data.ParentID, data.Contacts = doc.parentID, doc.contacts
	}
	return nil
}

func childOf() *briefs4contactus.ContactBrief {
	brief := &briefs4contactus.ContactBrief{}
	brief.RelatedAs = RelatedAsChild
	return brief
}

func relatedIDs(t *testing.T, spaceID string, related []dal4contactus.ContactEntry) []string {
	t.Helper()
	ids := make([]string, 0, len(related))
	for _, c := range related {
		require.Equal(t, spaceID, c.Key.Parent().Parent().ID, "every related contact is of this space")
		ids = append(ids, c.ID)
	}
	return ids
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
	tx := &recordingRelatedTx{docs: map[string]relatedDoc{
		"child1":      {parentID: "parent"},
		"child2":      {parentID: "parent", contacts: map[string]*briefs4contactus.ContactBrief{string(testSpaceID) + "_grand_child": childOf()}},
		"grand_child": {parentID: "child2"},
	}}
	related, err := GetRelatedContacts(context.Background(), tx, testSpaceID, RelatedAsChild, 0, -1,
		[]dal4contactus.ContactEntry{parent})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"child1", "child2", "grand_child"}, relatedIDs(t, string(testSpaceID), related))
	require.NotContains(t, tx.read, "ownercontact")
}

// A key without this space's prefix, with nothing after it, or naming no
// valid contact ID is skipped. The old split-on-first-separator read "space1_"
// as contact "" and panicked in NewContactEntry; a suffix with a character a
// contact ID cannot hold panicked there too (Carbon review M7, round 3).
func TestGetRelatedContacts_SkipsMalformedKeys(t *testing.T) {
	parent := dal4contactus.NewContactEntry(testSpaceID, "parent")
	parent.Data.Contacts = map[string]*briefs4contactus.ContactBrief{
		"ownercontact":                   childOf(),
		string(testSpaceID) + "_":        childOf(),
		string(testSpaceID) + "_bad-id":  childOf(),
		string(testSpaceID) + "_bad.id2": childOf(),
	}
	tx := &recordingRelatedTx{}
	related, err := GetRelatedContacts(context.Background(), tx, testSpaceID, RelatedAsChild, 0, -1,
		[]dal4contactus.ContactEntry{parent})
	require.NoError(t, err)
	require.Empty(t, related)
	require.Empty(t, tx.read)
}

// Carbon review M7, round 3: a space ID and a contact ID may both hold "_", so
// "family_1_owner" -- contact "owner" of Space "family_1" -- also reads as
// contact "1_owner" of Space "family". A contact is a child only when it
// says so itself (its parentID, or its own link back to the parent), so an
// unrelated "1_owner" of "family" is never cascaded, and a child whose
// document does not exist is not returned at all.
func TestGetRelatedContacts_OnlyContactsLinkedBack(t *testing.T) {
	const family = "family"
	parent := dal4contactus.NewContactEntry(family, "parent")
	parent.Data.Contacts = map[string]*briefs4contactus.ContactBrief{
		"family_1_owner": childOf(), // a contact of Space family_1
		"family_gone":    childOf(), // a stale link to a contact that no longer exists
		"family_real":    childOf(),
		"family_linked":  childOf(),
	}
	parentOf := &briefs4contactus.ContactBrief{}
	parentOf.RelatedAs = RelatedAsParent
	tx := &recordingRelatedTx{docs: map[string]relatedDoc{
		"1_owner": {},                                                                               // unrelated contact of Space family
		"real":    {parentID: "parent"},                                                             // a child by its parentID
		"linked":  {contacts: map[string]*briefs4contactus.ContactBrief{"family_parent": parentOf}}, // a child by its link back
	}}
	related, err := GetRelatedContacts(context.Background(), tx, family, RelatedAsChild, 0, -1,
		[]dal4contactus.ContactEntry{parent})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"real", "linked"}, relatedIDs(t, family, related))
}

// Carbon review M7, round 3: with no depth limit a cycle A -> B -> A recursed
// until the stack overflowed. Each contact is visited once.
func TestGetRelatedContacts_CycleTerminates(t *testing.T) {
	a := dal4contactus.NewContactEntry(testSpaceID, "a")
	a.Data.ParentID = "b"
	a.Data.Contacts = map[string]*briefs4contactus.ContactBrief{string(testSpaceID) + "_b": childOf()}
	tx := &recordingRelatedTx{docs: map[string]relatedDoc{
		"a": {parentID: "b", contacts: a.Data.Contacts},
		"b": {parentID: "a", contacts: map[string]*briefs4contactus.ContactBrief{string(testSpaceID) + "_a": childOf()}},
	}}
	related, err := GetRelatedContacts(context.Background(), tx, testSpaceID, RelatedAsChild, 0, -1,
		[]dal4contactus.ContactEntry{a})
	require.NoError(t, err)
	require.Equal(t, []string{"b"}, relatedIDs(t, string(testSpaceID), related))
}
