package facade4contactus

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// The archive fixture's own cast, seeded on top of newRoleGateFixture.
const (
	// archiveTargetContactID carries "member" plus a second role, so the tests
	// can tell "the member role was dropped" apart from "the roles array was
	// clobbered".
	archiveTargetContactID = "archivetarget"
	// archiveSiblingContactID is never touched by any archive call; it carries
	// the extension-owned brief field that a wholesale write would erase.
	archiveSiblingContactID = "archivesibling"
	// archiveRolelessContactID holds no roles at all.
	archiveRolelessContactID = "archiveroleless"
	// archiveSoleMemberContactID's ONLY role is "member" -- the majority
	// production shape, and the one whose roles array ends up empty.
	archiveSoleMemberContactID = "archivesolemember"
)

func archiveRequest(contactID string) dto4contactus.ContactRequest {
	return dto4contactus.ContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		ContactID:    contactID,
	}
}

// seedContactWithRoles inserts an active contact DOCUMENT carrying the given
// roles and folds its brief -- roles included -- into the contactus
// space-module record, the way create_contact does.
func seedContactWithRoles(t *testing.T, db dal.DB, contactID string, roles ...string) {
	t.Helper()
	now := time.Now()
	contact := dal4contactus.NewContactEntry(testSpaceID, contactID)
	contact.Data.Type = briefs4contactus.ContactTypePerson
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.Gender = dbmodels.GenderUnknown
	contact.Data.AgeGroup = dbmodels.AgeGroupAdult
	contact.Data.Names = &person.NameFields{FirstName: "Archivable"}
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.CountryID = with.UnknownCountryID
	contact.Data.CreatedAt = now
	contact.Data.CreatedBy = roleGateOwnerUserID
	contact.Data.Roles = roles
	require.NoError(t, contact.Data.Validate())
	insertContactAndBrief(t, db, contact, &contact.Data.ContactBrief)
}

// newArchiveFixture is newRoleGateFixture plus the three contacts the archive
// tests drive. The extension-owned brief field is planted LAST, because
// insertContactAndBrief persists the module record with a whole-record tx.Set
// that would drop a field no Go type in this repo models.
func newArchiveFixture(t *testing.T) (context.Context, dal.DB) {
	t.Helper()
	ctx, db := newRoleGateFixture(t)
	seedContactWithRoles(t, db, archiveTargetContactID,
		const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor)
	seedContactWithRoles(t, db, archiveSiblingContactID, const4contactus.SpaceMemberRoleMember)
	seedContactWithRoles(t, db, archiveRolelessContactID)
	seedContactWithRoles(t, db, archiveSoleMemberContactID, const4contactus.SpaceMemberRoleMember)
	writeExtensionOwnedBriefField(t, db, archiveSiblingContactID, map[string]any{"flag": true})
	return ctx, db
}

// readRawContactBrief returns one contact's brief out of the space-module
// record as a generic map, so an assertion can see fields the Go types do not
// model.
func readRawContactBrief(t *testing.T, db dal.DB, contactID string) map[string]any {
	t.Helper()
	raw := readRawContactusSpaceModule(t, db)
	contacts, ok := raw["contacts"].(map[string]any)
	require.True(t, ok, "the contactus space-module record has no contacts map: %#v", raw)
	brief, ok := contacts[contactID].(map[string]any)
	require.True(t, ok, "contact %q is missing from the contacts map: %#v", contactID, contacts)
	return brief
}

// requireSiblingExtensionFieldSurvives asserts the extension-owned
// contacts.<sibling>.ext field -- invisible to dbo4contactus.ContactusSpaceDbo,
// so silently dropped by any whole-record or whole-map write -- is still in
// storage.
func requireSiblingExtensionFieldSurvives(t *testing.T, db dal.DB) {
	t.Helper()
	raw := readRawContactusSpaceModule(t, db)
	contacts, ok := raw["contacts"].(map[string]any)
	require.True(t, ok, "the contactus space-module record has no contacts map: %#v", raw)
	sibling, ok := contacts[archiveSiblingContactID].(map[string]any)
	require.True(t, ok, "sibling contact %q is missing from the contacts map: %#v",
		archiveSiblingContactID, contacts)
	require.Contains(t, sibling, "ext",
		"the untouched sibling's extension-owned brief field (contacts.%s.ext) was erased: %#v",
		archiveSiblingContactID, sibling)
}

// requireArchived asserts contactID is archived and has left the contactus
// module record, as set_contacts_status archived leaves it.
func requireArchived(t *testing.T, db dal.DB, contactID string) {
	t.Helper()
	require.Equal(t, dbmodels.StatusArchived, readRoleGateContact(t, db, contactID).Data.Status)
	require.False(t, readContactsModule(t, db).Data.HasContact(contactID), "the archived contact keeps no brief")
}

// Carbon review B1 (round 3): archive_contact dropped the "member" role and
// kept the contact active with its brief, still bound to the user, in the
// module record -- the brief an invite can be aimed at -- while
// set_contacts_status archived removed it. archive_contact now IS
// set_contacts_status archived for one contact: the same stored state.
func TestArchiveContact_LeavesWhatSetContactsStatusArchivedLeaves(t *testing.T) {
	stored := func(archive func(ctx context.Context) error) (map[string]any, []string, dal4contactus.ContactEntry) {
		_, db := newArchiveFixture(t)
		require.NoError(t, archive(withCheckingDB(t, db, true)))
		raw := readRawContactusSpaceModule(t, db)
		contact := readRoleGateContact(t, db, archiveTargetContactID)
		requireSiblingExtensionFieldSurvives(t, db)
		return raw["contacts"].(map[string]any), readSpaceUserIDs(t, db), contact
	}
	archivedContacts, archivedUsers, archived := stored(func(ctx context.Context) error {
		return ArchiveContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(archiveTargetContactID))
	})
	statusContacts, statusUsers, byStatus := stored(func(ctx context.Context) error {
		return SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(archiveTargetContactID, dbmodels.StatusArchived))
	})
	require.NotContains(t, archivedContacts, archiveTargetContactID)
	require.Equal(t, statusContacts, archivedContacts)
	require.Equal(t, statusUsers, archivedUsers)
	require.Equal(t, dbmodels.StatusArchived, archived.Data.Status)
	require.Equal(t, byStatus.Data.Status, archived.Data.Status)
	require.Equal(t, byStatus.Data.Roles, archived.Data.Roles)
}

// An archive is refused, writing nothing, for a contact that does not exist.
func TestArchiveContact_MissingContactIsAnError(t *testing.T) {
	ctx, _ := newArchiveFixture(t)
	require.Error(t, ArchiveContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest("nosuchcontact")))
}

// TestArchiveContact_RefusesCrossUserArchiveByOrdinaryMember is the
// authorisation regression: an ordinary member may not archive the owner.
func TestArchiveContact_RefusesCrossUserArchiveByOrdinaryMember(t *testing.T) {
	ctx, db := newArchiveFixture(t)

	err := ArchiveContact(userCtx(ctx, roleGateMemberUserID), archiveRequest(roleGateOwnerContactID))

	require.ErrorIs(t, err, facade.ErrForbidden)
	require.Contains(t, readRoleGateBriefRoles(t, db, roleGateOwnerContactID), const4contactus.SpaceMemberRoleOwner)
	require.Equal(t, dbmodels.StatusActive, readRoleGateContact(t, db, roleGateOwnerContactID).Data.Status)
}

// The route's own gate covers an UNBOUND contact too: an ordinary member may
// not archive one (set_contacts_status gates only bound contacts).
func TestArchiveContact_RefusesUnboundContactToOrdinaryMember(t *testing.T) {
	ctx, db := newArchiveFixture(t)
	err := ArchiveContact(userCtx(ctx, roleGateMemberUserID), archiveRequest(archiveTargetContactID))
	require.ErrorIs(t, err, facade.ErrForbidden)
	require.Equal(t, dbmodels.StatusActive, readRoleGateContact(t, db, archiveTargetContactID).Data.Status)
}

// TestArchiveContact_AllowsMembershipManagerAndSelf pins the two ways past the
// gate, so it cannot be satisfied by refusing everything.
func TestArchiveContact_AllowsMembershipManagerAndSelf(t *testing.T) {
	t.Run("owner archives another member", func(t *testing.T) {
		ctx, db := newArchiveFixture(t)
		require.NoError(t, ArchiveContact(userCtx(ctx, roleGateOwnerUserID),
			archiveRequest(roleGateMemberContactID)))
		requireArchived(t, db, roleGateMemberContactID)
	})

	// The gate reads the SHARED authority table (canManageMembership ->
	// facade4invitus.HasSpaceManagementAuthority), not a local list of one
	// role, so a member promoted to admin or contributor through the real
	// UpdateContact facade passes it too.
	for _, role := range []string{const4contactus.SpaceMemberRoleAdmin, const4contactus.SpaceMemberRoleContributor} {
		t.Run(role+" archives another contact", func(t *testing.T) {
			ctx, db := newArchiveFixture(t)
			_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
				setRolesRequest(roleGateMemberContactID, []string{role}, nil))
			require.NoError(t, err, "seeding: owner grants %s to the member contact", role)
			require.NoError(t, ArchiveContact(userCtx(ctx, roleGateMemberUserID),
				archiveRequest(archiveTargetContactID)))
			requireArchived(t, db, archiveTargetContactID)
		})
	}

	// DOCUMENTS TODAY'S POLICY, and it is not obviously the desired one: a
	// contributor may archive the space OWNER, because canManageMembership asks
	// only "does the caller hold an authority-conferring role?" and never
	// compares the caller's standing with the target's. There is no role
	// hierarchy in the gate. That is a FOUNDER DECISION (listed in the PR as
	// open); if the answer is "no", this test is the one to invert, together
	// with the add side (ensure_space_member's by-manager branch).
	t.Run("contributor archives the owner - today's policy", func(t *testing.T) {
		ctx, db := newArchiveFixture(t)
		_, _, _, err := UpdateContact(userCtx(ctx, roleGateOwnerUserID),
			setRolesRequest(roleGateMemberContactID, []string{const4contactus.SpaceMemberRoleContributor}, nil))
		require.NoError(t, err, "seeding: owner grants contributor to the member contact")

		require.NoError(t, ArchiveContact(userCtx(ctx, roleGateMemberUserID),
			archiveRequest(roleGateOwnerContactID)),
			"today a contributor MAY archive the owner; see the comment above")
		requireArchived(t, db, roleGateOwnerContactID)
		require.NotContains(t, readRoleGateContact(t, db, roleGateOwnerContactID).Data.Roles,
			const4contactus.SpaceMemberRoleOwner, "the archived owner's document keeps no authority")
		require.NotContains(t, readSpaceUserIDs(t, db), roleGateOwnerUserID)
	})

	// Self-archive is "leave the space".
	t.Run("ordinary member archives their own contact", func(t *testing.T) {
		ctx, db := newArchiveFixture(t)
		require.NoError(t, ArchiveContact(userCtx(ctx, roleGateMemberUserID),
			archiveRequest(roleGateMemberContactID)))
		requireArchived(t, db, roleGateMemberContactID)
		require.NotContains(t, readSpaceUserIDs(t, db), roleGateMemberUserID)
	})

	t.Run("invalid request fails validation", func(t *testing.T) {
		ctx, _ := newArchiveFixture(t)
		err := ArchiveContact(userCtx(ctx, roleGateMemberUserID), dto4contactus.ContactRequest{})
		require.Error(t, err)
	})

	t.Run("get records failure returns error", func(t *testing.T) {
		ctx, db := newArchiveFixture(t)
		errDB := failOnSecondGetMultiDB{DB: db}
		errCtx := userCtx(facade.WithSneatDB(ctx, errDB), roleGateOwnerUserID)
		err := ArchiveContact(errCtx, archiveRequest(roleGateMemberContactID))
		require.Error(t, err)
	})
}
