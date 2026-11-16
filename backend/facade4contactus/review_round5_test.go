package facade4contactus

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
)

// Carbon minor 8 (round 5): ContactUserResolver, which calendarius uses to
// authorise the user of a contact, read contact.Data.UserID directly: an
// ended contact still resolved to its evicted user, a split binding resolved
// to the document's user, a brief-only binding resolved to nobody.
func TestReview5_ContactUserResolverResolvesLikeEveryGate(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, nil,
		driftedContact{id: "rdeleted", docUser: "ru1", roles: memberAnd(), status: dbmodels.StatusDeleted, noBrief: true},
		driftedContact{id: "rarchived", docUser: "ru2", briefUser: "ru2", roles: memberAnd(), status: dbmodels.StatusArchived},
		driftedContact{id: "rexcluded", docUser: "ru3", briefUser: "ru3", roles: memberAnd(const4contactus.SpaceMemberRoleExcluded)},
		driftedContact{id: "rsplit", docUser: "ru4", briefUser: "ru5", roles: memberAnd()},
		driftedContact{id: "rbriefonly", briefUser: "ru6", roles: memberAnd()},
		driftedContact{id: "rremoved", docUser: "ru7", roles: memberAnd(), noBrief: true},
		driftedContact{id: "rcustomer", docUser: "ru8", briefUser: "ru8", roles: []string{const4contactus.SpaceMemberRoleCustomer}},
	)
	for contactID, want := range map[string]string{
		"rdeleted": "", "rarchived": "", "rexcluded": "", "rsplit": "", "rremoved": "",
		"rbriefonly":            "ru6",
		"rcustomer":             "ru8",
		roleGateMemberContactID: roleGateMemberUserID,
		roleGateOtherContactID:  "",
		"nosuchcontact":         "",
	} {
		var got string
		require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
			got, err = ContactUserResolver{}.ResolveContactUserID(ctx, tx, testSpaceID, contactID)
			return err
		}))
		require.Equal(t, want, got, contactID)
	}
}

// Carbon minor 9 (round 5): delete_contact on a missing contact document
// queued the user write of a leftover bound brief and then failed record
// validation (500); set_contacts_status accepted any status string.
func TestReview5_DeleteMissingContactFailsInTheReadPhase(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, []string{"ghostuser"}, driftedContact{id: "ghostc", docUser: "ghostuser", briefUser: "ghostuser", roles: memberAnd()})
	seedUserRecord(t, db, "ghostuser", "ghostc")
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, readRoleGateContact(t, db, "ghostc").Key)
	}))
	writes := new(int)
	ctx := facade.WithSneatDB(context.Background(), writeCountingDB{DB: db, writes: writes})
	err := DeleteContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest("ghostc"))
	require.Error(t, err)
	require.True(t, record.IsNotFound(err), "a missing contact is reported as not found: %v", err)
	require.Zero(t, *writes)
}

// ensure_space_member without a userID admits the contact's bound user; a
// split binding names two, and neither is admitted (invariant 4).
func TestReview5_EnsureWithoutUserIDRefusesASplitBinding(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Update(ctx, dal4contactus.NewContactKey(testSpaceID, membershipContactID), []update.Update{
			update.ByFieldName("userID", membershipTargetID)}); err != nil {
			return err
		}
		return tx.Update(ctx, dal4contactus.NewContactusSpaceKey(testSpaceID), []update.Update{
			update.ByFieldPath(update.FieldPath{"contacts", membershipContactID, "userID"}, "someoneelse")})
	}))
	err := EnsureSpaceMember(userCtx(ctx, membershipManagerID), membershipRequest(dto4contactus.SpaceMembershipByManager, ""))
	require.ErrorIs(t, err, facade.ErrBadRequest)
	require.NotContains(t, readMembershipSpace(t, db).Data.UserIDs, membershipTargetID)
}
