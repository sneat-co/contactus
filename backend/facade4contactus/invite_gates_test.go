package facade4contactus

import (
	"testing"

	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/require"
)

// inviteGateParams is a contact worker of a space holding the owner, a plain
// member and contactID bound to boundUserID with roles, as read.
func inviteGateParams(t *testing.T, callerUserID, contactID, boundUserID string, briefRoles []string, exists bool) *dal4contactus.ContactWorkerParams {
	t.Helper()
	params := dal4contactus.NewContactWorkerParams(
		dal4contactus.NewContactusSpaceWorkerParams(facade.NewUserContext(callerUserID), testSpaceID), contactID)
	module := params.SpaceModuleEntry.Data
	owner := validMembershipBrief("Owner")
	owner.UserID, owner.Roles = roleGateOwnerUserID, []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner}
	module.AddContact(roleGateOwnerContactID, owner)
	member := validMembershipBrief("Member")
	member.UserID, member.Roles = roleGateMemberUserID, []string{const4contactus.SpaceMemberRoleMember}
	module.AddContact(roleGateMemberContactID, member)
	target := validMembershipBrief("Target")
	target.UserID, target.Roles = boundUserID, briefRoles
	module.AddContact(contactID, target)
	if exists {
		params.Contact.Record.SetError(nil)
		fillValidContact(params.Contact.Data)
		params.Contact.Data.Roles = []string{const4contactus.SpaceMemberRoleMember}
	} else {
		params.Contact.Record.SetError(record.ErrRecordNotFound)
	}
	return params
}

func TestAuthorizeInviteToContact(t *testing.T) {
	member := []string{const4contactus.SpaceMemberRoleMember}
	excluded := []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleExcluded}
	for name, tc := range map[string]struct {
		caller, bound string
		roles         []string
		exists        bool
		forbidden     bool
	}{
		"missing contact is left to invitus":          {caller: roleGateMemberUserID, bound: "someone", roles: excluded},
		"plain member, unbound contact":               {caller: roleGateMemberUserID, roles: member, exists: true},
		"plain member, own contact":                   {caller: roleGateMemberUserID, bound: roleGateMemberUserID, roles: member, exists: true},
		"plain member, another user's contact":        {caller: roleGateMemberUserID, bound: "someone", roles: member, exists: true, forbidden: true},
		"plain member, excluded on the brief only":    {caller: roleGateMemberUserID, roles: excluded, exists: true, forbidden: true},
		"manager, another user's excluded contact":    {caller: roleGateOwnerUserID, bound: "someone", roles: excluded, exists: true},
		"caller outside the space, unbound contact":   {caller: "stranger", roles: member, exists: true},
		"caller outside the space, another's contact": {caller: "stranger", bound: "someone", roles: member, exists: true, forbidden: true},
	} {
		t.Run(name, func(t *testing.T) {
			err := AuthorizeInviteToContact(inviteGateParams(t, tc.caller, "targetc", tc.bound, tc.roles, tc.exists))
			if tc.forbidden {
				require.ErrorIs(t, err, facade.ErrForbidden)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestRefuseInviteClaimOntoEndedMembership(t *testing.T) {
	for _, role := range []string{const4contactus.SpaceMemberRoleExcluded, const4contactus.SpaceMemberRoleExMember} {
		params := inviteGateParams(t, "claimant", "targetc", "claimant", []string{const4contactus.SpaceMemberRoleMember}, true)
		params.Contact.Data.Roles = append(params.Contact.Data.Roles, role)
		require.ErrorIs(t, RefuseInviteClaimOntoEndedMembership(params.ContactusSpaceWorkerParams, params.Contact), facade.ErrForbidden, role)
	}
	params := inviteGateParams(t, "claimant", "targetc", "claimant", []string{const4contactus.SpaceMemberRoleMember}, true)
	require.NoError(t, RefuseInviteClaimOntoEndedMembership(params.ContactusSpaceWorkerParams, params.Contact))
	params = inviteGateParams(t, "claimant", "targetc", "claimant", nil, false)
	require.NoError(t, RefuseInviteClaimOntoEndedMembership(params.ContactusSpaceWorkerParams, params.Contact), "a missing contact is left to invitus")
}
