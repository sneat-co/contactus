package facade4contactus

import (
	"testing"

	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/stretchr/testify/require"
)

// The one role-write primitive: an existing copy takes the delta on its own
// roles; a new copy stands on both copies, authority only when both hold it.
func TestRoleWrite(t *testing.T) {
	member, owner := const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner
	w := roleWrite{grant: []string{member, "group:7a"}, revoke: []string{roleAdmin}}
	require.Equal(t, []string{"group:7b", member, "group:7a"}, w.onto(documentCopy, []string{roleAdmin, "group:7b"}))
	require.Equal(t, []string{owner, member}, w.onto(userBriefCopy, []string{owner}), "a user brief takes only user-space roles")
	require.Equal(t, []string{member}, w.ontoUserBrief([]string{owner}, []string{owner}, nil),
		"a user brief keeps authority only while both contact copies hold it")
	require.Equal(t, []string{owner, member}, w.ontoUserBrief([]string{owner}, []string{owner}, []string{owner}))
	require.Equal(t, []string{"group:7b", member, "group:7a"}, w.fresh(briefCopy, []string{owner, "group:7b"}, nil),
		"a new brief carries no authority its document alone holds")
	require.Equal(t, []string{owner, member}, roleWrite{}.fresh(userBriefCopy, []string{owner, member, "x"}, []string{owner}))
	require.Equal(t, []string{const4contactus.SpaceMemberRoleCreator, owner, member},
		CreatorRoles([]string{const4contactus.SpaceMemberRoleCreator, owner}))
	require.Equal(t, []string{member}, CreatorRoles([]string{member}))
}
