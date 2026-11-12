package facade4contactus

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/auth/contract4authority"
	c "github.com/sneat-co/sneat-core-modules/spaceus/contract4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// PrivateGroupRequest selects only an idempotent command and display title.
// Gate, parent, system creator and operation authority come from trusted Core
// context composition and are reverified by the actual Core creation worker.
type PrivateGroupRequest struct{ RequestID, Title string }

// PrivateGroupIdentity is returned from committed native owning state, never
// accepted as authority. CreatorUID is the native SYSTEM creator, not the human
// initiating a product command. A consumer retains that human separately.
type PrivateGroupIdentity struct {
	SpaceID, ParentSpaceID                                              coretypes.SpaceID
	LineageID, Gate, CreationRequestID, CreationOperationID, CreatorUID string
	CreatedAtUTC                                                        time.Time
}

func privateGroupOwner(ctx facade.ContextWithUser) (c.GateOwner, error) {
	if ctx == nil || ctx.User() == nil {
		return nil, facade.ErrForbidden
	}
	owner, ok := c.GateOwnerFromContext(ctx)
	if !ok || !owner.IsSystemCreator() || strings.TrimSpace(owner.CreatorUserID()) == "" || strings.ContainsAny(owner.CreatorUserID(), "/\\") || strings.TrimSpace(owner.Gate()) == "" || strings.TrimSpace(owner.Module()) == "" || owner.CreatorUserID() != ctx.User().GetUserID() || strings.TrimSpace(owner.OperationID()) == "" || coretypes.ValidateSpaceID(coretypes.SpaceID(owner.ParentSpaceID())) != nil {
		return nil, c.ErrGateOwnerRequired
	}
	principal, ok := contract4authority.TrustedPrincipalFromContext(ctx)
	if !ok || principal.AuthorityID() != owner.CreatorUserID() || principal.Marker() == "" {
		return nil, facade.ErrForbidden
	}
	// Current native parent authority and intended child gate are distinct.
	// Core re-verifies their exact current parent/claim binding and explicit
	// create-child policy in this same transaction before staging or replay.
	if err := c.ValidateModuleGateOwnership(principal.Gate(), owner.Module()); err != nil {
		return nil, err
	}
	if err := c.ValidateModuleGateOwnership(owner.Gate(), owner.Module()); err != nil {
		return nil, err
	}
	return owner, nil
}
func privateGroupCreator(ctx context.Context, tx dal.ReadTransaction, owner c.GateOwner) (dbo4userus.UserEntry, error) {
	user := dbo4userus.NewUserEntry(owner.CreatorUserID())
	parent := dbo4spaceus.NewSpaceEntry(coretypes.SpaceID(owner.ParentSpaceID()))
	if err := tx.GetMulti(ctx, []record.Record{user.Record, parent.Record}); err != nil {
		return user, err
	}
	principal, ok := contract4authority.TrustedPrincipalFromContext(ctx)
	if !ok || parent.Data.Validate() != nil || parent.Data.Status != dbmodels.StatusActive || parent.Data.Type != coretypes.SpaceTypeCompany || parent.Data.ParentSpaceID != "" || parent.Data.InviteGate != principal.Gate() {
		return user, facade.ErrForbidden
	}
	if user.Data.Validate() != nil || user.Data.Status != dbmodels.StatusActive || user.Data.MergedIntoUserID != "" || user.Data.BootstrapMarker != principal.Marker() || !c.IsCanonicalAccountContinuityID(user.Data.AccountContinuityID) {
		return user, facade.ErrForbidden
	}
	return user, nil
}
func privateGroupCoreRequest(r PrivateGroupRequest) dto4spaceus.CreateSpaceRequest {
	return dto4spaceus.CreateSpaceRequest{Type: coretypes.SpaceTypeTeam, Title: r.Title, RequestID: r.RequestID}
}
func privateGroupIdentity(space dbo4spaceus.SpaceEntry, receipt facade4spaceus.SystemChildReceipt) PrivateGroupIdentity {
	return PrivateGroupIdentity{SpaceID: space.ID, ParentSpaceID: coretypes.SpaceID(space.Data.ParentSpaceID), LineageID: space.Data.LineageID, Gate: space.Data.InviteGate, CreationRequestID: receipt.RequestID, CreationOperationID: receipt.OperationID, CreatorUID: receipt.CreatorUserID, CreatedAtUTC: space.Data.CreatedAt.UTC().Truncate(time.Microsecond)}
}
func privateGroupBrief(b briefs4contactus.ContactBrief) briefs4contactus.ContactBrief {
	safe := briefs4contactus.ContactBrief{Type: b.Type, Title: b.GetTitle(), Joined: b.Joined}
	safe.UserID = b.UserID
	safe.Roles = slices.Clone(b.Roles)
	return safe
}

// markPreparedPrivateGroup touches only Contactus-owned STAGED records. Core
// already read and verified current authority/parent and minted Space/lineage.
// There are no writes or reads of pending writes until the caller applies the
// entire public Changes envelope atomically.
func markPreparedPrivateGroup(params *facade4spaceus.CreateSpaceParams) (facade4spaceus.SystemChildReceipt, error) {
	var receipt *facade4spaceus.SystemChildReceipt
	var module *dbo4contactus.ContactusSpaceDbo
	var contact *dbo4contactus.ContactDbo
	records := params.RecordsToInsert()
	for _, r := range records {
		if r.Key().Equal(facade4spaceus.SystemChildReceiptKey(params.Space.ID)) {
			receipt, _ = r.Data().(*facade4spaceus.SystemChildReceipt)
		}
		if r.Key().Equal(dal4contactus.NewContactusSpaceKey(params.Space.ID)) {
			module, _ = r.Data().(*dbo4contactus.ContactusSpaceDbo)
		}
	}
	if receipt == nil || module == nil || receipt.Validate() != nil || receipt.CreatorUserID != params.User.ID || receipt.Gate != params.Space.Data.InviteGate || receipt.ParentSpaceID != params.Space.Data.ParentSpaceID {
		return facade4spaceus.SystemChildReceipt{}, facade.ErrForbidden
	}
	for _, r := range records {
		if r.Key().Equal(dal4contactus.NewContactKey(params.Space.ID, receipt.CreatorContactID)) {
			contact, _ = r.Data().(*dbo4contactus.ContactDbo)
		}
	}
	if contact == nil || contact.UserID != receipt.CreatorUserID {
		return facade4spaceus.SystemChildReceipt{}, facade.ErrForbidden
	}
	if len(module.Contacts) != 1 || module.Contacts[receipt.CreatorContactID] == nil || !reflect.DeepEqual(module.UserIDs, []string{receipt.CreatorUserID}) || !slices.Contains(contact.Roles, const4contactus.SpaceMemberRoleOwner) {
		return facade4spaceus.SystemChildReceipt{}, facade.ErrForbidden
	}
	safe := privateGroupBrief(contact.ContactBrief)
	contact.ContactBrief = safe
	contact.Gender = dbmodels.GenderUnknown
	contact.AgeGroup = dbmodels.AgeGroupUnknown
	module.Contacts[receipt.CreatorContactID] = &safe
	module.PrivateMembershipGate = receipt.Gate
	if err := contact.Validate(); err != nil {
		return facade4spaceus.SystemChildReceipt{}, err
	}
	// The module has exactly the canonical Core-generated contact key and
	// this already validated contact's whitelisted brief; no mutable module
	// input survives the structural checks and replacement above.
	return *receipt, nil
}

func readPrivateGroupRecords(ctx context.Context, tx dal.ReadTransaction, space dbo4spaceus.SpaceEntry) (facade4spaceus.SystemChildReceipt, error) {
	var receipt facade4spaceus.SystemChildReceipt
	module := dal4contactus.NewContactusSpaceEntry(space.ID)
	rec := record.NewRecordWithData(facade4spaceus.SystemChildReceiptKey(space.ID), &receipt)
	if err := tx.GetMulti(ctx, []record.Record{module.Record, rec}); err != nil {
		return receipt, err
	}
	if receipt.Validate() != nil || module.Data.Validate() != nil || module.Data.PrivateMembershipGate != space.Data.InviteGate || module.Data.PrivateMembershipGate == "" {
		return receipt, facade.ErrForbidden
	}
	for _, brief := range module.Data.Contacts {
		if brief != nil && len(brief.Accounts) > 0 {
			return receipt, facade.ErrForbidden
		}
	}
	return receipt, nil
}
func validatePrivateGroupSpace(space dbo4spaceus.SpaceEntry, user dbo4userus.UserEntry) error {
	if space.Data.Validate() != nil || space.Data.Status != dbmodels.StatusActive || space.Data.Type != coretypes.SpaceTypeTeam || dbo4spaceus.ValidateSpaceLineageID(space.Data.LineageID) != nil || space.Data.ParentSpaceID == "" || space.Data.CreatedBy != user.ID || space.Data.CreatedByAccountContinuityID != user.Data.AccountContinuityID || space.Data.InviteGate == "" || slices.Contains(user.Data.SpaceIDs, string(space.ID)) || user.Data.GetUserSpaceInfoByID(space.ID) != nil {
		return facade.ErrForbidden
	}
	return nil
}

// EnsurePrivateGroup is an in-process trusted owner producer, not an HTTP DTO
// action. Core's public staged worker verifies native principal/gate/parent and
// immutable creation receipt on BOTH creation and replay. The marker and safe
// creator projections commit with the original Space before any exposure.
func EnsurePrivateGroup(ctx facade.ContextWithUser, r PrivateGroupRequest) (PrivateGroupIdentity, error) {
	owner, err := privateGroupOwner(ctx)
	if err != nil {
		return PrivateGroupIdentity{}, err
	}
	request := privateGroupCoreRequest(r)
	if r.RequestID == "" || r.RequestID != owner.OperationID() {
		return PrivateGroupIdentity{}, facade.ErrBadRequest
	}
	if err = request.Validate(); err != nil {
		return PrivateGroupIdentity{}, err
	}
	db, err := facade.GetSneatDB(ctx)
	if err != nil {
		return PrivateGroupIdentity{}, err
	}
	var result PrivateGroupIdentity
	err = db.RunReadwriteTransaction(ctx, func(cctx context.Context, tx dal.ReadwriteTransaction) error {
		result = PrivateGroupIdentity{}
		cctx = dal.NewContextWithTransaction(cctx, tx)
		user, e := privateGroupCreator(cctx, tx, owner)
		if e != nil {
			return e
		}
		params := facade4spaceus.CreateSpaceParams{User: user, Changes: new(record.Changes)}
		if e = facade4spaceus.CreateSpaceTxWorker(cctx, tx, time.Now().UTC().Truncate(time.Microsecond), request, &params); e != nil {
			return e
		}
		// Actual Core system creation never queues personal user updates.
		// Stored user indexes are still checked below on creation and replay.
		if e = validatePrivateGroupSpace(params.Space, user); e != nil {
			return e
		}
		var receipt facade4spaceus.SystemChildReceipt
		if params.Created {
			receipt, e = markPreparedPrivateGroup(&params)
		} else {
			receipt, e = readPrivateGroupRecords(cctx, tx, params.Space)
		}
		if e != nil {
			return e
		}
		result = privateGroupIdentity(params.Space, receipt)
		if params.Created {
			if e = dal.ApplyChanges(cctx, tx, params.Changes); e != nil {
				return fmt.Errorf("commit native private group: %w", e)
			}
		}
		return nil
	})
	if err != nil {
		return PrivateGroupIdentity{}, err
	}
	return result, nil
}

// verifyPrivateGroup reuses the real Core creation replay verifier. Reading the
// existing immutable receipt does not confer authority: current native claims,
// system GateOwner, operation, creator and parent are checked by Core again.
func verifyPrivateGroup(ctx context.Context, tx dal.ReadwriteTransaction, owner c.GateOwner, want PrivateGroupIdentity) (dbo4spaceus.SpaceEntry, error) {
	user, err := privateGroupCreator(ctx, tx, owner)
	if err != nil {
		return dbo4spaceus.SpaceEntry{}, err
	}
	space := dbo4spaceus.NewSpaceEntry(want.SpaceID)
	if err = tx.Get(ctx, space.Record); err != nil {
		return space, err
	}
	if err = validatePrivateGroupSpace(space, user); err != nil {
		return space, err
	}
	receipt, err := readPrivateGroupRecords(ctx, tx, space)
	if err != nil {
		return space, err
	}
	actual := privateGroupIdentity(space, receipt)
	want.CreatedAtUTC = want.CreatedAtUTC.UTC().Truncate(time.Microsecond)
	if actual != want {
		return space, facade.ErrForbidden
	}
	request := dto4spaceus.CreateSpaceRequest{Type: space.Data.Type, GroupKind: space.Data.GroupKind, Title: space.Data.Title, RequestID: receipt.RequestID}
	params := facade4spaceus.CreateSpaceParams{User: user, Changes: new(record.Changes)}
	if err = facade4spaceus.CreateSpaceTxWorker(ctx, tx, time.Now().UTC().Truncate(time.Microsecond), request, &params); err != nil {
		return space, err
	}
	if params.Created || params.Space.ID != space.ID || len(params.RecordsToInsert()) != 0 || len(params.UserUpdates) != 0 {
		return space, facade.ErrForbidden
	}
	return space, nil
}
