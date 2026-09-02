package facade4contactus

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// fieldPathPrefixConflict returns a non-nil error if any update in the batch
// addresses a field path that is a prefix of (or equal to) another's.
//
// That is the rule the Firestore client enforces itself, client-side, before
// any RPC: DocumentRef.Update -> newUpdatePathWrites -> fpvsToWrites ->
// checkNoDupOrPrefix rejects the whole batch with "field path [contacts A]
// cannot be used in the same update as [contacts A roles]", and its prefixOf
// treats an equal path as a prefix, so exact duplicates are rejected too.
// Everything queued into params.SpaceModuleUpdates is flushed as ONE tx.Update
// (dal4spaceus.applySpaceModuleUpdates), so the rule applies to the whole batch.
//
// The in-memory test DB is not a substitute. dalgo2memory applies updates IN
// ORDER, so a LEAF write followed by a WHOLE-entry write under the same key is
// ACCEPTED (the leaf lands, then the whole-entry write overwrites it); only
// WHOLE-then-LEAF fails there, with `field path segment "<id>" is not a map`.
// Firestore's rule is order-INDEPENDENT and rejects BOTH orders. Both conflicts
// asserted below are leaf-then-whole or duplicate, i.e. exactly the shapes the
// in-memory DB accepts, which is why the structural check is the only one that
// can see them.
//
// Deliberately duplicated from backend/contactusext's copy of the same check:
// the two are separate packages, and a shared non-test package would exist only
// to be imported by tests.
//
// updateFieldPaths normalises a queued batch to the field paths a single
// tx.Update carries. update.ByFieldName keeps an undotted name in FieldName()
// and splits a dotted one into FieldPath(), so the two authoring forms
// normalise to the same path here -- which is what makes a dotted duplicate of
// an explicit update.ByFieldPath visible to the check below.
func updateFieldPaths(updates []update.Update) [][]string {
	paths := make([][]string, 0, len(updates))
	for _, u := range updates {
		if fp := u.FieldPath(); len(fp) > 0 {
			paths = append(paths, fp)
		} else {
			paths = append(paths, []string{u.FieldName()})
		}
	}
	return paths
}

func fieldPathPrefixConflict(updates []update.Update) error {
	paths := updateFieldPaths(updates)
	isPrefix := func(a, b []string) bool {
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
	for i := range paths {
		for j := range paths {
			if i != j && isPrefix(paths[i], paths[j]) {
				return fmt.Errorf("field path %v cannot be used in the same update as %v; full batch: %v",
					paths[i], paths[j], paths)
			}
		}
	}
	return nil
}

func TestFieldPathPrefixConflictHelper(t *testing.T) {
	require.NoError(t, fieldPathPrefixConflict([]update.Update{
		update.ByFieldPath([]string{"contacts", "A", "roles"}, nil),
		update.ByFieldPath([]string{"contacts", "B"}, nil),
	}))
	require.Error(t, fieldPathPrefixConflict([]update.Update{
		update.ByFieldName("contacts.A.roles", nil),
		update.ByFieldPath([]string{"contacts", "A"}, nil),
	}))
	require.Error(t, fieldPathPrefixConflict([]update.Update{
		update.ByFieldName("contacts.A.roles", nil),
		update.ByFieldPath([]string{"contacts", "A", "roles"}, nil),
	}))
}

// TestContactBriefFieldPath_KeepsContactIDAsOneSegment makes the ByFieldPath
// hardening in updateContactBriefField non-vacuous: it pins the ONE behaviour
// that actually differs between the explicit field-path form and the dotted
// update.ByFieldName(fmt.Sprintf("contacts.%s.%s", ...)) form it replaced.
func TestContactBriefFieldPath_KeepsContactIDAsOneSegment(t *testing.T) {
	require.Equal(t, update.FieldPath{"contacts", "A", "roles"},
		contactBriefFieldPath("A", "roles"))

	// The contact ID is one segment even when it contains a ".", ...
	require.Equal(t, update.FieldPath{"contacts", "a.b", "roles"},
		contactBriefFieldPath("a.b", "roles"))
	// ... whereas the dotted-string form splits it into two, addressing a
	// different (four-segment) field altogether.
	require.Len(t, update.ByFieldName(fmt.Sprintf("contacts.%s.%s", "a.b", "roles"), nil).FieldPath(), 4,
		"update.ByFieldName splits on '.', which is exactly why the explicit FieldPath form is used")
}

// seedRoleGateContactWithoutBrief inserts an active contact DOCUMENT into the
// role-gate fixture space while deliberately leaving the contactus space-module
// brief map without an entry for it -- the state that makes updateContactTx
// write the whole contacts.<id> value instead of a leaf field.
func seedRoleGateContactWithoutBrief(t *testing.T, db dal.DB, contactID string) {
	t.Helper()
	now := time.Now()
	contact := dal4contactus.NewContactEntry(testSpaceID, contactID)
	contact.Data.Type = briefs4contactus.ContactTypePerson
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.Gender = dbmodels.GenderUnknown
	contact.Data.AgeGroup = dbmodels.AgeGroupAdult
	contact.Data.Names = &person.NameFields{FirstName: "Briefless"}
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.CreatedAt = now
	contact.Data.CreatedBy = roleGateOwnerUserID
	contact.Data.CountryID = with.UnknownCountryID
	require.NoError(t, contact.Data.Validate())
	require.NoError(t, db.RunReadwriteTransaction(context.Background(),
		func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Insert(ctx, contact.Record)
		}))
}

// captureRolesUpdateBatch runs the REAL update_contact worker chain for a roles
// change and returns the space-module update batch it queued -- the exact list
// dal4spaceus.applySpaceModuleUpdates hands to a single tx.Update.
func captureRolesUpdateBatch(t *testing.T, ctx context.Context, userID, contactID string, add []string) []update.Update {
	t.Helper()
	request := setRolesRequest(contactID, add, nil)
	var queued []update.Update
	require.NoError(t, dal4contactus.RunContactWorker(userCtx(ctx, userID), request.ContactRequest,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams) error {
			if err := UpdateContactTx(ctx, tx, request, params); err != nil {
				return err
			}
			queued = params.SpaceModuleUpdates
			return nil
		}))
	return queued
}

// TestUpdateContactRoles_QueuesOneLegalSpaceModuleUpdateBatch regresses a
// pre-existing, Firestore-only defect that no existing test could see:
// updateContactRoles queued its own contacts.<id>.roles update in addition to
// the one updateContactTx queues, so the single flushed tx.Update always held
// two overlapping field paths -- an exact duplicate when the brief exists, and
// contacts.<id> together with contacts.<id>.roles when it does not. The
// Firestore client rejects both client-side, before any RPC.
func TestUpdateContactRoles_QueuesOneLegalSpaceModuleUpdateBatch(t *testing.T) {
	const grantedRole = const4contactus.SpaceMemberRoleAdmin

	t.Run("brief already exists", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		queued := captureRolesUpdateBatch(t, ctx, roleGateOwnerUserID, roleGateOtherContactID, []string{grantedRole})
		require.NoError(t, fieldPathPrefixConflict(queued))
		require.Contains(t, readRoleGateBriefRoles(t, db, roleGateOtherContactID), grantedRole,
			"the role must still reach the brief the invite cap reads")
	})

	t.Run("brief is absent", func(t *testing.T) {
		const briefless = "brieflesscontact"
		ctx, db := newRoleGateFixture(t)
		seedRoleGateContactWithoutBrief(t, db, briefless)
		queued := captureRolesUpdateBatch(t, ctx, roleGateOwnerUserID, briefless, []string{grantedRole})
		require.NoError(t, fieldPathPrefixConflict(queued))
		require.Contains(t, readRoleGateBriefRoles(t, db, briefless), grantedRole,
			"the whole-brief write must still create the missing brief, roles included")
	})
}
