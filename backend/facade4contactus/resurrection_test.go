package facade4contactus

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// Carbon review B2 (round 2): a contact whose membership ended keeps its
// userID on the document. Reactivating it (set_contacts_status active) or
// editing it (update_contact rebuilt a missing brief from the document) put
// back a brief bound to that user: a second binding once the user had been
// re-admitted on another contact, a binding a plain member could restore for
// someone else, and, for an archived or deleted contact, a live brief of a
// contact that is not active (LEFTOVER_BRIEF).

const readmittedContactID = "readmitted"

// seedBriefBoundTo adds a contact document and its brief bound to userID, and
// nothing else: the user's re-admission onto a new contact as the contactus
// module record shows it.
func seedBriefBoundTo(t *testing.T, db dal.DB, userID, contactID string, roles ...string) {
	t.Helper()
	brief := &briefs4contactus.ContactBrief{
		Type:     briefs4contactus.ContactTypePerson,
		Gender:   dbmodels.GenderUnknown,
		AgeGroup: dbmodels.AgeGroupAdult,
		Names:    &person.NameFields{FirstName: "Readmitted"},
	}
	if len(roles) == 0 {
		roles = []string{const4contactus.SpaceMemberRoleMember}
	}
	brief.UserID, brief.Joined, brief.Roles = userID, true, roles
	contact := dal4contactus.NewContactEntry(testSpaceID, contactID)
	contact.Data.ContactBrief = *brief
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.CreatedAt, contact.Data.CreatedBy = time.Now(), roleGateOwnerUserID
	contact.Data.CountryID = with.UnknownCountryID
	require.NoError(t, contact.Data.Validate())
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Insert(ctx, contact.Record); err != nil {
			return err
		}
		return tx.Update(ctx, dal4contactus.NewContactusSpaceKey(testSpaceID), []update.Update{
			update.ByFieldPath(update.FieldPath{"contacts", contactID}, brief),
		})
	}))
}

func renameRequest(contactID string) func(ctx context.Context, callerUserID string) error {
	return func(ctx context.Context, callerUserID string) error {
		req := setRolesRequest(contactID, nil, nil)
		req.Roles = nil
		req.Names = &person.NameFields{FirstName: "Renamed"}
		_, _, _, err := UpdateContact(userCtx(ctx, callerUserID), req)
		return err
	}
}

func reactivateRequest(contactID string) func(ctx context.Context, callerUserID string) error {
	return func(ctx context.Context, callerUserID string) error {
		return SetContactsStatus(userCtx(ctx, callerUserID), statusRequest(contactID, dbmodels.StatusActive))
	}
}

// The owner ends the member's membership on each route that removes the
// contact's brief; the contact document keeps the member's userID.
// (archive_contact keeps the brief, still bound: it stays the user's one
// contact, and re-admission goes through it.)
var endMemberMembershipAsOwner = map[string]func(ctx context.Context) error{
	"delete_contact": func(ctx context.Context) error {
		return DeleteContact(userCtx(ctx, roleGateOwnerUserID), archiveRequest(roleGateMemberContactID))
	},
	"set_contacts_status archived": func(ctx context.Context) error {
		return SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(roleGateMemberContactID, dbmodels.StatusArchived))
	},
	"remove_space_member": func(ctx context.Context) error {
		return RemoveSpaceMember(userCtx(ctx, roleGateOwnerUserID), removeMemberRequest(roleGateMemberContactID))
	},
}

// A write that would give the user a second bound contact is refused, even
// for the owner, and writes nothing.
func TestResurrection_RefusesSecondBinding(t *testing.T) {
	for endName, end := range endMemberMembershipAsOwner {
		for thenName, then := range map[string]func(ctx context.Context, callerUserID string) error{
			"reactivate": reactivateRequest(roleGateMemberContactID),
			"edit":       renameRequest(roleGateMemberContactID),
		} {
			t.Run(endName+" then "+thenName, func(t *testing.T) {
				ctx, db := newRemoveMemberFixture(t)
				require.NoError(t, end(ctx))
				seedBriefBoundTo(t, db, roleGateMemberUserID, readmittedContactID)
				oldStatus := readContactStatus(t, db, roleGateMemberContactID)

				writes := new(int)
				ctx = facade.WithSneatDB(context.Background(), writeCountingDB{DB: db, writes: writes})
				err := then(ctx, roleGateOwnerUserID)
				if thenName == "edit" && oldStatus != dbmodels.StatusActive {
					// Not active: the edit is applied and no brief is rebuilt.
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, facade.ErrBadRequest)
					require.ErrorContains(t, err, "a user can be linked only to a single contact in a space")
					require.Zero(t, *writes)
				}
				require.Equal(t, []string{readmittedContactID}, contactsBoundTo(t, db, roleGateMemberUserID))
				require.Equal(t, oldStatus, readContactStatus(t, db, roleGateMemberContactID))
			})
		}
	}
}

// A plain member may not give a brief back to, or change the status of, a
// contact bound to another user.
func TestResurrection_PlainMemberCannotRestoreAnotherUsersContact(t *testing.T) {
	for endName, end := range endMemberMembershipAsOwner {
		for thenName, then := range map[string]func(ctx context.Context, callerUserID string) error{
			"reactivate": reactivateRequest(roleGateMemberContactID),
			"edit":       renameRequest(roleGateMemberContactID),
		} {
			t.Run(endName+" then "+thenName, func(t *testing.T) {
				ctx, db := newRemoveMemberFixture(t)
				seedBoundContact(t, db, member2User, member2Contact,
					[]string{const4contactus.SpaceMemberRoleMember}, []string{const4contactus.SpaceMemberRoleMember})
				require.NoError(t, end(ctx))
				oldStatus := readContactStatus(t, db, roleGateMemberContactID)

				writes := new(int)
				ctx = facade.WithSneatDB(context.Background(), writeCountingDB{DB: db, writes: writes})
				err := then(ctx, member2User)
				if thenName == "edit" && oldStatus != dbmodels.StatusActive {
					require.NoError(t, err, "a plain edit of a contact that gets no brief back")
				} else {
					require.ErrorIs(t, err, facade.ErrForbidden)
					require.Zero(t, *writes)
				}
				require.Empty(t, contactsBoundTo(t, db, roleGateMemberUserID))
				require.Equal(t, oldStatus, readContactStatus(t, db, roleGateMemberContactID))
			})
		}
	}
}

// update_contact on an archived or deleted contact edits the document and
// leaves the module record alone: no brief of a contact that is not active.
func TestUpdateContact_NoBriefForAContactThatIsNotActive(t *testing.T) {
	for _, status := range []string{dbmodels.StatusArchived, dbmodels.StatusDeleted} {
		t.Run(status, func(t *testing.T) {
			ctx, db := newRemoveMemberFixture(t)
			require.NoError(t, SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(roleGateOtherContactID, status)))
			ctx = withCheckingDB(t, db, true)
			require.NoError(t, renameRequest(roleGateOtherContactID)(ctx, roleGateOwnerUserID))
			contact := readRoleGateContact(t, db, roleGateOtherContactID)
			require.Equal(t, "Renamed", contact.Data.Names.FirstName)
			require.Equal(t, status, contact.Data.Status)
			require.False(t, readModuleBrief(t, db, roleGateOtherContactID))
		})
	}
}

// Reactivating two contacts bound to the same user in one request is a
// second binding too.
func TestSetContactsStatus_ReactivatingTwoContactsOfOneUser(t *testing.T) {
	ctx, db := newRemoveMemberFixture(t)
	require.NoError(t, SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(roleGateMemberContactID, dbmodels.StatusArchived)))
	seedBriefBoundTo(t, db, roleGateMemberUserID, readmittedContactID)
	require.NoError(t, SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(readmittedContactID, dbmodels.StatusArchived)))
	require.Empty(t, contactsBoundTo(t, db, roleGateMemberUserID))

	request := statusRequest(roleGateMemberContactID, dbmodels.StatusActive)
	request.ContactIDs = []string{roleGateMemberContactID, readmittedContactID}
	writes := new(int)
	ctx = facade.WithSneatDB(context.Background(), writeCountingDB{DB: db, writes: writes})
	err := SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), request)
	require.ErrorIs(t, err, facade.ErrBadRequest)
	require.Zero(t, *writes)
	require.Empty(t, contactsBoundTo(t, db, roleGateMemberUserID))
}
