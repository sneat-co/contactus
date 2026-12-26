package facade4contactus

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// The caller-resolution cast. Every contact here has a DRIFTED identity: the
// brief in the space-module record and the contact document disagree about
// which user owns it. That is the only way to make the two halves of
// callerAuthorityOverContact's targetIsCaller independently observable --
// in the normal fixtures both halves are true at once, so either could be
// deleted with every test still green.
const (
	// gateManagerUserID is the fixture's only membership manager. Nothing
	// below relies on it; it exists so the space has an owner and so the
	// no-authority assertions are about the gate rather than about an empty
	// space.
	gateManagerUserID    = "gatemanageruser"
	gateManagerContactID = "gatemanagercontact"

	// gateBriefOnlyUserID owns gateBriefOnlyContactID according to the BRIEF
	// only: brief.UserID is set, the contact document's userID is empty. Only
	// the first half of targetIsCaller can recognise it.
	gateBriefOnlyUserID    = "gatebriefonlyuser"
	gateBriefOnlyContactID = "gatebriefonlycontact"

	// gateDocOnlyUserID owns gateDocOnlyContactID according to the DOCUMENT
	// only: the contact document's userID is set, and NO brief anywhere in the
	// space carries this user id, so the brief lookup returns nothing at all.
	// Only the second half of targetIsCaller can recognise it.
	gateDocOnlyUserID    = "gatedoconlyuser"
	gateDocOnlyContactID = "gatedoconlycontact"
)

// newArchiveCallerResolutionFixture seeds a group space in which each
// non-manager contact's brief and document disagree about its owning user.
//
// It cannot use insertContactAndBrief or newRoleGateFixture: both fold
// contact.Data.ContactBrief into the contacts map, which makes the two sides
// agree by construction. Here the brief and the document are built separately
// and on purpose.
func newArchiveCallerResolutionFixture(t *testing.T) (context.Context, dal.DB) {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()
	now := time.Now()

	userIDs := []string{gateManagerUserID, gateBriefOnlyUserID, gateDocOnlyUserID}

	space := dbo4spaceus.NewSpaceEntry(testSpaceID)
	space.Data.Type = coretypes.SpaceTypeGroup
	space.Data.Title = "Caller resolution fixture"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = gateManagerUserID
	space.Data.IncreaseVersion(now, gateManagerUserID)
	space.Data.UserIDs = userIDs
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

	// What the space-module record says each contact's owner is.
	briefs := map[string]*briefs4contactus.ContactBrief{
		gateManagerContactID: newBrief("Manager", gateManagerUserID,
			const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner),
		gateBriefOnlyContactID: newBrief("BriefOnly", gateBriefOnlyUserID,
			const4contactus.SpaceMemberRoleMember),
		// No brief in this space carries gateDocOnlyUserID.
		gateDocOnlyContactID: newBrief("DocOnly", "",
			const4contactus.SpaceMemberRoleMember),
	}

	// What each contact DOCUMENT says its owner is -- deliberately different.
	docUserIDs := map[string]string{
		gateManagerContactID:   gateManagerUserID,
		gateBriefOnlyContactID: "",
		gateDocOnlyContactID:   gateDocOnlyUserID,
	}

	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	for contactID, brief := range briefs {
		module.Data.AddContact(contactID, brief)
	}
	module.Data.UserIDs = userIDs
	require.NoError(t, module.Data.Validate())

	records := []record.Record{space.Record, module.Record}
	for contactID, brief := range briefs {
		contact := dal4contactus.NewContactEntry(testSpaceID, contactID)
		contact.Data.ContactBrief = *brief
		contact.Data.UserID = docUserIDs[contactID]
		contact.Data.Joined = docUserIDs[contactID] != ""
		contact.Data.Status = dbmodels.StatusActive
		contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		contact.Data.CreatedAt = now
		contact.Data.CreatedBy = gateManagerUserID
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

// requireCallerIdentityDrifted asserts the fixture really does disagree with
// itself for this contact, so a later refactor cannot quietly make both halves
// of targetIsCaller true and turn the two tests below into duplicates of each
// other.
func requireCallerIdentityDrifted(t *testing.T, db dal.DB, contactID, briefUserID, docUserID string) {
	t.Helper()
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(context.Background(), module.Record))
	brief := module.Data.GetContactBriefByContactID(contactID)
	require.NotNil(t, brief)
	require.Equal(t, briefUserID, brief.UserID, "fixture: brief userID for %q", contactID)
	require.Equal(t, docUserID, readRoleGateContact(t, db, contactID).Data.UserID,
		"fixture: contact document userID for %q", contactID)
	require.NotEqual(t, briefUserID, docUserID,
		"fixture is pointless unless the two identity sources DISAGREE for %q", contactID)
}

// TestArchiveContact_SelfArchiveResolvedByBriefLookupAlone pins the FIRST half
// of callerAuthorityOverContact's targetIsCaller:
//
//	callerContactID != "" && callerContactID == params.Contact.ID
//
// The caller owns this contact according to the space-module brief only; the
// contact document's userID is empty, so the second half is false. Deleting
// the brief-lookup half makes this test fail.
func TestArchiveContact_SelfArchiveResolvedByBriefLookupAlone(t *testing.T) {
	ctx, db := newArchiveCallerResolutionFixture(t)
	requireCallerIdentityDrifted(t, db, gateBriefOnlyContactID, gateBriefOnlyUserID, "")

	require.NoError(t,
		ArchiveContact(userCtx(ctx, gateBriefOnlyUserID), archiveRequest(gateBriefOnlyContactID)),
		"the caller owns this contact per the brief, so self-archive must be allowed")

	require.NotContains(t, readContactsModule(t, db).Data.Contacts, gateBriefOnlyContactID,
		"archiving a member ends the membership: the brief goes")
	require.NotContains(t, readSpaceUserIDs(t, db), gateBriefOnlyUserID)
}

// TestArchiveContact_SelfArchiveResolvedByContactDocumentAlone pins the SECOND
// half of targetIsCaller:
//
//	params.Contact.Data.UserID != "" && params.Contact.Data.UserID == callerUserID
//
// No brief in the space carries this caller's user id, so the brief lookup
// returns nothing: callerContactID is "" and callerBrief is nil (which also
// makes canManageMembership false, so nothing else can let the call through).
// Only the contact document identifies the caller as the owner. Deleting the
// document half makes this test fail.
//
// This is the half the drift comment in callerAuthorityOverContact is about --
// a contact whose uid is set but whose brief has drifted.
func TestArchiveContact_SelfArchiveResolvedByContactDocumentAlone(t *testing.T) {
	ctx, db := newArchiveCallerResolutionFixture(t)
	requireCallerIdentityDrifted(t, db, gateDocOnlyContactID, "", gateDocOnlyUserID)

	require.NoError(t,
		ArchiveContact(userCtx(ctx, gateDocOnlyUserID), archiveRequest(gateDocOnlyContactID)),
		"the caller owns this contact per the contact document, so self-archive must be allowed")

	require.NotContains(t, readContactsModule(t, db).Data.Contacts, gateDocOnlyContactID,
		"archiving a member ends the membership: the brief goes")
}

// TestArchiveContact_DriftedIdentityDoesNotLetAStrangerThrough is the control
// for the two tests above: neither half of targetIsCaller may match a caller
// who owns neither side of the drifted identity. Without it, both tests could
// be satisfied by a resolution that returns true for everyone.
func TestArchiveContact_DriftedIdentityDoesNotLetAStrangerThrough(t *testing.T) {
	ctx, db := newArchiveCallerResolutionFixture(t)

	err := ArchiveContact(userCtx(ctx, gateBriefOnlyUserID), archiveRequest(gateDocOnlyContactID))

	require.Error(t, err, "briefonly owns neither identity side of the doc-only contact")
	require.ErrorIs(t, err, facade.ErrForbidden)
	require.Contains(t, readRoleGateBriefRoles(t, db, gateDocOnlyContactID),
		const4contactus.SpaceMemberRoleMember)
}

// TestSpaceMembershipManagementRefusal_NamesEveryAuthorityConferringRole keeps
// the refusal text and the authority table in sync.
//
// canManageMembership delegates to
// facade4invitus.AuthorityConferringSpaceMemberRoles. Before this change the
// two hand-written refusal strings both omitted `creator`, so a space's founder
// -- who passes the gate -- was told a role they hold is not among the accepted
// ones. This fails if a role is ever added to the table without being named in
// the message.
func TestSpaceMembershipManagementRefusal_NamesEveryAuthorityConferringRole(t *testing.T) {
	message := errSpaceMembershipManagementRequired().Error()
	require.ErrorIs(t, errSpaceMembershipManagementRequired(), facade.ErrForbidden)
	for _, role := range facade4invitus.AuthorityConferringSpaceMemberRoles {
		require.True(t, strings.Contains(message, role),
			"the refusal must name %q, which canManageMembership accepts; got %q", role, message)
	}
}
