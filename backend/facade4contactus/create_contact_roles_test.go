package facade4contactus

import (
	"testing"

	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

func createContactRequestWithRoles(roles ...string) dto4contactus.CreateContactRequest {
	return dto4contactus.CreateContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		RolesField:   with.RolesField{Roles: roles},
		Type:         briefs4contactus.ContactTypePerson,
		Status:       "active",
		Person: &dto4contactus.CreatePersonRequest{
			ContactBase: briefs4contactus.ContactBase{
				ContactBrief: briefs4contactus.ContactBrief{
					Type:     briefs4contactus.ContactTypePerson,
					Names:    &person.NameFields{FirstName: "Fresh"},
					Gender:   "unknown",
					AgeGroup: "adult",
				},
				Status: "active",
			},
		},
	}
}

// TestCreateContactRefusesCallerSuppliedElevatedRoles is bypass B3.
//
// The role-write gate added last round was applied to updateContactRoles only.
// POST /v0/contactus/create_contact decodes CreateContactRequest straight from
// the body, and that DTO embeds with.RolesField -- a plain "roles" JSON array
// whose Validate() checks only uniqueness and non-blankness. CreateContactTx
// then assigns it verbatim (contactDbo.RolesField = request.RolesField) and
// registers the brief in the space module, so caller-supplied roles land in
// contacts.<id>.roles -- EXACTLY the field facade4invitus reads back as the
// caller's authority.
//
// So an ordinary member could POST a fresh contact carrying "owner", then claim
// an invite onto it from a second account (bypass B1) and be an owner. Two of
// the three live role-writing routes were ungated, which means the round's own
// stated invariant -- one policy table for every surface that writes a space
// member role -- was not actually enforced.
func TestCreateContactRefusesCallerSuppliedElevatedRoles(t *testing.T) {
	for _, role := range []string{
		const4contactus.SpaceMemberRoleOwner,
		const4contactus.SpaceMemberRoleAdmin,
		const4contactus.SpaceMemberRoleCreator,
		// contributor is authority-conferring for direct writes as of
		// core-modules v0.67.0: it makes canManageMembership true, and
		// EnsureSpaceMember can mint owners.
		const4contactus.SpaceMemberRoleContributor,
	} {
		t.Run("member creates a contact carrying "+role, func(t *testing.T) {
			ctx, _ := newRoleGateFixture(t)
			_, err := CreateContact(userCtx(ctx, roleGateMemberUserID), false,
				createContactRequestWithRoles(role, const4contactus.SpaceMemberRoleMember))
			require.Error(t, err,
				"BUG (B3): an ordinary member minted a fresh contact carrying %q -- "+
					"the very field the invite cap reads as authority", role)
			assert.ErrorIs(t, err, facade.ErrForbidden)
		})
	}
}

// TestCreateContactAllowsOrdinaryRoles is the compatibility contract: the
// ordinary vocabulary must stay creatable by any member, or every product that
// creates contacts breaks.
func TestCreateContactAllowsOrdinaryRoles(t *testing.T) {
	for _, roles := range [][]string{
		{const4contactus.SpaceMemberRoleMember},
		{const4contactus.SpaceMemberRoleCustomer},
		{const4contactus.SpaceMemberRoleSpectator},
		{"group:7a"},
		nil, // the overwhelmingly common shape: no roles at all
	} {
		ctx, _ := newRoleGateFixture(t)
		_, err := CreateContact(userCtx(ctx, roleGateMemberUserID), false,
			createContactRequestWithRoles(roles...))
		require.NoError(t, err, "a member must still be able to create a contact with roles %v", roles)
	}
}

// TestCreateContactAllowsOwnerToGrantElevatedRoles keeps administration working.
func TestCreateContactAllowsOwnerToGrantElevatedRoles(t *testing.T) {
	ctx, _ := newRoleGateFixture(t)
	_, err := CreateContact(userCtx(ctx, roleGateOwnerUserID), false,
		createContactRequestWithRoles(const4contactus.SpaceMemberRoleOwner, const4contactus.SpaceMemberRoleMember))
	require.NoError(t, err, "an owner must still be able to create an owner contact")
}

// TestCreateMemberStillWorks pins that create_member -- which funnels through
// CreateContactTx -- is unaffected, since it only ever writes "member".
func TestCreateMemberStillWorks(t *testing.T) {
	ctx, _ := newRoleGateFixture(t)
	_, err := CreateContact(userCtx(ctx, roleGateMemberUserID), false,
		createContactRequestWithRoles(const4contactus.SpaceMemberRoleMember))
	require.NoError(t, err)
}
