package authority4contactus

import (
	"testing"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/stretchr/testify/require"
)

const (
	member = const4contactus.SpaceMemberRoleMember
	owner  = const4contactus.SpaceMemberRoleOwner
	admin  = const4contactus.SpaceMemberRoleAdmin
)

func addBrief(module dal4contactus.ContactusSpaceEntry, id, userID string, roles ...string) {
	brief := &briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson}
	brief.UserID, brief.Roles = userID, roles
	module.Data.AddContact(id, brief)
}

func contactOf(id, userID string) *dal4contactus.ContactEntry {
	contact := dal4contactus.NewContactEntry("space1", id)
	contact.Data.UserID = userID
	return &contact
}

func TestBinding(t *testing.T) {
	module := dal4contactus.NewContactusSpaceEntry("space1")
	addBrief(module, "split", "b")
	split := BindingOf(module.Data, *contactOf("split", "a"))
	require.Equal(t, []string{"a", "b"}, split.UserIDs())
	require.True(t, split.IsBound())
	require.False(t, split.OwnedBy("a"))
	require.True(t, split.NamesAnotherUser("a"))

	own := BindingOf(module.Data, *contactOf("nobrief", "a"))
	require.Equal(t, []string{"a"}, own.UserIDs())
	require.True(t, own.OwnedBy("a"))
	require.False(t, own.OwnedBy(""))
	require.False(t, own.NamesAnotherUser("a"))

	addBrief(module, "same", "a")
	require.Equal(t, []string{"a"}, BindingOf(module.Data, *contactOf("same", "a")).UserIDs())
	require.False(t, BindingOf(module.Data, *contactOf("nobody", "")).IsBound())
}

// The least-authority order: no elevated role first, then no management
// authority, then by id; a brief holding excluded counts as none.
func TestContactIDsBoundToUser_LeastAuthorityFirst(t *testing.T) {
	module := dal4contactus.NewContactusSpaceEntry("space1")
	addBrief(module, "z", "u", member)
	addBrief(module, "a", "u", member)
	addBrief(module, "contrib", "u", member, const4contactus.SpaceMemberRoleContributor)
	addBrief(module, "owner", "u", member, owner)
	addBrief(module, "excludedowner", "u", owner, const4contactus.SpaceMemberRoleExcluded)
	addBrief(module, "unbound", "", member)
	addBrief(module, "spectator", "u", "spectator")
	require.Equal(t, []string{"excludedowner", "spectator", "a", "z", "contrib", "owner"}, ContactIDsBoundToUser(module.Data, "u"))
	require.Nil(t, ContactIDsBoundToUser(module.Data, ""))
	require.Zero(t, compareFalseFirst(true, true))
	require.Equal(t, 1, compareFalseFirst(true, false))
}

func TestEndedRoles(t *testing.T) {
	require.True(t, HoldsEndedRole([]string{member, const4contactus.SpaceMemberRoleExMember}))
	require.False(t, HoldsEndedRole([]string{member}))
	require.True(t, IsEndedRole(const4contactus.SpaceMemberRoleExcluded))
	require.False(t, IsEndedRole(member))
}

func TestResolveCaller(t *testing.T) {
	t.Run("no contact", func(t *testing.T) {
		caller := ResolveCaller(dal4contactus.NewContactusSpaceEntry("space1").Data, "u", nil)
		require.Equal(t, Caller{}, caller)
		require.Empty(t, caller.ContactID())
		require.Nil(t, caller.Roles())
		require.False(t, caller.CanManage() || caller.IsElevated() || caller.IsMember() || caller.Ended() || caller.TargetIsCaller())
	})
	t.Run("an owner", func(t *testing.T) {
		module := dal4contactus.NewContactusSpaceEntry("space1")
		addBrief(module, "c", "u", member, owner)
		caller := ResolveCaller(module.Data, "u", nil)
		require.Equal(t, "c", caller.ContactID())
		require.Equal(t, []string{member, owner}, caller.Roles())
		caller.Roles()[0] = "changed"
		require.True(t, caller.HasRole(member), "Roles returns a copy")
		require.True(t, caller.CanManage())
		require.True(t, caller.IsElevated())
		require.True(t, caller.IsMember())
		require.False(t, caller.Ended())
	})
	t.Run("an excluded admin confers nothing", func(t *testing.T) {
		module := dal4contactus.NewContactusSpaceEntry("space1")
		addBrief(module, "c", "u", member, admin, const4contactus.SpaceMemberRoleExcluded)
		caller := ResolveCaller(module.Data, "u", nil)
		require.Nil(t, caller.Roles())
		require.True(t, caller.Ended())
		require.False(t, caller.IsMember() || caller.CanManage())
	})
	t.Run("a target the caller owns by its document only joins the caller's contacts", func(t *testing.T) {
		module := dal4contactus.NewContactusSpaceEntry("space1")
		addBrief(module, "own", "u", member, admin)
		addBrief(module, "docOnly", "", member)
		caller := ResolveCaller(module.Data, "u", contactOf("docOnly", "u"))
		require.True(t, caller.TargetIsCaller())
		require.Equal(t, "docOnly", caller.ContactID(), "the least authority of the caller's contacts")
	})
	t.Run("a target naming another user adds nothing, even when its brief names the caller", func(t *testing.T) {
		module := dal4contactus.NewContactusSpaceEntry("space1")
		addBrief(module, "split", "u", member, owner)
		caller := ResolveCaller(module.Data, "u", contactOf("split", "other"))
		require.False(t, caller.TargetIsCaller())
		require.Empty(t, caller.ContactID())
	})
}
