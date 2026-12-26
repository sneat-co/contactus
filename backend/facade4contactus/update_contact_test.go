package facade4contactus

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// The cast for the role-write gate. Every one of these contacts is a real
// contact of the same space, so every one of them passes the ONLY
// authorisation update_contact used to have: space membership.
const (
	roleGateOwnerUserID     = "owneruser"
	roleGateOwnerContactID  = "ownercontact"
	roleGateMemberUserID    = "memberuser"
	roleGateMemberContactID = "membercontact"
	roleGateOtherContactID  = "othercontact"
)

// newRoleGateFixture seeds a group space with an owner, an ordinary member and
// a third contact bound to nobody, then wires facade.GetSneatDB to it.
//
// Deliberately a REAL dalgo memory DB driven through the REAL UpdateContact
// facade and its real worker chain (RunContactWorker ->
// RunContactusSpaceWorker -> authorizeSpaceAccess). A mocked backend here
// would prove nothing about the gate, because the hole IS in what that chain
// does and does not check.
func newRoleGateFixture(t *testing.T) (context.Context, dal.DB) {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()
	now := time.Now()

	space := dbo4spaceus.NewSpaceEntry(testSpaceID)
	space.Data.Type = coretypes.SpaceTypeGroup
	space.Data.Title = "A venue"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = roleGateOwnerUserID
	space.Data.IncreaseVersion(now, roleGateOwnerUserID)
	space.Data.UserIDs = []string{roleGateOwnerUserID, roleGateMemberUserID}
	require.NoError(t, space.Data.Validate())

	newBrief := func(name, userID string, roles ...string) *briefs4contactus.ContactBrief {
		brief := &briefs4contactus.ContactBrief{
			Type:     briefs4contactus.ContactTypePerson,
			Gender:   dbmodels.GenderUnknown,
			AgeGroup: dbmodels.AgeGroupAdult,
			Names:    &person.NameFields{FirstName: name},
		}
		brief.UserID = userID
		brief.Joined = userID != ""
		brief.Roles = roles
		return brief
	}

	ownerBrief := newBrief("Owner", roleGateOwnerUserID,
		const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner)
	memberBrief := newBrief("Member", roleGateMemberUserID, const4contactus.SpaceMemberRoleMember)
	otherBrief := newBrief("Other", "", const4contactus.SpaceMemberRoleMember)

	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	module.Data.AddContact(roleGateOwnerContactID, ownerBrief)
	module.Data.AddContact(roleGateMemberContactID, memberBrief)
	module.Data.AddContact(roleGateOtherContactID, otherBrief)
	module.Data.UserIDs = []string{roleGateOwnerUserID, roleGateMemberUserID}
	require.NoError(t, module.Data.Validate())

	records := []record.Record{space.Record, module.Record}
	for contactID, brief := range map[string]*briefs4contactus.ContactBrief{
		roleGateOwnerContactID:  ownerBrief,
		roleGateMemberContactID: memberBrief,
		roleGateOtherContactID:  otherBrief,
	} {
		contact := dal4contactus.NewContactEntry(testSpaceID, contactID)
		contact.Data.ContactBrief = *brief
		contact.Data.Status = dbmodels.StatusActive
		contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		contact.Data.CreatedAt = now
		contact.Data.CreatedBy = roleGateOwnerUserID
		contact.Data.CountryID = with.UnknownCountryID
		require.NoError(t, contact.Data.Validate())
		records = append(records, contact.Record)
	}

	require.NoError(t, db.RunReadwriteTransaction(context.Background(),
		func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.InsertMulti(ctx, records)
		}))
	return facade.WithSneatDB(context.Background(), db), db
}

func setRolesRequest(contactID string, add, remove []string) dto4contactus.UpdateContactRequest {
	return dto4contactus.UpdateContactRequest{
		ContactRequest: dto4contactus.ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			ContactID:    contactID,
		},
		Roles: &dto4contactus.SetRolesRequest{Add: add, Remove: remove},
	}
}

func readRoleGateContact(t *testing.T, db dal.DB, contactID string) dal4contactus.ContactEntry {
	t.Helper()
	contact := dal4contactus.NewContactEntry(testSpaceID, contactID)
	require.NoError(t, db.Get(context.Background(), contact.Record))
	return contact
}

func readRoleGateBriefRoles(t *testing.T, db dal.DB, contactID string) []string {
	t.Helper()
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(context.Background(), module.Record))
	brief := module.Data.GetContactBriefByContactID(contactID)
	require.NotNil(t, brief)
	return brief.Roles
}

// TestUpdateContactRefusesSelfElevation is review finding 2, driven exactly as
// the reviewer reproduced it:
//
//	POST /v0/contactus/update_contact
//	{"contactID":"<own>","roles":{"add":["owner"]}}
//
// SetRolesRequest.Validate only rejects add-remove overlap and removing
// "member" -- no allow-list, no authority check. updateContactRoles appended
// the strings blindly, and update_contact wrote them to the contact document
// AND to contacts.<id>.roles in the space module. Authorisation was
// RunContactWorker -> RunContactusSpaceWorker -> authorizeSpaceAccess, i.e.
// SPACE MEMBERSHIP ONLY, with no check that the target contact is not the
// caller's own.
//
// contacts.<id>.roles is precisely the field the invite role cap reads back as
// the caller's authority (facade4invitus.validateGrantableMemberRole). So the
// cap added by PR #188 was one HTTP call deep: add "owner" here, then mint an
// owner-granting invite and claim it from a second account.
func TestUpdateContactRefusesSelfElevation(t *testing.T) {
	for _, role := range []string{
		const4contactus.SpaceMemberRoleOwner,
		const4contactus.SpaceMemberRoleAdmin,
		const4contactus.SpaceMemberRoleCreator,
	} {
		t.Run("member adds "+role+" to their own contact", func(t *testing.T) {
			ctx, db := newRoleGateFixture(t)

			_, _, _, err := UpdateContact(userCtx(ctx, roleGateMemberUserID),
				setRolesRequest(roleGateMemberContactID, []string{role}, nil))

			require.Error(t, err,
				"BUG: an ordinary member elevated their own contact to %q -- this is the input the invite role cap reads", role)
			assert.ErrorIs(t, err, facade.ErrForbidden,
				"a policy refusal must be 403, not 401 (signs the SPA out) or 500")

			// Nothing may be persisted -- neither on the contact document nor
			// on the brief the cap actually reads.
			assert.NotContains(t, readRoleGateContact(t, db, roleGateMemberContactID).Data.Roles, role)
			assert.NotContains(t, readRoleGateBriefRoles(t, db, roleGateMemberContactID), role,
				"contacts.<id>.roles is what facade4invitus reads as the caller's authority")
		})
	}

	t.Run("even an owner may not re-elevate their own contact", func(t *testing.T) {
		// Refused unconditionally. An owner gains nothing from the write, and
		// keeping the rule absolute removes a whole class of confused-deputy
		// reasoning about who may self-grant what.
		ctx, _ := newRoleGateFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(roleGateOwnerContactID, []string{const4contactus.SpaceMemberRoleAdmin}, nil))
		require.Error(t, err)
		assert.ErrorIs(t, err, facade.ErrForbidden)
	})
}

// TestUpdateContactRefusesElevationByNonElevatedCaller covers promoting SOMEONE
// ELSE, and the mirror hole: an ordinary member stripping "owner" off the
// founder is a hostile takeover, not an edit.
func TestUpdateContactRefusesElevationByNonElevatedCaller(t *testing.T) {
	t.Run("member promotes another contact", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateMemberUserID),
			setRolesRequest(roleGateOtherContactID, []string{const4contactus.SpaceMemberRoleOwner}, nil))
		require.Error(t, err)
		assert.ErrorIs(t, err, facade.ErrForbidden)
		assert.NotContains(t, readRoleGateBriefRoles(t, db, roleGateOtherContactID),
			const4contactus.SpaceMemberRoleOwner)
	})

	t.Run("member demotes the owner", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateMemberUserID),
			setRolesRequest(roleGateOwnerContactID, nil, []string{const4contactus.SpaceMemberRoleOwner}))
		require.Error(t, err)
		assert.ErrorIs(t, err, facade.ErrForbidden)
		assert.Contains(t, readRoleGateBriefRoles(t, db, roleGateOwnerContactID),
			const4contactus.SpaceMemberRoleOwner, "the owner must still be an owner")
	})
}

// TestUpdateContactAllowsOwnerGrants pins the legitimate path: the gate must
// refuse escalation without disabling administration.
func TestUpdateContactAllowsOwnerGrants(t *testing.T) {
	t.Run("owner promotes another contact", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(roleGateOtherContactID, []string{const4contactus.SpaceMemberRoleAdmin}, nil))
		require.NoError(t, err)
		assert.Contains(t, readRoleGateContact(t, db, roleGateOtherContactID).Data.Roles,
			const4contactus.SpaceMemberRoleAdmin)
		assert.Contains(t, readRoleGateBriefRoles(t, db, roleGateOtherContactID),
			const4contactus.SpaceMemberRoleAdmin)
	})

	t.Run("owner steps down from their own contact", func(t *testing.T) {
		// Self-REMOVAL is not elevation, and is reachable only by a caller who
		// is already elevated. Another owner must remain, so there is one here.
		ctx, db := newRoleGateFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(roleGateMemberContactID, []string{const4contactus.SpaceMemberRoleOwner}, nil))
		require.NoError(t, err)
		_, _, _, err = UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(roleGateOwnerContactID, nil, []string{const4contactus.SpaceMemberRoleOwner}))
		require.NoError(t, err)
		assert.NotContains(t, readRoleGateBriefRoles(t, db, roleGateOwnerContactID),
			const4contactus.SpaceMemberRoleOwner)
	})
}

// TestUpdateContactKeepsOrdinaryVocabularyWritable is the COMPATIBILITY
// contract, and the reason this gate is not simply the invite cap reused.
//
// The invite cap fails CLOSED (every role outside member/customer/owner/admin/
// creator is refused) because no production caller sets an invite's memberRole
// at all, so refusing costs nothing. This surface is in active use across the
// fleet: failing closed here would break live features, including the schoolus
// stream's group membership, which rides this same roles array under a
// reserved "group:" prefix and is a NON-elevated vocabulary.
func TestUpdateContactKeepsOrdinaryVocabularyWritable(t *testing.T) {
	// NB `contributor` was here until core-modules v0.67.0. It is now
	// authority-conferring for direct writes -- see
	// TestContributorIsNoLongerOrdinaryVocabulary below for why.
	ordinary := []string{
		const4contactus.SpaceMemberRoleSpectator,
		"group:7a",
		"some-product-specific-role",
	}

	t.Run("a member writes them to another contact", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateMemberUserID),
			setRolesRequest(roleGateOtherContactID, ordinary, nil))
		require.NoError(t, err, "the ordinary vocabulary must stay writable by any member")
		roles := readRoleGateBriefRoles(t, db, roleGateOtherContactID)
		for _, role := range ordinary {
			assert.Contains(t, roles, role)
		}
	})

	t.Run("a member writes them to their OWN contact", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateMemberUserID),
			setRolesRequest(roleGateMemberContactID, []string{"group:7a"}, nil))
		require.NoError(t, err,
			"the self-write rule is about ELEVATION only -- group membership is not elevation")
		assert.Contains(t, readRoleGateBriefRoles(t, db, roleGateMemberContactID), "group:7a")
	})

	t.Run("a member removes them", func(t *testing.T) {
		// Removal of a non-elevated role is ungated, exactly as before. (The
		// one role removal the DTO itself refuses is "member" — see
		// SetRolesRequest.Validate, which routes that to remove_space_member —
		// so it is not the role to exercise removal with here.)
		ctx, db := newRoleGateFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateMemberUserID),
			setRolesRequest(roleGateOtherContactID, []string{"group:7a"}, nil))
		require.NoError(t, err)
		_, _, _, err = UpdateContact(userCtx(ctx, roleGateMemberUserID),
			setRolesRequest(roleGateOtherContactID, nil, []string{"group:7a"}))
		require.NoError(t, err)
		assert.NotContains(t, readRoleGateBriefRoles(t, db, roleGateOtherContactID), "group:7a")
	})
}

// TestUpdateContactNonRoleFieldsUnaffected proves the gate is scoped to the
// roles field: an update that carries no roles at all must never consult it.
func TestUpdateContactNonRoleFieldsUnaffected(t *testing.T) {
	ctx, db := newRoleGateFixture(t)
	_, _, _, err := UpdateContact(userCtx(ctx, roleGateMemberUserID),
		dto4contactus.UpdateContactRequest{
			ContactRequest: dto4contactus.ContactRequest{
				SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
				ContactID:    roleGateOtherContactID,
			},
			Names: &person.NameFields{FirstName: "Renamed"},
		})
	require.NoError(t, err)
	require.Equal(t, "Renamed", readRoleGateContact(t, db, roleGateOtherContactID).Data.Names.FirstName)
}

// TestContributorIsNoLongerOrdinaryVocabulary pins a DELIBERATE behaviour
// change made in core-modules v0.67.0, and the reason for it.
//
// canManageMembership counts a contributor as someone who may manage the
// space's membership, and EnsureSpaceMember honours request.Owner -- so a
// contributor can mint owners. Meanwhile the write gate placed `contributor` in
// the ordinary vocabulary, which any member may write to their OWN contact. A
// member could therefore self-appoint into membership management through a
// write this gate deliberately permitted: two tables disagreeing, which is
// exactly the drift the shared policy exists to prevent.
//
// Resolution is one table. canManageMembership now consumes
// facade4invitus.HasSpaceManagementAuthority instead of keeping its own list,
// and that table -- AuthorityConferringSpaceMemberRoles -- includes contributor.
func TestContributorIsNoLongerOrdinaryVocabulary(t *testing.T) {
	t.Run("a member may not self-add contributor", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateMemberUserID),
			setRolesRequest(roleGateMemberContactID, []string{const4contactus.SpaceMemberRoleContributor}, nil))
		require.Error(t, err, "self-appointing into membership management must be refused")
		assert.ErrorIs(t, err, facade.ErrForbidden)
		assert.NotContains(t, readRoleGateBriefRoles(t, db, roleGateMemberContactID),
			const4contactus.SpaceMemberRoleContributor)
	})

	t.Run("a member may not grant contributor to another contact", func(t *testing.T) {
		ctx, _ := newRoleGateFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateMemberUserID),
			setRolesRequest(roleGateOtherContactID, []string{const4contactus.SpaceMemberRoleContributor}, nil))
		require.Error(t, err)
		assert.ErrorIs(t, err, facade.ErrForbidden)
	})

	t.Run("an owner may still grant contributor", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(roleGateOtherContactID, []string{const4contactus.SpaceMemberRoleContributor}, nil))
		require.NoError(t, err, "administration must keep working")
		assert.Contains(t, readRoleGateBriefRoles(t, db, roleGateOtherContactID),
			const4contactus.SpaceMemberRoleContributor)
	})
}
