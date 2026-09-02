package contactusext

import (
	"fmt"
	"testing"

	"github.com/dal-go/record/update"
	"github.com/stretchr/testify/require"
)

// updateFieldPath returns the field path an update.Update addresses, in one
// normalised form. update.ByFieldName without a "." keeps the name in
// FieldName() and leaves FieldPath() empty, while ByFieldPath (and ByFieldName
// with a ".", which splits) populates FieldPath() -- both describe a path.
func updateFieldPath(u update.Update) []string {
	if fp := u.FieldPath(); len(fp) > 0 {
		return fp
	}
	return []string{u.FieldName()}
}

// isPrefixOfFieldPath reports whether a is a prefix of, or equal to, b.
func isPrefixOfFieldPath(a, b []string) bool {
	if len(a) > len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// fieldPathPrefixConflict returns a non-nil error if any update in the batch
// addresses a field path that is a prefix of (or equal to) another's.
//
// That is the rule the Firestore client enforces itself, client-side, before
// any RPC: DocumentRef.Update -> newUpdatePathWrites -> fpvsToWrites ->
// checkNoDupOrPrefix rejects the whole batch with
//
//	field path [contacts A] cannot be used in the same update as [contacts A userID]
//
// and its prefixOf treats an equal path as a prefix, so exact duplicates are
// rejected too. Everything a space-module worker queues into
// params.SpaceModuleUpdates is flushed as ONE tx.Update
// (dal4spaceus.applySpaceModuleUpdates -> dalgo2firestore's single
// DocumentRef.Update call), so the rule applies to the whole queued batch.
//
// The in-memory test DB is NOT a substitute for this check, and this is the
// exact asymmetry: dalgo2memory applies updates IN ORDER, so a LEAF write
// followed by a WHOLE-entry write under the same key is ACCEPTED (the leaf
// lands, then the whole-entry write overwrites it), while only WHOLE-then-LEAF
// fails, with `field path segment "<id>" is not a map`. Firestore's rule is
// order-INDEPENDENT and rejects BOTH orders client-side. "It applied without
// error in memory" therefore proves nothing about production. This check is
// order- and type-independent, which is why it -- not the behavioural
// assertion -- is the primary one.
func fieldPathPrefixConflict(updates []update.Update) error {
	paths := make([][]string, 0, len(updates))
	for _, u := range updates {
		paths = append(paths, updateFieldPath(u))
	}
	for i := range paths {
		for j := range paths {
			if i == j {
				continue
			}
			if isPrefixOfFieldPath(paths[i], paths[j]) {
				return fmt.Errorf("field path %v cannot be used in the same update as %v; full batch: %v",
					paths[i], paths[j], paths)
			}
		}
	}
	return nil
}

// requireNoFieldPathPrefixConflicts fails the test if the queued update batch
// would be rejected by the Firestore client. See fieldPathPrefixConflict.
func requireNoFieldPathPrefixConflicts(t *testing.T, updates []update.Update) {
	t.Helper()
	require.NoError(t, fieldPathPrefixConflict(updates),
		"the queued space-module update batch is not a legal single Firestore update")
}

// TestFieldPathPrefixConflict pins the assertion helper itself, so a test that
// relies on it cannot pass merely because the helper accepts everything.
func TestFieldPathPrefixConflict(t *testing.T) {
	t.Run("disjoint paths are fine", func(t *testing.T) {
		require.NoError(t, fieldPathPrefixConflict([]update.Update{
			update.ByFieldPath([]string{"contacts", "A", "userID"}, "u1"),
			update.ByFieldPath([]string{"contacts", "A", "roles"}, []string{"member"}),
			update.ByFieldPath([]string{"contacts", "B"}, nil),
			update.ByFieldName("userIDs", []string{"u1"}),
		}))
	})
	for _, tt := range []struct {
		name    string
		updates []update.Update
	}{
		{"parent queued before child", []update.Update{
			update.ByFieldPath([]string{"contacts", "A"}, nil),
			update.ByFieldPath([]string{"contacts", "A", "userID"}, "u1"),
		}},
		{"child queued before parent", []update.Update{
			update.ByFieldPath([]string{"contacts", "A", "roles"}, nil),
			update.ByFieldPath([]string{"contacts", "A"}, nil),
		}},
		{"exact duplicates, one dotted and one explicit", []update.Update{
			update.ByFieldPath([]string{"contacts", "A", "roles"}, nil),
			update.ByFieldName("contacts.A.roles", nil),
		}},
		{"a plain field name is a prefix", []update.Update{
			update.ByFieldName("contacts", nil),
			update.ByFieldPath([]string{"contacts", "A"}, nil),
		}},
	} {
		t.Run("rejected: "+tt.name, func(t *testing.T) {
			require.Error(t, fieldPathPrefixConflict(tt.updates))
		})
	}
}
