package facade4contactus

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
)

// A self-service removal must not reveal a more privileged duplicate as the
// caller's new authority, either through the contact or the user's Space brief.
func TestReview8_SelfRemovalCannotPromoteThroughDuplicate(t *testing.T) {
	for _, action := range []string{"remove", "archive", "delete"} {
		t.Run(action, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			seedDrifted(t, db, []string{"duplicateuser"},
				driftedContact{id: "plainc", docUser: "duplicateuser", briefUser: "duplicateuser", roles: memberAnd()},
				driftedContact{id: "stalec", docUser: "duplicateuser", briefUser: "duplicateuser", roles: memberOwner()})
			seedUserRecord(t, db, "duplicateuser", "plainc")
			setUserBriefRoles(t, db, "duplicateuser", "member")
			run := removeMember("plainc")
			if action == "archive" {
				run = archiveContact("plainc")
			}
			if action == "delete" {
				run = deleteContact("plainc")
			}
			err := review6Run(t, db, "duplicateuser", run)
			if err != nil {
				require.ErrorIs(t, err, facade.ErrForbidden)
			}
			require.NotContains(t, userBriefRolesOf(t, db, "duplicateuser"), "owner")
			require.ErrorIs(t, review6Run(t, db, "duplicateuser", removeMember(roleGateOwnerContactID)), facade.ErrForbidden)
		})
	}
}

// The document/brief binding check must apply to the authority source, even
// when the requested mutation targets a different contact.
func TestReview8_SplitCallerBindingCannotManageAnotherContact(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, []string{"splitcaller", "victim"},
		driftedContact{id: "splitc", docUser: "otheruser", briefUser: "splitcaller", roles: memberAnd(roleAdmin)},
		driftedContact{id: "victimc", docUser: "victim", briefUser: "victim", roles: memberAnd()})
	seedUserRecord(t, db, "victim", "victimc")
	require.ErrorIs(t, review6Run(t, db, "splitcaller", removeMember("victimc")), facade.ErrForbidden)
	require.Contains(t, readSpaceUserIDs(t, db), "victim")
	require.ErrorIs(t, review6Run(t, db, "splitcaller", archiveContact("victimc")), facade.ErrForbidden)
	require.ErrorIs(t, review6Run(t, db, "splitcaller", deleteContact("victimc")), facade.ErrForbidden)
	require.ErrorIs(t, review6Run(t, db, "splitcaller", func(ctx facade.ContextWithUser) error {
		return SetContactsStatus(ctx, dto4contactus.SetContactsStatusRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ContactIDs: []string{"victimc"}, Status: dbmodels.StatusArchived})
	}), facade.ErrForbidden)
	require.ErrorIs(t, review6Run(t, db, "splitcaller", func(ctx facade.ContextWithUser) error {
		_, err := CreateContact(ctx, false, createPersonRequest("", "member"))
		return err
	}), facade.ErrForbidden)
}

func TestReview8_CurrentInviterMustHaveConsistentLiveBinding(t *testing.T) {
	for _, state := range []string{"active", "excluded", "split"} {
		t.Run(state, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			bound, roles := "inviter", memberAnd(roleAdmin)
			if state == "excluded" {
				roles = append(roles, "excluded")
			}
			if state == "split" {
				bound = "other"
			}
			seedDrifted(t, db, []string{"inviter"}, driftedContact{id: "inviterc", docUser: bound, briefUser: "inviter", roles: roles})
			params := dal4contactus.NewContactusSpaceWorkerParams(facade.NewUserContext("inviter"), testSpaceID)
			params.SpaceModuleEntry = readContactsModule(t, db)
			err := db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
				return AuthorizeInviteFromUser(ctx, tx, params, "inviter")
			})
			if state == "active" {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, facade.ErrForbidden)
			}
			contact := dal4contactus.NewContactEntry(testSpaceID, "freec")
			contact.Record.SetError(nil)
			contact.Data.Status = dbmodels.StatusActive
			if state == "excluded" {
				require.ErrorIs(t, AuthorizeInviteToContact(&dal4contactus.ContactWorkerParams{ContactusSpaceWorkerParams: params, Contact: contact}), facade.ErrForbidden)
			}
		})
	}
}

func TestReview8_ExcludedDuplicateAlwaysRestrictsCaller(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, []string{"duplicateuser"},
		driftedContact{id: "ac", docUser: "duplicateuser", briefUser: "duplicateuser", roles: memberAnd()},
		driftedContact{id: "zc", docUser: "duplicateuser", briefUser: "duplicateuser", roles: memberAnd("excluded")})
	caller := callerContact(readContactsModule(t, db).Data, "duplicateuser")
	require.True(t, caller.Ended())
	require.False(t, caller.IsMember())
}
