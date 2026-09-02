package facade4contactus

import (
	"context"
	"testing"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// forgedRelated builds the caller-supplied `related` map an attacker would post:
// a contactus contact reference whose itemID carries an "@{spaceID}" suffix
// naming a DIFFERENT organisation's Space (sneat-specs Decision 0002).
func forgedRelated(itemID string) dbo4linkage.RelatedModules {
	return dbo4linkage.RelatedModules{
		"contactus": {
			"contacts": {
				itemID: &dbo4linkage.RelatedItem{},
			},
		},
	}
}

// TestCreateContactRefusesCallerSuppliedForeignSpaceRef is bypass B', path 1.
//
// create_contact decodes CreateContactRequest -- including its `related` map --
// straight from the caller's body and persists it via
// UpdateRelationshipsInRelatedItems. Nothing validated the map's keys, so a
// caller could assert a relationship into an arbitrary contact in an arbitrary
// Space it holds no authority in.
//
// Today the consequence is data integrity: the forged ref persists and renders
// as a phantom roster entry. It becomes an authorization grant the moment a
// Window is derived from such a link -- which is exactly what makes it worth
// closing before that machinery is built rather than after.
func TestCreateContactRefusesCallerSuppliedForeignSpaceRef(t *testing.T) {
	for _, itemID := range []string{
		"victimcontact@otherschool",
		"c1@someoneelsesspace",
	} {
		t.Run(itemID, func(t *testing.T) {
			ctx, _ := newRoleGateFixture(t)
			request := createContactRequestWithRoles()
			request.Related = forgedRelated(itemID)

			_, err := CreateContact(userCtx(ctx, roleGateMemberUserID), false, request)

			require.Error(t, err,
				"BUG (B'): a caller asserted a relationship into a foreign Space (%q)", itemID)
			assert.ErrorIs(t, err, facade.ErrForbidden,
				"a policy refusal must be 403, not 401")
			assert.Contains(t, err.Error(), itemID, "the refusal must name the offending key")
		})
	}
}

// TestCreateContactAllowsSameSpaceRelatedRefs is the compatibility contract:
// ordinary in-space relationships are the entire legitimate use of this field.
func TestCreateContactAllowsSameSpaceRelatedRefs(t *testing.T) {
	ctx, db := newRoleGateFixture(t)

	// Seed a sibling contact for the new one to relate to.
	existing := dal4contactus.NewContactEntry(testSpaceID, roleGateOtherContactID)
	require.NoError(t, db.Get(context.Background(), existing.Record))

	request := createContactRequestWithRoles()
	request.Related = dbo4linkage.RelatedModules{
		"contactus": {"contacts": {roleGateOtherContactID: &dbo4linkage.RelatedItem{}}},
	}

	_, err := CreateContact(userCtx(ctx, roleGateMemberUserID), false, request)
	require.NoError(t, err, "a same-space related ref is the normal shape and must still work")
}

// TestCreateContactWithNoRelatedIsUnaffected pins the overwhelmingly common
// shape: no `related` map at all must never consult the guard.
func TestCreateContactWithNoRelatedIsUnaffected(t *testing.T) {
	ctx, _ := newRoleGateFixture(t)
	request := createContactRequestWithRoles()
	require.Nil(t, request.Related)
	_, err := CreateContact(userCtx(ctx, roleGateMemberUserID), false, request)
	require.NoError(t, err)
}

var _ = dto4contactus.CreateContactRequest{}
