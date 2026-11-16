package facade4contactus

import (
	"context"
	"fmt"
	"slices"

	"github.com/dal-go/dalgo/dal"
	dalrecord "github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// EnsureSpaceMember idempotently promotes an existing contact to a generic
// space member. When UserID is supplied it also binds that contact to the user
// and updates the authoritative space/user membership indexes atomically.
//
// This is an internal facade, not an HTTP endpoint. Callers selecting
// SpaceMembershipBySelfJoin must first enforce their extension's join policy.
func EnsureSpaceMember(
	ctx facade.ContextWithUser,
	request dto4contactus.EnsureSpaceMemberRequest,
) error {
	if ctx == nil {
		panic("ctx cannot be nil")
	}
	if err := request.Validate(); err != nil {
		return err
	}
	actorUserID := ctx.User().GetUserID()
	workerCtx := ctx
	if request.Authorisation == dto4contactus.SpaceMembershipBySelfJoin {
		if request.UserID != actorUserID {
			return fmt.Errorf("%w: self-join userID must match the authenticated user", facade.ErrForbidden)
		}
		// A self-joining user is not in space.userIDs yet by definition: the
		// caller has already evaluated its own extension's join policy (the
		// proof of eligibility), and request.UserID == actorUserID above is
		// what confines this to the authenticated user's own membership.
		workerCtx = facade.SpaceAccessAuthorizedByCaller(ctx)
	}
	return dal4contactus.RunContactWorker(
		workerCtx,
		request.ContactRequest,
		func(
			txCtx facade.ContextWithUser,
			tx dal.ReadwriteTransaction,
			params *dal4contactus.ContactWorkerParams,
		) error {
			if err := ensureSpaceMemberTx(txCtx, tx, params, request, actorUserID); err != nil {
				return err
			}
			// Initialize legacy epochs only after current membership authorization.
			if params.Contact.Data.MembershipGeneration == "" || params.Contact.Data.BindingGeneration == "" {
				params.InitializeAuthority = true
			}

			return nil
		},
	)
}

func ensureSpaceMemberTx(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	params *dal4contactus.ContactWorkerParams,
	request dto4contactus.EnsureSpaceMemberRequest,
	actorUserID string,
) error {
	var targetUser dbo4userus.UserEntry
	var additionalRecords []dalrecord.Record
	if request.UserID != "" {
		targetUser = dbo4userus.NewUserEntry(request.UserID)
		additionalRecords = append(additionalRecords, targetUser.Record)
	}
	if err := params.GetRecords(ctx, tx, additionalRecords...); err != nil {
		return fmt.Errorf("failed to load membership records: %w", err)
	}
	if !params.Contact.Record.Exists() {
		return fmt.Errorf("%w: contact does not exist", facade.ErrBadRequest)
	}
	// An archived or deleted contact may still have a brief left behind; the
	// user must not gain the space through it.
	if params.Contact.Data.Status != dbmodels.StatusActive {
		return fmt.Errorf("%w: contact is not active", facade.ErrBadRequest)
	}
	contactBrief := params.SpaceModuleEntry.Data.GetContactBriefByContactID(request.ContactID)
	if contactBrief == nil {
		return fmt.Errorf("%w: contact brief does not exist", facade.ErrBadRequest)
	}
	if err := authorizeEnsureSpaceMember(params, request, actorUserID); err != nil {
		return err
	}

	// An excluded contact or an ex-member is not re-admitted as it stands:
	// its membership would count as ended (holdsEndedRole) the moment it was
	// granted, and the next role edit of the contact would revoke it again.
	// The excluded/ex-member role is removed first, through update_contact.
	// Either copy counts: the document's roles or its brief's.
	if holdsEndedMembershipRole(params.SpaceModuleEntry.Data, params.Contact) {
		return fmt.Errorf("%w: contact is excluded from the space or is an ex-member; remove that role before admitting it",
			facade.ErrBadRequest)
	}

	// The user admitted: the one requested or, when none is, the user the
	// contact is already bound to (Carbon review M5, round 3). A bound contact
	// promoted without request.UserID used to get its roles while its user
	// stayed out of space.userIDs and without a brief of the space.
	userID := request.UserID
	if userID == "" {
		bound := bindingOf(params.SpaceModuleEntry.Data, params.Contact).UserIDs()
		if len(bound) > 1 {
			// A split binding (old data) names two users: neither is admitted.
			return fmt.Errorf("%w: contact is bound to two users", facade.ErrBadRequest)
		}
		if len(bound) == 1 {
			userID = bound[0]
			// Still the read phase: nothing has been written yet.
			targetUser = dbo4userus.NewUserEntry(userID)
			if err := tx.GetMulti(ctx, []dalrecord.Record{targetUser.Record}); err != nil {
				return fmt.Errorf("failed to load the bound user: %w", err)
			}
		}
	}

	grant := roleWrite{grant: []string{const4contactus.SpaceMemberRoleMember}}
	if request.Owner {
		grant.grant = append(grant.grant, const4contactus.SpaceMemberRoleOwner, const4contactus.SpaceMemberRoleContributor)
	}
	updateContactMembershipRoles(params, contactBrief, grant)

	if userID == "" || (request.UserID == "" && !targetUser.Record.Exists()) {
		// Nobody to admit: an unbound contact, or one bound to a user who has
		// no user record yet.
		return nil
	}
	if !targetUser.Record.Exists() {
		return fmt.Errorf("%w: target user does not exist", facade.ErrBadRequest)
	}
	if params.Contact.Data.UserID != "" && params.Contact.Data.UserID != userID {
		return fmt.Errorf("%w: contact is already bound to another user", facade.ErrBadRequest)
	}
	if contactBrief.UserID != "" && contactBrief.UserID != userID {
		return fmt.Errorf("%w: contact brief is already bound to another user", facade.ErrBadRequest)
	}
	if err := refuseSecondUserBinding(params.SpaceModuleEntry.Data, request.ContactID, userID); err != nil {
		return err
	}

	updateContactUserBinding(params, contactBrief, userID)
	moduleUserUpdates := params.SpaceModuleEntry.Data.AddUserID(userID)
	if len(moduleUserUpdates) > 0 {
		params.MembershipChanged = true
	}
	params.AddSpaceModuleUpdates(moduleUserUpdates...)
	if updates := params.Space.Data.AddUserID(userID); len(updates) > 0 {
		params.MembershipChanged = true
		params.SpaceUpdates = append(params.SpaceUpdates, updates...)
		params.Space.Record.MarkAsChanged()
	}

	if !slices.Contains(targetUser.Data.SpaceIDs, string(request.SpaceID)) || targetUser.Data.GetUserSpaceInfoByID(request.SpaceID) == nil {
		params.MembershipChanged = true
	}
	if existingBrief := targetUser.Data.GetUserSpaceInfoByID(request.SpaceID); existingBrief != nil &&
		existingBrief.UserContactID != "" && existingBrief.UserContactID != request.ContactID {
		return fmt.Errorf("%w: user's space brief points to another contact", facade.ErrBadRequest)
	}
	// The user's brief takes the roles this route grants (invariant 7): an
	// existing brief takes the grant on its own roles, as on main, and keeps
	// an authority-conferring role only while both contact copies hold it; a
	// new one is built from the standing roles of the contact's two copies,
	// which carry an authority-conferring role only when both hold it. A role the
	// request did not name never moves from the contact onto the user record
	// (Fable review round 6, blocker 1).
	var userRoles []string
	if existingBrief := targetUser.Data.GetUserSpaceInfoByID(request.SpaceID); existingBrief != nil {
		userRoles = grant.ontoUserBrief(existingBrief.Roles, params.Contact.Data.Roles, contactBrief.Roles)
	} else {
		userRoles = grant.fresh(userBriefCopy, params.Contact.Data.Roles, contactBrief.Roles)
	}
	userBrief := &dbo4userus.UserSpaceBrief{
		SpaceBrief:    params.Space.Data.SpaceBrief,
		UserContactID: request.ContactID,
		Roles:         userRoles,
	}
	userUpdates := targetUser.Data.SetSpaceBrief(request.SpaceID, userBrief)
	userUpdates = append(userUpdates, update.ByFieldName("timestamp", params.Started))
	if err := targetUser.Data.Validate(); err != nil {
		return fmt.Errorf("target user is invalid after adding space membership: %w", err)
	}
	params.RecordUpdates = append(params.RecordUpdates, dalrecord.Updates{
		Record:  targetUser.Record,
		Updates: userUpdates,
	})
	return nil
}

// authorizeEnsureSpaceMember is the gate of ensure_space_member, before
// anything is written.
//
//   - By a manager: the caller must manage membership (callerAuthority,
//     resolved the one way); request.Owner needs authorizeOwnerGrant; and
//     BINDING a user onto a contact that holds an authority-conferring role
//     on either copy, which hands that user the role, needs the role-write
//     rule, as an invite onto such a contact does (AuthorizeInviteToContact):
//     an elevated caller, never onto their own contact (Fable review round 6,
//     major 2). A contact already the bound user's own is not a new binding.
//   - By self-join: the caller's extension has applied its join policy, but
//     a contact holding an authority-conferring role is joined only when it
//     is already the caller's own; a self-join never binds a user onto one.
func authorizeEnsureSpaceMember(params *dal4contactus.ContactWorkerParams, request dto4contactus.EnsureSpaceMemberRequest, actorUserID string) error {
	module, contact := params.SpaceModuleEntry.Data, params.Contact
	authority := authorityRolesOf(module, contact)
	binding := bindingOf(module, contact)
	if request.Authorisation == dto4contactus.SpaceMembershipBySelfJoin {
		if len(authority) > 0 && !binding.OwnedBy(actorUserID) {
			return fmt.Errorf("%w: a self-join cannot bind a user onto a contact holding an authority-conferring role",
				facade.ErrForbidden)
		}
		return nil
	}
	// params.UserID() is actorUserID on this branch.
	caller := callerAuthorityOverContact(params.ContactusSpaceWorkerParams, contact)
	if !caller.CanManage() {
		return errSpaceMembershipManagementRequired()
	}
	bindsYourself := caller.TargetIsCaller() || request.UserID == actorUserID
	if request.Owner {
		if err := authorizeOwnerGrant(caller, bindsYourself); err != nil {
			return err
		}
	}
	if len(authority) > 0 && request.UserID != "" && !binding.OwnedBy(request.UserID) {
		return facade4invitus.ValidateSpaceMemberRoleWrite(caller.Roles(), bindsYourself, authority, nil)
	}
	return nil
}

// authorizeOwnerGrant gates request.Owner, which writes owner and
// contributor onto the contact (Fable review round 5, finding 6): only an
// elevated caller (owner, admin, creator) may write owner, as on
// update_contact; and onto their OWN contact only a caller who already holds
// owner, who gains nothing by it (the space-creation flow of an extension
// that makes its founder the owner of their contact).
func authorizeOwnerGrant(caller callerAuthority, targetIsCaller bool) error {
	if !caller.IsElevated() {
		return fmt.Errorf("%w: only a space owner, admin or creator may make a member an owner", facade.ErrForbidden)
	}
	if targetIsCaller && !caller.HasRole(const4contactus.SpaceMemberRoleOwner) {
		return facade4invitus.ErrCannotElevateOwnContact
	}
	return nil
}

// errSpaceMembershipManagementRequired is the ONE refusal every
// callerAuthority.CanManage gate emits -- ensureSpaceMemberTx's
// SpaceMembershipByManager branch (the ADD side) and validateContactArchive
// (the REMOVE side).
//
// Its role list names exactly facade4invitus.AuthorityConferringSpaceMemberRoles,
// the table callerAuthority.CanManage consults. The two strings this replaces were
// separate literals that BOTH omitted `creator` -- so a space's founder, who
// passes the gate, was told a role they hold is not one of the accepted ones.
// One constructor keeps the message and the table from drifting again;
// TestSpaceMembershipManagementRefusal_NamesEveryAuthorityConferringRole fails
// if a role is ever added to the table without being named here.
func errSpaceMembershipManagementRequired() error {
	return fmt.Errorf(
		"%w: owner, admin, creator, or contributor role is required to manage space membership",
		facade.ErrForbidden)
}

// updateContactMembershipRoles gives the contact's document and brief the
// roles grant names, each on its own roles (roleWrite.onto).
func updateContactMembershipRoles(
	params *dal4contactus.ContactWorkerParams,
	brief *briefs4contactus.ContactBrief,
	grant roleWrite,
) {
	if roles := grant.onto(documentCopy, params.Contact.Data.Roles); !slices.Equal(roles, params.Contact.Data.Roles) {
		params.Contact.Data.Roles = roles
		params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("roles", roles))
	}
	if roles := grant.onto(briefCopy, brief.Roles); !slices.Equal(roles, brief.Roles) {
		brief.Roles = roles
		params.AddSpaceModuleUpdates(update.ByFieldPath([]string{"contacts", params.Contact.ID, "roles"}, roles))
	}
}

func updateContactUserBinding(
	params *dal4contactus.ContactWorkerParams,
	brief *briefs4contactus.ContactBrief,
	userID string,
) {
	if params.Contact.Data.UserID != userID {
		params.Contact.Data.UserID = userID
		params.Contact.Data.Joined = true
		params.ContactUpdates = append(
			params.ContactUpdates,
			update.ByFieldName("userID", userID),
			update.ByFieldName("joined", true),
		)
	}
	if brief.UserID != userID || !brief.Joined {
		brief.UserID = userID
		brief.Joined = true
		params.AddSpaceModuleUpdates(
			update.ByFieldPath([]string{"contacts", params.Contact.ID, "userID"}, userID),
			update.ByFieldPath([]string{"contacts", params.Contact.ID, "joined"}, true),
		)
	}
}

// holdsEndedMembershipRole reports whether contact holds "excluded" or
// "ex-member" on its document or on its brief in module: a contact whose
// membership was ended by a manager and must not be re-admitted as it stands.
func holdsEndedMembershipRole(module *dbo4contactus.ContactusSpaceDbo, contact dal4contactus.ContactEntry) bool {
	brief := module.GetContactBriefByContactID(contact.ID)
	return holdsEndedRole(contact.Data.Roles) || (brief != nil && holdsEndedRole(brief.Roles))
}
