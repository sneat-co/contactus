package facade4contactus

import (
	"context"
	"testing"

	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/require"
)

// Carbon review M3 (round 2): a contact bound to a user whose own record has
// no brief of the Space -- a staff contact an owner created bound to a user
// before ensure_space_member ran, or one whose user record is missing --
// skipped every step of a membership end: no authority check, no role strip,
// no epoch rotation.

const staffUserID, staffContactID = "staffuser", "staffcontact"

// A manager ending such a membership strips the authority roles from the
// document and its brief and rotates the epoch, on every route.
func TestEndMembership_BoundContactWithoutUserBriefKeepsNoAuthority(t *testing.T) {
	for name, run := range endMembershipRoutes {
		t.Run(name, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			seedBriefBoundTo(t, db, staffUserID, staffContactID, const4contactus.SpaceMemberRoleMember, roleAdmin)
			before := readRoleGateContact(t, db, staffContactID).Data.ContactBase
			ctx := withCheckingDB(t, db, true)

			require.NoError(t, run(ctx, staffContactID))

			requireNoBoundAuthority(t, db, staffUserID)
			after := readRoleGateContact(t, db, staffContactID).Data.ContactBase
			require.False(t, facade4invitus.HasSpaceManagementAuthority(after.Roles), "document keeps %v", after.Roles)
			require.NotEqual(t, before.MembershipGeneration, after.MembershipGeneration, "membership epoch rotates")
			require.ElementsMatch(t, []string{roleGateOwnerUserID, roleGateMemberUserID}, readSpaceUserIDs(t, db))
		})
	}
}

// A plain member may not end it, nor change its roles at all.
func TestEndMembership_PlainMemberCannotTouchABoundContactWithoutUserBrief(t *testing.T) {
	routes := endMembershipRoutesAs(roleGateMemberUserID)
	routes["add an ordinary role"] = func(ctx context.Context, contactID string) error {
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateMemberUserID),
			setRolesRequest(contactID, []string{const4contactus.SpaceMemberRoleSpectator}, nil))
		return err
	}
	for name, run := range routes {
		t.Run(name, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			seedBriefBoundTo(t, db, staffUserID, staffContactID, const4contactus.SpaceMemberRoleMember, roleAdmin)
			writes := new(int)
			ctx := facade.WithSneatDB(context.Background(), writeCountingDB{DB: db, writes: writes})
			err := run(ctx, staffContactID)
			require.ErrorIs(t, err, facade.ErrForbidden)
			require.Zero(t, *writes)
			require.Equal(t, []string{const4contactus.SpaceMemberRoleMember, roleAdmin},
				readRoleGateContact(t, db, staffContactID).Data.Roles)
		})
	}
}

// A plain member may not change the roles of another user's bound contact
// either, even an ordinary role on a live member (owner rule 2026-11-16).
func TestUpdateContact_PlainMemberCannotChangeAnotherUsersRoles(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	writes := new(int)
	ctx := facade.WithSneatDB(context.Background(), writeCountingDB{DB: db, writes: writes})
	_, _, _, err := UpdateContact(userCtx(ctx, roleGateMemberUserID),
		setRolesRequest(roleGateOwnerContactID, []string{const4contactus.SpaceMemberRoleSpectator}, nil))
	require.ErrorIs(t, err, facade.ErrForbidden)
	require.Zero(t, *writes)
}

// Carbon review minor 8: a plain member deleting or archiving an UNBOUND
// contact whose child cascade reaches the owner's contact is refused: every
// contact of the cascade is authorised, not only the requested one.
func TestEndMembership_CascadeIsAuthorisedPerContact(t *testing.T) {
	for name, run := range endMembershipRoutesAs(roleGateMemberUserID) {
		if _, cascades := cascadeRoutes[name]; !cascades {
			continue
		}
		t.Run(name, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			relateAsChildren(t, db, roleGateOtherContactID, string(testSpaceID), roleGateOwnerContactID)
			writes := new(int)
			ctx := facade.WithSneatDB(context.Background(), writeCountingDB{DB: db, writes: writes})
			err := run(ctx, roleGateOtherContactID)
			require.ErrorIs(t, err, facade.ErrForbidden)
			require.Zero(t, *writes)
			require.NotNil(t, userBriefOf(t, db, roleGateOwnerUserID))
			require.Equal(t, []string{roleGateOwnerContactID}, contactsBoundTo(t, db, roleGateOwnerUserID))
		})
	}
}
