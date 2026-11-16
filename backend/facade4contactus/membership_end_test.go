package facade4contactus

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// Route-level tests for the ways a membership ends other than
// remove_space_member: the child cascades of delete_contact and
// set_contacts_status (Carbon review B2).

// seedBoundContact adds to a newRemoveMemberFixture space one more contact
// bound to a new user: the contact document, its brief in the contactus module
// record, the uid in space.userIDs and the module's userIDs, and the user's own
// brief of the space carrying userRoles.
func seedBoundContact(t *testing.T, db dal.DB, userID, contactID string, contactRoles, userRoles []string) {
	t.Helper()
	brief := &briefs4contactus.ContactBrief{
		Type:     briefs4contactus.ContactTypePerson,
		Gender:   dbmodels.GenderUnknown,
		AgeGroup: dbmodels.AgeGroupAdult,
		Names:    &person.NameFields{FirstName: "Contact " + contactID},
	}
	brief.UserID, brief.Joined, brief.Roles = userID, true, slices.Clone(contactRoles)
	contact := dal4contactus.NewContactEntry(testSpaceID, contactID)
	contact.Data.ContactBrief = *brief
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.CreatedAt, contact.Data.CreatedBy = time.Now(), roleGateOwnerUserID
	contact.Data.CountryID = with.UnknownCountryID
	require.NoError(t, contact.Data.Validate())

	seedUserRecord(t, db, userID, contactID)
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		space := dbo4spaceus.NewSpaceEntry(testSpaceID)
		module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
		if err := tx.GetMulti(ctx, []record.Record{space.Record, module.Record}); err != nil {
			return err
		}
		if err := tx.Insert(ctx, contact.Record); err != nil {
			return err
		}
		if err := tx.Update(ctx, space.Key, []update.Update{
			update.ByFieldName("userIDs", append(space.Data.UserIDs, userID)),
		}); err != nil {
			return err
		}
		if err := tx.Update(ctx, module.Key, []update.Update{
			update.ByFieldName("userIDs", append(module.Data.UserIDs, userID)),
			update.ByFieldPath(update.FieldPath{"contacts", contactID}, brief),
		}); err != nil {
			return err
		}
		return tx.Update(ctx, dbo4userus.NewUserKey(userID), []update.Update{
			update.ByFieldPath(update.FieldPath{"spaces", string(testSpaceID), "roles"}, userRoles),
		})
	}))
}

// relateAsChildren records childIDs as "child" related contacts of parentID,
// under the given space's key prefix, as updateParentContact does.
func relateAsChildren(t *testing.T, db dal.DB, parentID string, keySpaceID string, childIDs ...string) {
	t.Helper()
	updates := make([]update.Update, 0, len(childIDs))
	for _, childID := range childIDs {
		child := &briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson}
		child.RelatedAs = RelatedAsChild
		updates = append(updates, update.ByFieldPath(update.FieldPath{"contacts", keySpaceID + "_" + childID}, child))
	}
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4contactus.NewContactKey(testSpaceID, parentID), updates)
	}))
}

// cascadeRoutes end the membership of a contact AND of its child cascade.
var cascadeRoutes = map[string]func(ctx context.Context, contactID string) error{
	"delete_contact":               endMembershipRoutes["delete_contact"],
	"set_contacts_status archived": endMembershipRoutes["set_contacts_status archived"],
	"set_contacts_status deleted":  endMembershipRoutes["set_contacts_status deleted"],
}

const (
	childUser1, childContact1 = "childuser1", "childcontact1"
	childUser2, childContact2 = "childuser2", "childcontact2"
)

var memberAdmin = []string{const4contactus.SpaceMemberRoleMember, roleAdmin}

// Carbon review B2: a parent with TWO bound child contacts. Before the
// GetRelatedContacts fix only one sibling was returned, so the other child's
// user kept the space and its admin brief.
func TestCascade_EndsMembershipOfEveryBoundChild(t *testing.T) {
	for name, run := range cascadeRoutes {
		t.Run(name, func(t *testing.T) {
			ctx, db := newRemoveMemberFixture(t)
			seedBoundContact(t, db, childUser1, childContact1, memberAdmin, memberAdmin)
			seedBoundContact(t, db, childUser2, childContact2, memberAdmin, memberAdmin)
			relateAsChildren(t, db, roleGateOtherContactID, string(testSpaceID), childContact1, childContact2)
			ctx = withCheckingDB(t, db, false)

			require.NoError(t, run(ctx, roleGateOtherContactID))

			for _, userID := range []string{childUser1, childUser2} {
				require.Nil(t, userBriefOf(t, db, userID), "%s must lose the space", userID)
				require.NoError(t, readUserRecord(t, db, userID).Data.Validate())
				require.NotContains(t, readSpaceUserIDs(t, db), userID)
				require.NotContains(t, readContactusModuleUserIDs(t, db), userID)
			}
			require.ElementsMatch(t, []string{roleGateOwnerUserID, roleGateMemberUserID}, readSpaceUserIDs(t, db))
		})
	}
}

// Carbon review B2: a related-contact key of ANOTHER space whose contact ID
// happens to be the member's contact in this space is ignored; the member
// keeps the space.
func TestCascade_IgnoresChildKeyOfAnotherSpace(t *testing.T) {
	for name, run := range cascadeRoutes {
		t.Run(name, func(t *testing.T) {
			ctx, db := newRemoveMemberFixture(t)
			relateAsChildren(t, db, roleGateOtherContactID, "otherspace", roleGateMemberContactID)
			ctx = withCheckingDB(t, db, false)

			require.NoError(t, run(ctx, roleGateOtherContactID))

			brief := userBriefOf(t, db, roleGateMemberUserID)
			require.NotNil(t, brief, "the member keeps the space")
			require.Equal(t, []string{const4contactus.SpaceMemberRoleMember}, brief.Roles, "the member is untouched")
			require.Contains(t, readSpaceUserIDs(t, db), roleGateMemberUserID)
			require.Equal(t, dbmodels.StatusActive, readRoleGateContact(t, db, roleGateMemberContactID).Data.Status)
		})
	}
}
