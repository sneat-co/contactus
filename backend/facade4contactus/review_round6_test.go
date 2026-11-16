package facade4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/require"
)

// Regression tests of the Fable review of round 5 (blockers 1 and 2, minor
// 3). Each asserts what the invariants of user_binding.go promise; each
// failed at a627a6f9, the head that review read.

const excl = const4contactus.SpaceMemberRoleExcluded

// userBriefRolesOf returns the roles of userID's brief of the test space, or
// nil when the user record has none (the membership ended).
func userBriefRolesOf(t *testing.T, db dal.DB, userID string) []string {
	t.Helper()
	if brief := readUserRecord(t, db, userID).Data.GetUserSpaceInfoByID(testSpaceID); brief != nil {
		return brief.Roles
	}
	return nil
}

func review6Run(t *testing.T, db dal.DB, caller string, act func(ctx facade.ContextWithUser) error) error {
	t.Helper()
	return act(userCtx(facade.WithSneatDB(context.Background(), db), caller))
}

// F1: evicted user whose "excluded" sits on the BRIEF only (the drift
// holdsEndedMembershipRole exists for), still listed (old data). They add a
// product role to their own contact: classified lowersMembership, allowed for
// the contact's own user; the brief's roles are then overwritten with the
// document's, which erases "excluded".
func TestReview6_EvictedUserCannotEraseABriefOnlyExcludedWithAProductRole(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, []string{"ev"}, driftedContact{id: "evc", docUser: "ev", briefUser: "ev",
		roles: memberAnd(), briefRoles: memberAnd(excl)})
	seedUserRecord(t, db, "ev", "evc")
	require.True(t, holdsEndedMembershipRole(readContactsModule(t, db).Data, readRoleGateContact(t, db, "evc")), "seed: evicted")

	err := review6Run(t, db, "ev", setRoles("evc", []string{"group:7a"}, nil))
	t.Logf("update_contact add group:7a by the evicted user: err=%v", err)
	module := readContactsModule(t, db)
	t.Logf("brief roles after: %v; document roles after: %v; user brief roles: %v",
		module.Data.Contacts["evc"].Roles, readRoleGateContact(t, db, "evc").Data.Roles,
		userBriefRolesOf(t, db, "ev"))
	require.Contains(t, module.Data.Contacts["evc"].Roles, excl, "the eviction must survive a non-manager's write")
}

// F2: same drift on an UNBOUND contact, a plain member is the caller; then
// the plain member may invite onto it.
func TestReview6_PlainMemberCannotEraseABriefOnlyExcludedOfAnUnboundContact(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, nil, driftedContact{id: "unbex", roles: memberAnd(), briefRoles: memberAnd(excl)})
	require.ErrorIs(t, review6Run(t, db, roleGateMemberUserID, authorizeInvite("unbex")), facade.ErrForbidden, "seed: invite refused")

	err := review6Run(t, db, roleGateMemberUserID, setRoles("unbex", []string{"group:7a"}, nil))
	t.Logf("update_contact add group:7a by a plain member: err=%v", err)
	t.Logf("brief roles after: %v", readContactsModule(t, db).Data.Contacts["unbex"].Roles)
	inviteErr := review6Run(t, db, roleGateMemberUserID, authorizeInvite("unbex"))
	t.Logf("invite gate for the plain member afterwards: err=%v", inviteErr)
	require.Contains(t, readContactsModule(t, db).Data.Contacts["unbex"].Roles, excl)
	require.ErrorIs(t, inviteErr, facade.ErrForbidden)
}

// F3: invariant 3 on create_contact. An admin excluded in old data
// ([member admin excluded], still listed) creates an unbound contact carrying
// owner.
func TestReview6_ExcludedAdminCannotCreateAnOwnerContact(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, []string{"exadm"}, driftedContact{id: "exadmc", docUser: "exadm", briefUser: "exadm",
		roles: memberAnd(roleAdmin, excl)})
	contact, err := CreateContact(userCtx(facade.WithSneatDB(context.Background(), db), "exadm"), false,
		createPersonRequest("", const4contactus.SpaceMemberRoleOwner))
	t.Logf("create_contact person.roles=[owner] by an excluded admin: err=%v", err)
	if err == nil {
		t.Logf("created contact %s roles=%v; brief roles=%v", contact.ID, contact.Data.Roles,
			readContactsModule(t, db).Data.Contacts[contact.ID].Roles)
	}
	require.ErrorIs(t, err, facade.ErrForbidden)
}

// F4: invariant 2, "ending strips authority roles whether or not the contact
// is bound", on update_contact adding excluded to an UNBOUND owner contact.
func TestReview6_ExcludingAnUnboundOwnerContactStripsOwner(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, nil, driftedContact{id: attackCoHost, roles: memberOwner()})
	require.NoError(t, review6Run(t, db, roleGateOwnerUserID, setRoles(attackCoHost, []string{excl}, nil)))
	t.Logf("document roles after: %v; brief roles after: %v", readRoleGateContact(t, db, attackCoHost).Data.Roles,
		readContactsModule(t, db).Data.Contacts[attackCoHost].Roles)
	requireNoAuthorityAnywhere(attackCoHost)(t, db)
}

// F5: a plain member adds excluded to an unbound contact holding no
// authority role: no authority needed (invariant 1), as before.
func TestReview6_PlainMemberMayExcludeAnUnboundContactWithoutAuthority(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	err := review6Run(t, db, roleGateMemberUserID, setRoles(roleGateOtherContactID, []string{excl}, nil))
	t.Logf("plain member adds excluded to an unbound contact: err=%v roles=%v", err, readRoleGateContact(t, db, roleGateOtherContactID).Data.Roles)
	require.NoError(t, err, "an unbound contact holding no authority role is lowered without authority (invariant 1)")
	require.Contains(t, readRoleGateContact(t, db, roleGateOtherContactID).Data.Roles, excl)
}

// F1b: the evicted user was an admin; the erased brief makes them an admin
// again, and they evict a member.
func TestReview6_EvictedAdminCannotRegainAdminWithAProductRole(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, []string{"ev"}, driftedContact{id: "evc", docUser: "ev", briefUser: "ev",
		roles: memberAnd(roleAdmin), briefRoles: memberAnd(roleAdmin, excl)})
	seedUserRecord(t, db, "ev", "evc")
	require.ErrorIs(t, review6Run(t, db, "ev", removeMember(roleGateMemberContactID)), facade.ErrForbidden, "seed: no authority while excluded")
	t.Logf("add product role: err=%v", review6Run(t, db, "ev", setRoles("evc", []string{"group:7a"}, nil)))
	t.Logf("brief roles: %v; user brief roles: %v", readContactsModule(t, db).Data.Contacts["evc"].Roles,
		userBriefRolesOf(t, db, "ev"))
	err := review6Run(t, db, "ev", removeMember(roleGateMemberContactID))
	t.Logf("remove_space_member of another member by the evicted admin: err=%v; space.userIDs=%v", err, readSpaceUserIDs(t, db))
	// The product-role write now runs the ending routine (the brief says the
	// membership ended), so the evicted admin is no longer listed and the
	// Space worker refuses them before any gate: 401 instead of 403, the
	// attack stopped earlier.
	require.True(t, errors.Is(err, facade.ErrForbidden) || errors.Is(err, facade.ErrUnauthorized), "%v", err)
	require.Contains(t, readSpaceUserIDs(t, db), roleGateMemberUserID, "the member stays")
	require.NotContains(t, readSpaceUserIDs(t, db), "ev", "the evicted admin's ended membership took effect")
}

// F6: document holds admin, brief does not (BRIEF_ROLES_DRIFT). The plain
// member (by brief and user brief) adds a product role to their own contact.
func TestReview6_PlainMemberCannotGainADocumentOnlyAdmin(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, []string{"dr"}, driftedContact{id: "drc", docUser: "dr", briefUser: "dr",
		roles: memberAnd(roleAdmin), briefRoles: memberAnd()})
	seedUserRecord(t, db, "dr", "drc")
	t.Logf("user brief roles before: %v", userBriefRolesOf(t, db, "dr"))
	require.ErrorIs(t, review6Run(t, db, "dr", removeMember(roleGateMemberContactID)), facade.ErrForbidden, "seed: a plain member")
	t.Logf("add product role: err=%v", review6Run(t, db, "dr", setRoles("drc", []string{"group:7a"}, nil)))
	t.Logf("brief roles: %v; user brief roles: %v", readContactsModule(t, db).Data.Contacts["drc"].Roles,
		userBriefRolesOf(t, db, "dr"))
	require.NotContains(t, readContactsModule(t, db).Data.Contacts["drc"].Roles, roleAdmin)
}

// Fable review round 5, minor 4: a membership ended by "no Space role left"
// (a manager removed the member's last Space role) must not be taken back by
// the user without a manager. Reproduced here by self-join (it re-admitted
// the user as member at a627a6f9). The end is now recorded as ex-member, so
// every admission gate refuses it: self-join here, and a pending invite's
// claim (contactusext TestInviteGates_EvictedUserCannotClaimAnInviteOntoTheirContact
// pins the ex-member refusal).
func TestReview6_MembershipEndedByNoSpaceRoleIsNotTakenBackBySelfJoin(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, []string{"nosr"}, driftedContact{id: "nosrc", docUser: "nosr", briefUser: "nosr",
		roles: []string{const4contactus.SpaceMemberRoleSpectator}})
	seedUserRecord(t, db, "nosr", "nosrc")
	require.NoError(t, review6Run(t, db, roleGateOwnerUserID,
		setRoles("nosrc", nil, []string{const4contactus.SpaceMemberRoleSpectator})))
	require.NotContains(t, readSpaceUserIDs(t, db), "nosr", "seed: the membership ended")

	err := review6Run(t, db, "nosr", func(ctx facade.ContextWithUser) error {
		return EnsureSpaceMember(ctx, dto4contactus.EnsureSpaceMemberRequest{
			ContactRequest: dto4contactus.ContactRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ContactID: "nosrc"},
			RequestID:      "rejoin", UserID: "nosr", Authorisation: dto4contactus.SpaceMembershipBySelfJoin,
		})
	})
	t.Logf("self-join after the end: err=%v; roles=%v", err, readRoleGateContact(t, db, "nosrc").Data.Roles)
	require.Error(t, err)
	require.NotContains(t, readSpaceUserIDs(t, db), "nosr", "the user is not re-admitted")
	require.Contains(t, readRoleGateContact(t, db, "nosrc").Data.Roles, const4contactus.SpaceMemberRoleExMember)
	require.Contains(t, readContactsModule(t, db).Data.Contacts["nosrc"].Roles, const4contactus.SpaceMemberRoleExMember)
}

// Fable review round 5, finding 6: ensure_space_member's request.Owner writes
// owner and contributor, so it follows the role-write rule: an elevated
// caller only, and onto their own contact only one who already holds owner.
func TestReview6_EnsureSpaceMemberOwnerNeedsAnElevatedCaller(t *testing.T) {
	setManagerRoles := func(t *testing.T, db dal.DB, roles ...string) {
		t.Helper()
		require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, dal4contactus.NewContactusSpaceEntry(testSpaceID).Key, []update.Update{
				update.ByFieldPath(update.FieldPath{"contacts", "managercontact", "roles"}, roles)})
		}))
	}
	t.Run("a contributor may not make a member an owner", func(t *testing.T) {
		ctx, db := newMembershipFixture(t, true)
		setManagerRoles(t, db, const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor)
		req := membershipRequest(dto4contactus.SpaceMembershipByManager, membershipTargetID)
		req.Owner = true
		require.ErrorIs(t, EnsureSpaceMember(userCtx(ctx, membershipManagerID), req), facade.ErrForbidden)
		require.NotContains(t, readMembershipContact(t, db).Data.Roles, const4contactus.SpaceMemberRoleOwner)
	})
	t.Run("an admin may not make themselves an owner", func(t *testing.T) {
		ctx, db := newMembershipFixture(t, true)
		setManagerRoles(t, db, const4contactus.SpaceMemberRoleMember, roleAdmin)
		req := membershipRequest(dto4contactus.SpaceMembershipByManager, membershipManagerID)
		req.Owner = true
		require.ErrorIs(t, EnsureSpaceMember(userCtx(ctx, membershipManagerID), req), facade4invitus.ErrCannotElevateOwnContact)
	})
	t.Run("the rule", func(t *testing.T) {
		require.ErrorIs(t, authorizeOwnerGrant(callerWithRoles(memberAnd(const4contactus.SpaceMemberRoleContributor)...), false), facade.ErrForbidden)
		require.ErrorIs(t, authorizeOwnerGrant(callerWithRoles(memberAnd(roleAdmin)...), true), facade4invitus.ErrCannotElevateOwnContact)
		require.NoError(t, authorizeOwnerGrant(callerWithRoles(memberAnd(roleAdmin)...), false))
		require.NoError(t, authorizeOwnerGrant(callerWithRoles(memberOwner()...), true), "an owner gains nothing")
	})
}

// Fable review round 5, item 13: on an active contact with no brief, a
// request that changes nothing writes no rebuilt brief and is not refused; one
// that changes something still needs a manager.
func TestReview6_NoChangeRequestOnABriefLessContactIsNotRefused(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, nil, driftedContact{id: "nobriefc", docUser: "gone", roles: memberAnd(), noBrief: true})
	err := review6Run(t, db, roleGateMemberUserID, func(ctx facade.ContextWithUser) error {
		_, _, _, err := UpdateContact(ctx, dto4contactus.UpdateContactRequest{
			ContactRequest: dto4contactus.ContactRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ContactID: "nobriefc"},
			Names:          readRoleGateContact(t, db, "nobriefc").Data.Names,
		})
		return err
	})
	require.NoError(t, err, "nothing changes, nothing is rebuilt")
	require.False(t, readModuleBrief(t, db, "nobriefc"))
	require.ErrorIs(t, review6Run(t, db, roleGateMemberUserID, renameContact("nobriefc")), facade.ErrForbidden)
	require.ErrorIs(t, review6Run(t, db, roleGateMemberUserID, setRoles("nobriefc", []string{"group:7a"}, nil)), facade.ErrForbidden)
}
