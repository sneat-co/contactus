package facade4contactus

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestPublicContactWritersReserveScopedRole(t *testing.T) {
	const role = "server_review_role"
	require.NoError(t, facade4invitus.RegisterServerAssignedSpaceRole(testSpaceID, role))
	ctx, _ := newRoleGateFixture(t)
	actor := userCtx(ctx, roleGateOwnerUserID)
	for _, nested := range []bool{false, true} {
		req := createContactRequestWithRoles(role)
		if nested {
			req.Roles = nil
			req.Person.Roles = []string{role}
		}
		_, err := CreateContact(actor, false, req)
		require.ErrorIs(t, err, facade.ErrForbidden)
	}
	for _, request := range []struct{ add, remove []string }{{add: []string{role}}, {remove: []string{role}}} {
		_, _, _, err := UpdateContact(actor, setRolesRequest(roleGateMemberContactID, request.add, request.remove))
		require.ErrorIs(t, err, facade.ErrForbidden)
	}
}

func TestProtectedMembershipCannotBeRepairedByPublicRoles(t *testing.T) {
	const role = "server_enrollment"
	require.NoError(t, facade4invitus.RegisterServerAssignedSpaceRole(testSpaceID, role))
	ctx, db := newMembershipFixture(t, true)
	actor := userCtx(ctx, membershipManagerID)
	req := membershipRequest(dto4contactus.SpaceMembershipByManager, membershipTargetID)
	contact := dal4contactus.NewContactEntry(testSpaceID, membershipContactID)
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	user := dbo4userus.NewUserEntry(membershipTargetID)
	field := func(key *record.Key, path []string, value any) {
		t.Helper()
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, key, []update.Update{update.ByFieldPath(path, value)})
		}))
	}
	cr := []string{"roles"}
	mr := []string{"contacts", membershipContactID, "roles"}
	ur := []string{"spaces", string(testSpaceID), "roles"}
	held := []string{"member", role}
	field(dbo4spaceus.NewSpaceEntry(testSpaceID).Key, []string{"lifecycleEpoch"}, "0123456789abcdef0123456789abcdef")
	field(contact.Key, cr, held)
	require.ErrorIs(t, EnsureSpaceMember(actor, req), facade.ErrForbidden)
	field(contact.Key, cr, []string{})
	require.NoError(t, EnsureSpaceMember(actor, req))
	field(user.Key, ur, held)
	require.ErrorIs(t, EnsureSpaceMember(actor, req), facade.ErrForbidden)
	field(contact.Key, cr, held)
	require.ErrorIs(t, EnsureSpaceMember(actor, req), facade.ErrForbidden)
	_, _, _, err := UpdateContact(actor, setRolesRequest(membershipContactID, []string{"volunteer"}, nil))
	require.ErrorIs(t, err, facade.ErrForbidden)
	field(module.Key, mr, held)
	require.NoError(t, EnsureSpaceMember(actor, req))
	field(user.Key, []string{"spaces", string(testSpaceID), "status"}, "archived")
	require.ErrorIs(t, EnsureSpaceMember(actor, req), facade.ErrForbidden)
	field(user.Key, []string{"spaces", string(testSpaceID), "status"}, "active")
	field(contact.Key, []string{"status"}, "archived")
	require.Error(t, EnsureSpaceMember(actor, req))
}
