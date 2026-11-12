// Copyright 2026 Sneat.app
package contactusext

import (
	"context"
	"errors"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/facade4contactus"
	"github.com/sneat-co/sneat-core-modules/auth/contract4authority"
	c "github.com/sneat-co/sneat-core-modules/spaceus/contract4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	contractdal "github.com/sneat-co/sneat-ext-contracts/contactus/dal4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

type bootstrapCurrentPrincipal struct{ params c.VerifySystemPrincipalParams }

func (p bootstrapCurrentPrincipal) AuthorityID() string { return p.params.ExpectedUserID }
func (p bootstrapCurrentPrincipal) Gate() string        { return p.params.Gate }
func (bootstrapCurrentPrincipal) Marker() string        { return producerMarker }
func (p bootstrapCurrentPrincipal) VerifyCurrent(ctx context.Context, tx dal.ReadSession) error {
	return facade4spaceus.VerifySystemPrincipalInTransaction(ctx, tx, p.params)
}
func productionBootstrapFixture(t *testing.T) (dal.DB, c.BootstrapReservedSpaceRequest) {
	t.Helper()
	registeredContactusTestExtension()
	require.NoError(t, c.RegisterSpaceRolePolicy(c.SpaceRolePolicy{Gate: producerParentGate, ReservedSpaceIDs: []coretypes.SpaceID{producerParent}, RequiredSpaceType: coretypes.SpaceTypeCompany, RequiredMarker: producerMarker, ReservedRoles: []string{producerRole}}))
	db := sneatcoretesting.NewMemoryDB()
	owner := producerUser("bootstrap_human_owner", "Canonical human owner")
	// ONLY the canonical human owner account is seeded: no company, system,
	// contact, module, claim or fixture generation stands in for bootstrap.
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Insert(ctx, owner.Record) }))
	return db, c.BootstrapReservedSpaceRequest{SpaceID: producerParent, Gate: producerParentGate, SpaceType: coretypes.SpaceTypeCompany, Marker: producerMarker, Title: "Real bootstrap company", OwnerUserID: owner.ID, ReservedUserID: producerUID, SystemContactID: "system", SystemRoles: []string{producerRole}}
}
func currentBootstrappedContext(t *testing.T, db dal.DB, r c.BootstrapReservedSpaceRequest, result c.BootstrapReservedSpaceResult, operation string) (facade.ContextWithUser, bootstrapCurrentPrincipal) {
	t.Helper()
	contact := dal4contactus.NewContactEntry(result.SpaceID, result.SystemContactID)
	var claim contract4authority.ReservedPrincipalClaim
	require.NoError(t, db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.GetMulti(ctx, []record.Record{contact.Record, record.NewRecordWithData(contract4authority.ReservedPrincipalClaimKey(result.ReservedUserID), &claim)})
	}))
	require.Equal(t, contact.Data.MembershipGeneration, claim.MembershipGeneration)
	require.Equal(t, contact.Data.BindingGeneration, claim.BindingGeneration)
	require.NotEmpty(t, claim.MembershipGeneration)
	require.NotEmpty(t, claim.BindingGeneration)
	principal := bootstrapCurrentPrincipal{params: c.VerifySystemPrincipalParams{SpaceID: result.SpaceID, ContactID: result.SystemContactID, ExpectedUserID: result.ReservedUserID, Gate: r.Gate, RequiredRole: r.SystemRoles[0], ExpectedMembershipGeneration: claim.MembershipGeneration, ExpectedBindingGeneration: claim.BindingGeneration}}
	ctx := contract4authority.WithTrustedPrincipal(facade.WithSneatDB(context.Background(), db), principal)
	ctx = c.WithGateOwner(ctx, c.TrustedGateOwner{GateValue: producerGate, ModuleValue: "commitius", CreatorUserIDValue: result.ReservedUserID, OperationIDValue: operation, ParentSpaceIDValue: string(result.SpaceID), SystemCreator: true, Validator: principal.VerifyCurrent})
	ctx = c.WithOptedInGate(ctx, r.Gate, c.GatedWriteAuthorizerFunc(func(ctx context.Context, tx dal.ReadSession, p c.GatedWriteParams) error {
		owner, ok := c.GateOwnerFromContext(ctx)
		if !ok || owner.Gate() != producerGate || owner.OperationID() != operation || p.Action != c.WriteActionCreateChildSpace || p.Gate != r.Gate || p.SpaceID != result.SpaceID || p.ActorUserID != result.ReservedUserID || p.TargetUserID != result.ReservedUserID {
			return c.ErrGatedWriteDenied
		}
		return principal.VerifyCurrent(ctx, tx)
	}))
	return facade.NewContextWithUserID(ctx, result.ReservedUserID), principal
}
func TestProductionBootstrapCreatesCanonicalPrincipalAndPrivateGroup(t *testing.T) {
	db, request := productionBootstrapFixture(t)
	result, err := facade4spaceus.BootstrapReservedSpace(context.Background(), db, request)
	require.NoError(t, err)
	require.True(t, result.Created)
	system := dal4contactus.NewContactEntry(result.SpaceID, result.SystemContactID)
	company := dbo4spaceus.NewSpaceEntry(result.SpaceID)
	systemUser := dbo4userus.NewUserEntry(result.ReservedUserID)
	module := dal4contactus.NewContactusSpaceEntry(result.SpaceID)
	require.NoError(t, db.GetMulti(context.Background(), []record.Record{system.Record, company.Record, systemUser.Record, module.Record}))
	require.NoError(t, system.Data.Validate(), "full owning record metadata must survive bootstrap")
	require.NoError(t, module.Data.Validate())
	require.Equal(t, request.SystemRoles, system.Data.Roles)
	require.Equal(t, request.OwnerUserID, company.Data.CreatedBy)
	require.Equal(t, strings.Repeat("9", 32), company.Data.CreatedByAccountContinuityID)
	require.NotEqual(t, request.OwnerUserID, result.ReservedUserID)
	beforeM, beforeB := system.Data.MembershipGeneration, system.Data.BindingGeneration
	replay, err := facade4spaceus.BootstrapReservedSpace(context.Background(), db, request)
	require.NoError(t, err)
	require.True(t, replay.Replayed)
	require.NoError(t, db.Get(context.Background(), system.Record))
	require.Equal(t, beforeM, system.Data.MembershipGeneration)
	require.Equal(t, beforeB, system.Data.BindingGeneration)
	ctx, principal := currentBootstrappedContext(t, db, request, result, "real_bootstrap_private_operation")
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error { return principal.VerifyCurrent(ctx, tx) }))
	group, err := facade4contactus.EnsurePrivateGroup(ctx, facade4contactus.PrivateGroupRequest{RequestID: "real_bootstrap_private_operation", Title: "Actual bootstrap private TEAM"})
	require.NoError(t, err)
	require.Equal(t, result.ReservedUserID, group.CreatorUID)
	require.NotEqual(t, request.OwnerUserID, group.CreatorUID)
	contact, err := facade4contactus.EnsurePrivateGroupContact(ctx, group, request.OwnerUserID)
	require.NoError(t, err)
	require.Equal(t, strings.Repeat("9", 32), contact.AccountContinuityID)
	child := dbo4spaceus.NewSpaceEntry(group.SpaceID)
	person := dal4contactus.NewContactEntry(group.SpaceID, contact.ContactID)
	require.NoError(t, db.GetMulti(ctx, []record.Record{child.Record, person.Record, systemUser.Record}))
	require.Equal(t, coretypes.SpaceTypeTeam, child.Data.Type)
	require.Equal(t, producerGate, child.Data.InviteGate)
	require.Equal(t, systemUser.Data.AccountContinuityID, child.Data.CreatedByAccountContinuityID)
	require.NotContains(t, systemUser.Data.SpaceIDs, string(group.SpaceID))
	require.Nil(t, systemUser.Data.GetUserSpaceInfoByID(group.SpaceID))
	require.Empty(t, person.Data.UserID)
	require.Empty(t, person.Data.Roles)
	require.False(t, person.Data.Joined)
}

func TestBootstrapContributorOwnedRecordsAndExactRoles(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	roles := []string{producerRole}
	records, e := (contactusBootstrapContributor{}).BuildBootstrapContactRecords(producerParent, "human_owner", producerUID, "system", roles, now)
	require.NoError(t, e)
	require.Len(t, records, 5)
	roles[0] = "mutated-input"
	var ownerID string
	var system *dbo4contactus.ContactDbo
	var module *dbo4contactus.ContactusSpaceDbo
	for _, r := range records {
		require.NoError(t, r.Data().(interface{ Validate() error }).Validate())
		switch data := r.Data().(type) {
		case *dbo4contactus.ContactDbo:
			require.Equal(t, "human_owner", data.CreatedBy)
			require.Empty(t, data.Accounts)
			require.Empty(t, data.Emails)
			require.Empty(t, data.Phones)
			require.NotEmpty(t, data.MembershipGeneration)
			require.NotEmpty(t, data.BindingGeneration)
			if data.UserID == producerUID {
				system = data
				require.Equal(t, []string{producerRole}, data.Roles)
			} else {
				require.Equal(t, "human_owner", data.UserID)
				require.Contains(t, data.Roles, "owner")
				ownerID = fmt.Sprint(r.Key().ID)
			}
		case *contract4contactus.ContactAuthorityEvent:
			require.Equal(t, data.UserID == "human_owner", data.Member)
		case *dbo4contactus.ContactusSpaceDbo:
			module = data
		}
	}
	require.NotNil(t, system)
	require.NotNil(t, module)
	require.Empty(t, module.PrivateMembershipGate)
	require.ElementsMatch(t, []string{"human_owner", producerUID}, module.UserIDs)
	require.NotEqual(t, ownerID, "system")
	for _, kind := range []string{"collision", "owner-fields", "system-roles", "module-key", "event-scope"} {
		t.Run(kind, func(t *testing.T) {
			space, owner, id, inputRoles, at := producerParent, "human_owner", "system", []string{producerRole}, now
			switch kind {
			case "collision":
				id = ownerID
			case "owner-fields":
				at = time.Time{}
			case "system-roles":
				inputRoles = []string{""}
			case "module-key":
				id = "bad/contact"
			case "event-scope":
				space = ""
			}
			_, e := (contactusBootstrapContributor{}).BuildBootstrapContactRecords(space, owner, producerUID, id, inputRoles, at)
			require.Error(t, e)
		})
	}
}

type bootstrapAbortDB struct {
	dal.DB
	failure               error
	insertAt, insertCount int
}
type bootstrapAbortTx struct {
	dal.ReadwriteTransaction
	db *bootstrapAbortDB
}

func (tx *bootstrapAbortTx) Insert(ctx context.Context, r record.Record, o ...dal.InsertOption) error {
	tx.db.insertCount++
	if tx.db.insertCount == tx.db.insertAt {
		return tx.db.failure
	}
	return tx.ReadwriteTransaction.Insert(ctx, r, o...)
}
func (db *bootstrapAbortDB) RunReadwriteTransaction(ctx context.Context, w dal.RWTxWorker, o ...dal.TransactionOption) error {
	db.insertCount = 0
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if e := w(ctx, &bootstrapAbortTx{ReadwriteTransaction: tx, db: db}); e != nil {
			return e
		}
		if db.insertAt == 0 {
			return db.failure
		}
		return nil
	}, o...)
}
func TestProductionBootstrapAtomicFailureAndRetry(t *testing.T) {
	failure := errors.New("controlled actual bootstrap transaction failure")
	for at := 0; at <= 9; at++ {
		db, request := productionBootstrapFixture(t)
		faulty := &bootstrapAbortDB{DB: db, failure: failure, insertAt: at}
		_, e := facade4spaceus.BootstrapReservedSpace(context.Background(), faulty, request)
		require.ErrorIs(t, e, failure)
		require.True(t, record.IsNotFound(db.Get(context.Background(), dbo4spaceus.NewSpaceEntry(request.SpaceID).Record)))
		require.True(t, record.IsNotFound(db.Get(context.Background(), dbo4userus.NewUserEntry(request.ReservedUserID).Record)))
		var claim contract4authority.ReservedPrincipalClaim
		require.True(t, record.IsNotFound(db.Get(context.Background(), record.NewRecordWithData(contract4authority.ReservedPrincipalClaimKey(request.ReservedUserID), &claim))))
		require.True(t, record.IsNotFound(db.Get(context.Background(), dal4contactus.NewContactEntry(request.SpaceID, request.SystemContactID).Record)))
		result, e := facade4spaceus.BootstrapReservedSpace(context.Background(), db, request)
		require.NoError(t, e)
		require.True(t, result.Created)
		ctx, principal := currentBootstrappedContext(t, db, request, result, "retry_bootstrap_private")
		require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error { return principal.VerifyCurrent(ctx, tx) }))
	}
}
func TestProductionBootstrapCurrentAuthorityAndNoAdoption(t *testing.T) {
	for _, kind := range []string{"unmarked-company", "lost-role", "changed-generation", "wrong-owner"} {
		t.Run(kind, func(t *testing.T) {
			db, request := productionBootstrapFixture(t)
			result, e := facade4spaceus.BootstrapReservedSpace(context.Background(), db, request)
			require.NoError(t, e)
			ctx, principal := currentBootstrappedContext(t, db, request, result, "bootstrap_authority_refusal")
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				key := dal4contactus.NewContactKey(request.SpaceID, request.SystemContactID)
				field, value := "roles", any([]string{})
				switch kind {
				case "unmarked-company":
					key = dbo4spaceus.NewSpaceEntry(request.SpaceID).Record.Key()
					field, value = "bootstrapMarker", ""
				case "changed-generation":
					field, value = "bindingGeneration", "foreign"
				case "wrong-owner":
					key = dbo4spaceus.NewSpaceEntry(request.SpaceID).Record.Key()
					field, value = "createdBy", "foreign"
				}
				return tx.Update(ctx, key, []update.Update{update.ByFieldName(field, value)})
			}))
			_, e = facade4spaceus.BootstrapReservedSpace(context.Background(), db, request)
			require.Error(t, e)
			if kind != "wrong-owner" {
				require.Error(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error { return principal.VerifyCurrent(ctx, tx) }))
				_, e = facade4contactus.EnsurePrivateGroup(ctx, facade4contactus.PrivateGroupRequest{RequestID: "bootstrap_authority_refusal", Title: "Must refuse stale native authority"})
				require.Error(t, e)
			}
		})
	}
}

// Read the exact expected immutable event key, not just the contact projection.
func assertBootstrapMembershipEvents(t *testing.T, db dal.DB, request c.BootstrapReservedSpaceRequest, result c.BootstrapReservedSpaceResult, systemMember bool) {
	t.Helper()
	for _, item := range []struct {
		id     string
		member bool
	}{{bootstrapOwnerContactID(result.SpaceID, request.OwnerUserID), true}, {result.SystemContactID, systemMember}} {
		contact := dal4contactus.NewContactEntry(result.SpaceID, item.id)
		require.NoError(t, db.Get(context.Background(), contact.Record))
		expected := contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(result.SpaceID), ContactID: item.id, UserID: contact.Data.UserID, MembershipGeneration: contact.Data.MembershipGeneration, BindingGeneration: contact.Data.BindingGeneration, Status: string(contact.Data.Status), Member: item.member, TransitionKind: contract4contactus.ContactAuthorityTransitionCreation, ObservedAt: contact.Data.CreatedAt.UTC()}
		event, err := contractdal.NewAuthorityEventRecord(expected)
		require.NoError(t, err)
		require.NoError(t, db.Get(context.Background(), event))
		require.Equal(t, expected, *event.Data().(*contract4contactus.ContactAuthorityEvent))
	}
}
func TestProductionBootstrapMembershipEventsAndReplay(t *testing.T) {
	for _, member := range []bool{false, true} {
		t.Run(fmt.Sprint(member), func(t *testing.T) {
			db, request := productionBootstrapFixture(t)
			if member {
				request.SpaceID = "bootstrap_member_company"
				request.Gate = "commitius.bootstrap_member_test"
				request.SystemRoles = []string{producerRole, "member"}
				require.NoError(t, c.RegisterSpaceRolePolicy(c.SpaceRolePolicy{Gate: request.Gate, ReservedSpaceIDs: []coretypes.SpaceID{request.SpaceID}, RequiredSpaceType: coretypes.SpaceTypeCompany, RequiredMarker: request.Marker, ReservedRoles: request.SystemRoles}))
			}
			output, err := (contactusBootstrapContributor{}).BuildBootstrapContactRecords(request.SpaceID, request.OwnerUserID, request.ReservedUserID, request.SystemContactID, request.SystemRoles, time.Now().UTC())
			require.NoError(t, err)
			events := 0
			for _, row := range output {
				if event, ok := row.Data().(*contract4contactus.ContactAuthorityEvent); ok {
					events++
					require.Equal(t, event.UserID == request.OwnerUserID || member, event.Member)
				}
			}
			require.Equal(t, 2, events)
			result, err := facade4spaceus.BootstrapReservedSpace(context.Background(), db, request)
			require.NoError(t, err)
			assertBootstrapMembershipEvents(t, db, request, result, member)
			replay, err := facade4spaceus.BootstrapReservedSpace(context.Background(), db, request)
			require.NoError(t, err)
			require.True(t, replay.Replayed)
			require.Equal(t, result.SpaceID, replay.SpaceID)
			assertBootstrapMembershipEvents(t, db, request, replay, member)
			system := dal4contactus.NewContactEntry(result.SpaceID, result.SystemContactID)
			require.NoError(t, db.Get(context.Background(), system.Record))
			require.Equal(t, request.SystemRoles, system.Data.Roles)
		})
	}
}
