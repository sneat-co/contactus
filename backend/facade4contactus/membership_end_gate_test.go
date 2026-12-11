package facade4contactus

import (
	"errors"

	"github.com/dal-go/record/update"
	"testing"

	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
)

func statusRequest(status string, contactIDs ...string) dto4contactus.SetContactsStatusRequest {
	return dto4contactus.SetContactsStatusRequest{
		ContactsRequest: dto4contactus.ContactsRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ContactIDs: contactIDs},
		Status:          status,
	}
}

func contactRequest(contactID string) dto4contactus.ContactRequest {
	return dto4contactus.ContactRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ContactID: contactID}
}

// An ordinary member must not end another member's membership through the
// bulk writers, which would also trigger every extension's member-removal
// hook (seat release, payer-left cancellation).
func TestMembershipEndGate_OrdinaryMemberCannotEndAnotherMembership(t *testing.T) {
	for name, act := range map[string]func(ctx facade.ContextWithUser) error{
		"delete": func(ctx facade.ContextWithUser) error {
			return DeleteContact(ctx, contactRequest(roleGateOwnerContactID))
		},
		"archive status": func(ctx facade.ContextWithUser) error {
			return SetContactsStatus(ctx, statusRequest(string(dbmodels.StatusArchived), roleGateOwnerContactID))
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, db := newRoleGateFixture(t)
			queue, _ := installHook(t)
			err := act(userCtx(ctx, roleGateMemberUserID))
			require.True(t, errors.Is(err, facade.ErrForbidden), "expected forbidden, got %v", err)
			require.Equal(t, dbmodels.StatusActive, readRoleGateContact(t, db, roleGateOwnerContactID).Data.Status)
			require.Empty(t, queue.tasks, "a refused change enqueues nothing")
		})
	}
}

func TestMembershipEndGate_Allowed(t *testing.T) {
	t.Run("a member deletes their own contact", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		require.NoError(t, DeleteContact(userCtx(ctx, roleGateMemberUserID), contactRequest(roleGateMemberContactID)))
		require.Equal(t, dbmodels.StatusDeleted, readRoleGateContact(t, db, roleGateMemberContactID).Data.Status)
	})
	t.Run("a member archives a contact that is not a user-bound member", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		require.NoError(t, SetContactsStatus(userCtx(ctx, roleGateMemberUserID), statusRequest(string(dbmodels.StatusArchived), roleGateOtherContactID)))
		require.Equal(t, dbmodels.StatusArchived, readRoleGateContact(t, db, roleGateOtherContactID).Data.Status)
	})
	t.Run("a member archives their own contact bound only by its brief", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		writeContactDoc(t, db, roleGateMemberContactID, update.ByFieldName("userID", ""))
		require.NoError(t, SetContactsStatus(userCtx(ctx, roleGateMemberUserID), statusRequest(string(dbmodels.StatusArchived), roleGateMemberContactID)))
	})
	t.Run("the owner archives a member", func(t *testing.T) {
		ctx, db := newRoleGateFixture(t)
		require.NoError(t, SetContactsStatus(userCtx(ctx, roleGateOwnerUserID), statusRequest(string(dbmodels.StatusArchived), roleGateMemberContactID)))
		require.Equal(t, dbmodels.StatusArchived, readRoleGateContact(t, db, roleGateMemberContactID).Data.Status)
	})
}

// A contact whose document and brief name different users is not the caller's
// to revoke just because one of them names the caller: every route that ends
// membership refuses it to an ordinary member, before anything is written or
// enqueued.
func TestMembershipEndGate_DocumentAndBriefNameDifferentUsers(t *testing.T) {
	for name, act := range map[string]func(ctx facade.ContextWithUser) error{
		"remove": func(ctx facade.ContextWithUser) error {
			return RemoveSpaceMember(ctx, contactRequest(roleGateMemberContactID))
		},
		"archive": func(ctx facade.ContextWithUser) error {
			return ArchiveContact(ctx, contactRequest(roleGateMemberContactID))
		},
		"delete": func(ctx facade.ContextWithUser) error {
			return DeleteContact(ctx, contactRequest(roleGateMemberContactID))
		},
		"archive status": func(ctx facade.ContextWithUser) error {
			return SetContactsStatus(ctx, statusRequest(string(dbmodels.StatusArchived), roleGateMemberContactID))
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, db := newRoleGateFixture(t)
			queue, _ := installHook(t)
			// The brief still names the caller; the document names the owner.
			writeContactDoc(t, db, roleGateMemberContactID, update.ByFieldName("userID", roleGateOwnerUserID))
			err := act(userCtx(ctx, roleGateMemberUserID))
			require.True(t, errors.Is(err, facade.ErrForbidden), "expected forbidden, got %v", err)
			require.Equal(t, dbmodels.StatusActive, readRoleGateContact(t, db, roleGateMemberContactID).Data.Status)
			require.Empty(t, queue.tasks, "a refused change enqueues nothing")
		})
	}
}
