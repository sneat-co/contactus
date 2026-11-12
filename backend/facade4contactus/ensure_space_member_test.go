package facade4contactus

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	c "github.com/sneat-co/sneat-core-modules/spaceus/contract4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
	"strings"
)

const (
	membershipManagerID = "manager1"
	membershipTargetID  = "target1"
	membershipContactID = "targetcontact"
)

func TestEnsureSpaceMemberPromotesContactWithoutUser(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)
	request := membershipRequest(dto4contactus.SpaceMembershipByManager, "")

	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipManagerID), request))
	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipManagerID), request))

	contact := readMembershipContact(t, db)
	require.Contains(t, contact.Data.Roles, const4contactus.SpaceMemberRoleMember)
	require.Empty(t, contact.Data.UserID)
	require.False(t, contact.Data.Joined)
	space := readMembershipSpace(t, db)
	require.Equal(t, []string{membershipManagerID}, space.Data.UserIDs)
}

func TestEnsureSpaceMemberSelfJoinBindsExactAuthenticatedUser(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)
	request := membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)

	// Precondition this test exists to exercise: the self-joining user is not
	// yet a space member. Without the empty-user-ID opt-out
	// (facade.SpaceAccessAuthorizedByCaller) in EnsureSpaceMember, the call
	// below would fail dal4spaceus's membership gate with ErrUnauthorized --
	// see TestEnsureSpaceMemberSelfJoinFailsWithoutAccessBypass, which proves
	// that directly against this same fixture.
	require.NotContains(t, readMembershipSpace(t, db).Data.UserIDs, membershipTargetID)

	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), request))
	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), request))

	contact := readMembershipContact(t, db)
	require.Equal(t, membershipTargetID, contact.Data.UserID)
	require.True(t, contact.Data.Joined)
	require.Contains(t, contact.Data.Roles, const4contactus.SpaceMemberRoleMember)

	space := readMembershipSpace(t, db)
	require.ElementsMatch(t, []string{membershipManagerID, membershipTargetID}, space.Data.UserIDs)
	require.Len(t, space.Data.UserIDs, 2, "replay must not duplicate userIDs")

	user := dbo4userus.NewUserEntry(membershipTargetID)
	require.NoError(t, db.Get(context.Background(), user.Record))
	brief := user.Data.GetUserSpaceInfoByID(testSpaceID)
	require.NotNil(t, brief)
	require.Equal(t, membershipContactID, brief.UserContactID)
	require.Contains(t, brief.Roles, const4contactus.SpaceMemberRoleMember)
}

// TestEnsureSpaceMemberSelfJoinFailsWithoutAccessBypass pins the reason
// EnsureSpaceMember swaps in facade.SpaceAccessAuthorizedByCaller for the
// self-join path: it proves that running the exact same worker chain with the
// self-joining user's real, non-empty user ID -- i.e. without the opt-out --
// is rejected by dal4spaceus's space-membership gate, because that user is
// (by definition, for a self-join) not yet in the space's UserIDs. If someone
// "fixes" the gate to also enforce membership for a caller with an empty user
// ID, or reverts EnsureSpaceMember to pass the real actor context through,
// this test fails loudly rather than the self-join path silently starting to
// authorize a write nobody proved was allowed.
func TestEnsureSpaceMemberSelfJoinFailsWithoutAccessBypass(t *testing.T) {
	ctx, _ := newMembershipFixture(t, true)
	request := membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)

	err := dal4contactus.RunContactWorker(
		userCtx(ctx, membershipTargetID),
		request.ContactRequest,
		func(facade.ContextWithUser, dal.ReadwriteTransaction, *dal4contactus.ContactWorkerParams) error {
			t.Fatal("worker must not run: the membership gate should reject before it does")
			return nil
		},
	)
	require.Error(t, err)
	require.True(t, errors.Is(err, facade.ErrUnauthorized), "expected unauthorized, got %v", err)
}

func TestEnsureSpaceMemberRejectsNonManager(t *testing.T) {
	ctx, db := newMembershipFixture(t, false)
	err := EnsureSpaceMember(
		userCtx(ctx, membershipManagerID),
		membershipRequest(dto4contactus.SpaceMembershipByManager, ""),
	)
	require.Error(t, err)
	require.True(t, errors.Is(err, facade.ErrForbidden), "expected forbidden, got %v", err)
	require.NotContains(t, readMembershipContact(t, db).Data.Roles, const4contactus.SpaceMemberRoleMember)
}

func TestEnsureSpaceMemberRejectsSelfJoinForAnotherUser(t *testing.T) {
	ctx, _ := newMembershipFixture(t, true)
	err := EnsureSpaceMember(
		userCtx(ctx, "differentuser"),
		membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID),
	)
	require.Error(t, err)
	require.True(t, errors.Is(err, facade.ErrForbidden), "expected forbidden, got %v", err)
}

func membershipRequest(
	authorisation dto4contactus.SpaceMembershipAuthorisation,
	userID string,
) dto4contactus.EnsureSpaceMemberRequest {
	return dto4contactus.EnsureSpaceMemberRequest{
		ContactRequest: dto4contactus.ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			ContactID:    membershipContactID,
		},
		RequestID:     "membership-operation-1",
		UserID:        userID,
		Authorisation: authorisation,
	}
}

func newMembershipFixture(t *testing.T, managerCanManage bool) (context.Context, dal.DB) {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()
	now := time.Now()

	space := dbo4spaceus.NewSpaceEntry(testSpaceID)
	space.Data.Type = coretypes.SpaceTypeGroup
	space.Data.Title = "A team"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = membershipManagerID
	space.Data.IncreaseVersion(now, membershipManagerID)
	space.Data.UserIDs = []string{membershipManagerID}
	require.NoError(t, space.Data.Validate())

	managerRoles := []string{const4contactus.SpaceMemberRoleMember}
	if managerCanManage {
		managerRoles = append(managerRoles, const4contactus.SpaceMemberRoleOwner)
	}
	managerBrief := validMembershipBrief("Manager")
	managerBrief.UserID = membershipManagerID
	managerBrief.Joined = true
	managerBrief.Roles = managerRoles
	targetBrief := validMembershipBrief("Target")

	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	module.Data.AddContact("managercontact", managerBrief)
	module.Data.AddContact(membershipContactID, targetBrief)
	module.Data.UserIDs = []string{membershipManagerID}
	require.NoError(t, module.Data.Validate())

	targetContact := dal4contactus.NewContactEntry(testSpaceID, membershipContactID)
	targetContact.Data.ContactBrief = *targetBrief
	targetContact.Data.Status = dbmodels.StatusActive
	targetContact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	targetContact.Data.CreatedAt = now
	targetContact.Data.CreatedBy = membershipManagerID
	require.NoError(t, targetContact.Data.Validate())

	targetUserData := &dbo4userus.UserDbo{
		ContactBase: briefs4contactus.ContactBase{
			ContactBrief: briefs4contactus.ContactBrief{
				Type:     briefs4contactus.ContactTypePerson,
				Gender:   dbmodels.GenderUnknown,
				AgeGroup: dbmodels.AgeGroupAdult,
				Names:    &person.NameFields{FirstName: "Target"},
			},
			Status: dbmodels.StatusActive,
		},
		Created: dbmodels.CreatedInfo{
			Client: dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"},
		},
	}
	targetUserData.CountryID = with.UnknownCountryID
	targetUser := dbo4userus.NewUserEntryWithDbo(membershipTargetID, targetUserData)
	require.NoError(t, targetUser.Data.Validate())

	require.NoError(t, db.RunReadwriteTransaction(
		context.Background(),
		func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.InsertMulti(ctx, []record.Record{
				space.Record,
				module.Record,
				targetContact.Record,
				targetUser.Record,
			})
		},
	))
	return facade.WithSneatDB(context.Background(), db), db
}

func validMembershipBrief(firstName string) *briefs4contactus.ContactBrief {
	return &briefs4contactus.ContactBrief{
		Type:     briefs4contactus.ContactTypePerson,
		Gender:   dbmodels.GenderUnknown,
		AgeGroup: dbmodels.AgeGroupAdult,
		Names:    &person.NameFields{FirstName: firstName},
	}
}

func readMembershipContact(t *testing.T, db dal.DB) dal4contactus.ContactEntry {
	t.Helper()
	contact := dal4contactus.NewContactEntry(testSpaceID, membershipContactID)
	require.NoError(t, db.Get(context.Background(), contact.Record))
	return contact
}

func readMembershipSpace(t *testing.T, db dal.DB) dbo4spaceus.SpaceEntry {
	t.Helper()
	space := dbo4spaceus.NewSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(context.Background(), space.Record))
	return space
}

// TestCanManageMembershipDelegatesToTheSharedTable closes reviewer finding R2.5.
//
// PR #71 claimed the delegation was "structural, compiler-enforced". It is not.
// The compiler enforces that facade4invitus.HasSpaceManagementAuthority exists
// and type-checks -- NOT that canManageMembership calls it. Reverting this
// function to its old private list
//
//	brief.HasRole(Owner) || brief.HasRole(Admin) || brief.HasRole(Contributor)
//
// leaves the entire contactus suite green, because the only other contributor
// assertions pin ValidateSpaceMemberRoleWrite, a DIFFERENT function. Nothing
// detected a future re-inlining of a private list -- which is exactly how the
// D4 drift arose in the first place.
//
// This asserts FULL EQUIVALENCE across every well-known role rather than a
// single case. That matters: a contributor-only assertion would NOT catch the
// regression, because the old private list also returns true for contributor.
// The role that distinguishes the two tables is `creator`, which the old list
// omits -- and a table-wide check catches that plus any future divergence.
func TestCanManageMembershipDelegatesToTheSharedTable(t *testing.T) {
	for _, role := range const4contactus.SpaceMemberWellKnownRoles {
		t.Run(role, func(t *testing.T) {
			brief := &briefs4contactus.ContactBrief{}
			brief.Roles = []string{role}

			want := facade4invitus.HasSpaceManagementAuthority(brief.Roles)
			require.Equal(t, want, canManageMembership(brief),
				"canManageMembership must agree with the shared authority table for %q."+
					" If this fails, someone re-inlined a private list -- that is the D4 drift,"+
					" and it is how a member could self-appoint into membership management.", role)
		})
	}

	t.Run("nil brief manages nothing", func(t *testing.T) {
		require.False(t, canManageMembership(nil))
	})

	t.Run("a plain member manages nothing", func(t *testing.T) {
		brief := &briefs4contactus.ContactBrief{}
		brief.Roles = []string{const4contactus.SpaceMemberRoleMember}
		require.False(t, canManageMembership(brief))
	})
}

func TestEnsureSpaceMember_EdgeCasesAndErrors(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)

	t.Run("nil ctx panics", func(t *testing.T) {
		require.Panics(t, func() {
			_ = EnsureSpaceMember(nil, dto4contactus.EnsureSpaceMemberRequest{})
		})
	})

	t.Run("invalid request returns error", func(t *testing.T) {
		err := EnsureSpaceMember(userCtx(ctx, membershipManagerID), dto4contactus.EnsureSpaceMemberRequest{})
		require.Error(t, err)
	})

	t.Run("GetRecords failure returns error", func(t *testing.T) {
		errDB := failOnSecondGetMultiDB{DB: db}
		errCtx := userCtx(facade.WithSneatDB(ctx, errDB), membershipManagerID)
		req := membershipRequest(dto4contactus.SpaceMembershipByManager, membershipTargetID)
		err := EnsureSpaceMember(errCtx, req)
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to load membership records")
	})

	t.Run("contact does not exist", func(t *testing.T) {
		req := membershipRequest(dto4contactus.SpaceMembershipByManager, membershipTargetID)
		req.ContactID = "nonexistent"
		err := EnsureSpaceMember(userCtx(ctx, membershipManagerID), req)
		require.Error(t, err)
		require.Contains(t, err.Error(), "contact does not exist")
	})

	t.Run("contact brief does not exist", func(t *testing.T) {
		// Seed a contact document without a brief in the module
		contact := dal4contactus.NewContactEntry(testSpaceID, "nobrief")
		contact.Data.Type = briefs4contactus.ContactTypePerson
		contact.Data.Status = dbmodels.StatusActive
		contact.Data.Gender = dbmodels.GenderUnknown
		contact.Data.AgeGroup = dbmodels.AgeGroupAdult
		contact.Data.Names = &person.NameFields{FirstName: "NoBrief"}
		contact.Data.CountryID = with.UnknownCountryID
		contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		contact.Data.CreatedAt = time.Now()
		contact.Data.CreatedBy = "seed"
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Insert(ctx, contact.Record)
		}))
		req := membershipRequest(dto4contactus.SpaceMembershipByManager, membershipTargetID)
		req.ContactID = "nobrief"
		err := EnsureSpaceMember(userCtx(ctx, membershipManagerID), req)
		require.Error(t, err)
		require.Contains(t, err.Error(), "contact brief does not exist")
	})

	t.Run("Owner promotion", func(t *testing.T) {
		req := membershipRequest(dto4contactus.SpaceMembershipByManager, membershipTargetID)
		req.Owner = true
		require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipManagerID), req))
		contact := readMembershipContact(t, db)
		require.Contains(t, contact.Data.Roles, const4contactus.SpaceMemberRoleOwner)
	})

	t.Run("target user does not exist", func(t *testing.T) {
		req := membershipRequest(dto4contactus.SpaceMembershipByManager, "missinguser")
		err := EnsureSpaceMember(userCtx(ctx, membershipManagerID), req)
		require.Error(t, err)
		require.Contains(t, err.Error(), "target user does not exist")
	})

	t.Run("contact already bound to another user", func(t *testing.T) {
		params := newMembershipWorkerParams(membershipContactID)
		params.Contact.Data.UserID = "userA"
		contactBrief := &briefs4contactus.ContactBrief{}
		params.SpaceModuleEntry.Data.AddContact(membershipContactID, contactBrief)

		req := membershipRequest(dto4contactus.SpaceMembershipByManager, "userB")
		err := ensureSpaceMemberTx(ctx, mockTxForEnsure{}, params, req, membershipManagerID)
		require.Error(t, err)
		require.Contains(t, err.Error(), "contact is already bound to another user")
	})

	t.Run("contact brief already bound to another user", func(t *testing.T) {
		params := newMembershipWorkerParams(membershipContactID)
		contactBrief := &briefs4contactus.ContactBrief{}
		contactBrief.UserID = "userA"
		params.SpaceModuleEntry.Data.AddContact(membershipContactID, contactBrief)

		req := membershipRequest(dto4contactus.SpaceMembershipByManager, "userB")
		err := ensureSpaceMemberTx(ctx, mockTxForEnsure{}, params, req, membershipManagerID)
		require.Error(t, err)
		require.Contains(t, err.Error(), "contact brief is already bound to another user")
	})

	t.Run("user already represented by another contact", func(t *testing.T) {
		params := newMembershipWorkerParams(membershipContactID)
		contactBrief := &briefs4contactus.ContactBrief{}
		params.SpaceModuleEntry.Data.AddContact(membershipContactID, contactBrief)
		otherBrief := &briefs4contactus.ContactBrief{}
		otherBrief.UserID = "userB"
		params.SpaceModuleEntry.Data.AddContact("other_contact", otherBrief)

		req := membershipRequest(dto4contactus.SpaceMembershipByManager, "userB")
		err := ensureSpaceMemberTx(ctx, mockTxForEnsure{}, params, req, membershipManagerID)
		require.Error(t, err)
		require.Contains(t, err.Error(), "user is already represented by another contact")
	})

	t.Run("user space brief points to another contact", func(t *testing.T) {
		params := newMembershipWorkerParams(membershipContactID)
		contactBrief := &briefs4contactus.ContactBrief{}
		params.SpaceModuleEntry.Data.AddContact(membershipContactID, contactBrief)

		tx := mockTxForEnsure{
			modifyUser: func(user *dbo4userus.UserDbo) {
				user.SetSpaceBrief(testSpaceID, &dbo4userus.UserSpaceBrief{
					UserContactID: "different_contact",
				})
			},
		}
		req := membershipRequest(dto4contactus.SpaceMembershipByManager, "userB")
		err := ensureSpaceMemberTx(ctx, tx, params, req, membershipManagerID)
		require.Error(t, err)
		require.Contains(t, err.Error(), "user's space brief points to another contact")
	})

	t.Run("target user invalid after adding membership", func(t *testing.T) {
		params := newMembershipWorkerParams(membershipContactID)
		contactBrief := &briefs4contactus.ContactBrief{}
		params.SpaceModuleEntry.Data.AddContact(membershipContactID, contactBrief)

		tx := mockTxForEnsure{
			modifyUser: func(user *dbo4userus.UserDbo) {
				// Setting Type = "" makes user.Validate() fail
				user.Type = ""
			},
		}
		req := membershipRequest(dto4contactus.SpaceMembershipByManager, "userB")
		err := ensureSpaceMemberTx(ctx, tx, params, req, membershipManagerID)
		require.Error(t, err)
		require.Contains(t, err.Error(), "target user is invalid after adding space membership")
	})
}

func newMembershipWorkerParams(contactID string) *dal4contactus.ContactWorkerParams {
	moduleParams := dal4contactus.NewContactusSpaceWorkerParams(facade.NewUserContext(membershipManagerID), testSpaceID)
	moduleParams.Space.Data.Type = coretypes.SpaceTypeFamily
	moduleParams.Space.Data.UserIDs = []string{membershipManagerID}
	managerBrief := &briefs4contactus.ContactBrief{}
	managerBrief.UserID = membershipManagerID
	managerBrief.Roles = []string{const4contactus.SpaceMemberRoleOwner}
	moduleParams.SpaceModuleEntry.Data.AddContact("managercontact", managerBrief)
	return dal4contactus.NewContactWorkerParams(moduleParams, contactID)
}

type mockTxForEnsure struct {
	dal.ReadwriteTransaction
	modifyUser func(user *dbo4userus.UserDbo)
}

func (m mockTxForEnsure) GetMulti(ctx context.Context, records []record.Record) error {
	for _, r := range records {
		r.SetError(record.ErrNoError)
		if u, ok := r.Data().(*dbo4userus.UserDbo); ok {
			u.Type = briefs4contactus.ContactTypePerson
			u.Status = dbmodels.StatusActive
			u.Gender = dbmodels.GenderUnknown
			u.AgeGroup = dbmodels.AgeGroupAdult
			u.Names = &person.NameFields{FirstName: "User"}
			u.CountryID = with.UnknownCountryID
			u.Created = dbmodels.CreatedInfo{Client: dbmodels.RemoteClientInfo{HostOrApp: "test"}}
			if m.modifyUser != nil {
				m.modifyUser(u)
			}
		}
	}
	return nil
}

func TestEnsureSpaceMemberPrivateGateRequiresNativeCoordinator(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)
	space := readMembershipSpace(t, db)
	space.Data.InviteGate = "private_test"
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, space.Record.Key(), []update.Update{update.ByFieldName("inviteGate", space.Data.InviteGate)})
	}))
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, module.Record.Key(), []update.Update{update.ByFieldName("privateMembershipGate", "private_test")})
	}))
	require.ErrorIs(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)), facade.ErrForbidden)
	require.NotContains(t, readMembershipSpace(t, db).Data.UserIDs, membershipTargetID)
	user := dbo4userus.NewUserEntry(membershipTargetID)
	require.NoError(t, db.Get(context.Background(), user.Record))
	require.Nil(t, user.Data.GetUserSpaceInfoByID(testSpaceID))
}

func TestPrivateMembershipFirstAdmissionVersusGenericWriter(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)
	const gate = "private_peer_test"
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		space := dbo4spaceus.NewSpaceEntry(testSpaceID)
		u := dbo4userus.NewUserEntry(membershipTargetID)
		if e := tx.Update(ctx, space.Record.Key(), []update.Update{update.ByFieldName("inviteGate", gate)}); e != nil {
			return e
		}
		if e := tx.Update(ctx, u.Record.Key(), []update.Update{update.ByFieldName("accountContinuityId", strings.Repeat("a", 32))}); e != nil {
			return e
		}
		// Trusted bootstrap installs the privacy marker before exposing either join
		// route. T06 refuses unmarked native activation; it cannot infer that an
		// arbitrary legacy product gate should stop writing personal indexes.
		return tx.Update(ctx, dal4contactus.NewContactusSpaceKey(testSpaceID), []update.Update{update.ByFieldName("privateMembershipGate", gate)})
	}))
	start := make(chan struct{})
	nativeDone := make(chan error, 1)
	genericDone := make(chan error, 1)
	go func() {
		<-start
		genericDone <- EnsureSpaceMember(userCtx(ctx, membershipTargetID), membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID))
	}()
	go func() {
		<-start
		nativeDone <- db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			p, e := (&dal4contactus.PrivateMembership{}).PrepareMembershipMutationInTransaction(ctx, tx, c.PrivateMembershipMutationRequest{Action: c.PrivateMembershipMutationAdmit, SpaceID: testSpaceID, InviteGate: gate, ActorUID: membershipTargetID, AccountContinuityID: strings.Repeat("a", 32), ContactID: membershipContactID, SubjectKind: c.PrivateMembershipSubjectMember, Roles: []string{"member"}, MembershipGeneration: strings.Repeat("b", 32), BindingGeneration: strings.Repeat("c", 32), AuthorityEventID: "first_native_admission", OccurredAt: time.Now().UTC()})
			if e != nil {
				return e
			}
			return p.Apply(ctx, tx)
		})
	}()
	close(start)
	require.ErrorIs(t, <-genericDone, facade.ErrForbidden)
	require.NoError(t, <-nativeDone)
	u := dbo4userus.NewUserEntry(membershipTargetID)
	require.NoError(t, db.Get(context.Background(), u.Record))
	require.Nil(t, u.Data.GetUserSpaceInfoByID(testSpaceID))
	require.NotContains(t, u.Data.SpaceIDs, string(testSpaceID))
	require.Contains(t, readMembershipSpace(t, db).Data.UserIDs, membershipTargetID)
}

func TestEnsureSpaceMemberOtherProductGateKeepsLegacyBehavior(t *testing.T) {
	ctx, db := newMembershipFixture(t, true)
	space := readMembershipSpace(t, db)
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, space.Record.Key(), []update.Update{update.ByFieldName("inviteGate", "legacy_other_product")})
	}))
	require.NoError(t, EnsureSpaceMember(userCtx(ctx, membershipTargetID), membershipRequest(dto4contactus.SpaceMembershipBySelfJoin, membershipTargetID)))
	u := dbo4userus.NewUserEntry(membershipTargetID)
	require.NoError(t, db.Get(context.Background(), u.Record))
	require.NotNil(t, u.Data.GetUserSpaceInfoByID(testSpaceID))
}
