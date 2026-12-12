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
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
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
	contactBrief := params.SpaceModuleEntry.Data.GetContactBriefByContactID(request.ContactID)
	if contactBrief == nil {
		return fmt.Errorf("%w: contact brief does not exist", facade.ErrBadRequest)
	}
	if request.Authorisation == dto4contactus.SpaceMembershipByManager {
		_, actorBrief := params.SpaceModuleEntry.Data.GetContactBriefByUserID(actorUserID)
		if !canManageMembership(actorBrief) {
			return errSpaceMembershipManagementRequired()
		}
	}

	var userRolesBefore []string
	if targetUser.Data != nil {
		if info := targetUser.Data.GetUserSpaceInfoByID(request.SpaceID); info != nil {
			userRolesBefore = info.Roles
		}
	}
	projections := slices.Concat(params.Contact.Data.Roles, contactBrief.Roles, userRolesBefore)

	// A self-join admits the caller as a member; it never makes them a manager
	// (REQ access-grant-channels, finding F13). The extension's join policy
	// decides who may become a member, not who may manage, so a self-join onto
	// a contact whose document or brief carries an authority-conferring role,
	// or by a user whose own record carries one for this Space, is refused:
	// binding them would hand them that role. Only the manager channel or an
	// invite may bind a user to a contact that confers authority. A Space user
	// re-joining the contact that already binds them confers nothing new (the
	// SSO sign-in flow repeats that on every sign-in) and stays allowed.
	if request.Authorisation == dto4contactus.SpaceMembershipBySelfJoin &&
		!isOwnRejoin(params, contactBrief, actorUserID) &&
		facade4invitus.HasSpaceManagementAuthority(projections) {
		return fmt.Errorf("%w: a self-join may not bind the caller to a contact that confers authority over the space", facade.ErrForbidden)
	}

	// A normal membership operation must never attach or reactivate a
	// server-assigned role from a stale contact or user projection.
	slices.Sort(projections)
	for _, role := range slices.Compact(projections) {
		if !facade4invitus.IsServerAssignedSpaceRole(request.SpaceID, role) {
			continue
		}
		if request.UserID == "" || request.UserID != params.Contact.Data.UserID || request.UserID != contactBrief.UserID {
			return facade.ErrForbidden
		}
		if err := dal4contactus.RequireCurrentMemberRole(ctx, tx, request.SpaceID, params.Space.Data.LifecycleEpoch, request.UserID, role); err != nil {
			return fmt.Errorf("%w: protected membership is not current: %w", facade.ErrForbidden, err)
		}
	}

	roles := []string{const4contactus.SpaceMemberRoleMember}
	if request.Owner {
		roles = append(
			roles,
			const4contactus.SpaceMemberRoleOwner,
			const4contactus.SpaceMemberRoleContributor,
		)
	}
	updateContactMembershipRoles(params, contactBrief, roles)

	if request.UserID == "" {
		return nil
	}
	if !targetUser.Record.Exists() {
		return fmt.Errorf("%w: target user does not exist", facade.ErrBadRequest)
	}
	if params.Contact.Data.UserID != "" && params.Contact.Data.UserID != request.UserID {
		return fmt.Errorf("%w: contact is already bound to another user", facade.ErrBadRequest)
	}
	if contactBrief.UserID != "" && contactBrief.UserID != request.UserID {
		return fmt.Errorf("%w: contact brief is already bound to another user", facade.ErrBadRequest)
	}
	// A user is bound by at most one contact (REQ one-binding-per-user). A
	// competing binding is another contact's brief or another contact's
	// active document: remove member leaves the removed user's document
	// bound, so the briefs alone do not show every binding (finding F10),
	// while an archived or deleted stale document binds nobody. Every
	// competing binding is checked, and only when this call would establish
	// a binding: a Space user re-joining a contact whose document and brief
	// already bind them establishes none, so the SSO re-sign-in stays
	// idempotent. A contact created pre-bound for a user who is not yet a
	// Space user (an internal path) is still checked here.
	if params.Contact.Data.UserID != request.UserID || contactBrief.UserID != request.UserID ||
		!slices.Contains(params.Space.Data.UserIDs, request.UserID) {
		for id, brief := range params.SpaceModuleEntry.Data.Contacts {
			if id != request.ContactID && brief != nil && brief.UserID == request.UserID {
				return fmt.Errorf("%w: user is already represented by another contact", facade.ErrBadRequest)
			}
		}
		boundDocIDs, err := activeContactIDsByUserID(ctx, tx, request.SpaceID, request.UserID)
		if err != nil {
			return err
		}
		for _, id := range boundDocIDs {
			if id != request.ContactID {
				return fmt.Errorf("%w: user is already bound to another contact", facade.ErrBadRequest)
			}
		}
	}

	updateContactUserBinding(params, contactBrief, request.UserID)
	moduleUserUpdates := params.SpaceModuleEntry.Data.AddUserID(request.UserID)
	if len(moduleUserUpdates) > 0 {
		params.MembershipChanged = true
	}
	params.AddSpaceModuleUpdates(moduleUserUpdates...)
	if updates := params.Space.Data.AddUserID(request.UserID); len(updates) > 0 {
		params.MembershipChanged = true
		params.SpaceUpdates = append(params.SpaceUpdates, updates...)
		params.Space.Record.MarkAsChanged()
	}

	if !slices.Contains(targetUser.Data.SpaceIDs, string(request.SpaceID)) || targetUser.Data.GetUserSpaceInfoByID(request.SpaceID) == nil {
		params.MembershipChanged = true
	}
	userRoles := mergeMembershipRoles(nil, roles)
	if existingBrief := targetUser.Data.GetUserSpaceInfoByID(request.SpaceID); existingBrief != nil {
		if existingBrief.UserContactID != "" && existingBrief.UserContactID != request.ContactID {
			return fmt.Errorf("%w: user's space brief points to another contact", facade.ErrBadRequest)
		}
		userRoles = mergeMembershipRoles(existingBrief.Roles, roles)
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

// isOwnRejoin reports whether a self-join is a Space user re-joining the
// contact whose document and brief already bind them.
func isOwnRejoin(params *dal4contactus.ContactWorkerParams, brief *briefs4contactus.ContactBrief, actorUserID string) bool {
	return slices.Contains(params.Space.Data.UserIDs, actorUserID) &&
		params.Contact.Data.UserID == actorUserID && brief.UserID == actorUserID
}

// canManageMembership reports whether brief's holder may manage the space's
// membership -- which includes minting owners, since EnsureSpaceMember honours
// request.Owner.
//
// It delegates to the SHARED authority table rather than keeping its own list.
// The two had drifted: this function counted `contributor` as a membership
// manager while the shared write gate let any member add `contributor` to their
// OWN contact, so a member could self-appoint into membership management. One
// table removes the drift by construction (core-modules v0.67.0).
//
// Behaviour delta: `creator` now qualifies too. That is the space's founder,
// who already holds owner from createSpace, so it grants nothing new -- it just
// stops the list disagreeing with itself.
func canManageMembership(brief *briefs4contactus.ContactBrief) bool {
	return brief != nil && facade4invitus.HasSpaceManagementAuthority(brief.Roles)
}

// errSpaceMembershipManagementRequired is the ONE refusal every
// canManageMembership gate emits -- ensureSpaceMemberTx's
// SpaceMembershipByManager branch (the ADD side) and validateContactArchive
// (the REMOVE side).
//
// Its role list names exactly facade4invitus.AuthorityConferringSpaceMemberRoles,
// the table canManageMembership consults. The two strings this replaces were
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

// authorizeMembershipChange is the shared gate for every route that REVOKES a
// contact's space membership: archive_contact (drops the member label) and
// remove_space_member (drops the label AND the access).
//
// Either you manage membership in this space, or every user the contact binds
// -- through its document or through its brief -- is you. Checking both
// bindings matters when they have drifted apart: remove_space_member evicts
// the brief's user and archive_contact strips the document's member role, so a
// contact whose document names the caller while its brief names someone else
// is not the caller's to revoke (see authorizeActingOnMembers).
//
// The two callers wrap this rather than inlining it because the SELF branch
// means different things to each -- self-archive drops a label and leaves
// access untouched, self-removal is genuinely "leave the space" -- and each
// wrapper documents its own. The rule itself must stay single.
func authorizeMembershipChange(params *dal4contactus.ContactWorkerParams) error {
	var briefUserID string
	if brief := params.SpaceModuleEntry.Data.Contacts[params.Contact.ID]; brief != nil {
		briefUserID = brief.UserID
	}
	return authorizeActingOnMembers(params.ContactusSpaceWorkerParams, params.Contact.Data.UserID, briefUserID)
}

// authorizeActingOnMembers passes when the caller can manage membership in the
// Space, or when every one of boundUserIDs that is set is the caller (and at
// least one is). It is the single SELF rule of the membership-ending gates.
func authorizeActingOnMembers(params *dal4contactus.ContactusSpaceWorkerParams, boundUserIDs ...string) error {
	callerUserID := params.UserID()
	self := false
	for _, userID := range boundUserIDs {
		if userID == "" {
			continue
		}
		if userID != callerUserID {
			self = false
			break
		}
		self = true
	}
	if self {
		return nil
	}
	if _, callerBrief := params.SpaceModuleEntry.Data.GetContactBriefByUserID(callerUserID); canManageMembership(callerBrief) {
		return nil
	}
	return errSpaceMembershipManagementRequired()
}

// authorizeBriefRecreation gates re-creating a contact's missing brief from
// its document, by a status restore or a contact edit (findings F3, F11). The
// brief would carry the document's roles, and every Contactus role gate reads
// authority from briefs, so this is a write of those roles: an
// authority-conferring role among them needs a caller with a grantor role,
// and nobody may write one onto a contact bound to them (REQ
// authority-roles-need-a-grantor; the same shared table update_contact uses).
// The brief is absent, so only the document can bind the caller.
func authorizeBriefRecreation(params *dal4contactus.ContactusSpaceWorkerParams, doc briefs4contactus.ContactBase) error {
	callerUserID := params.UserID()
	var callerRoles []const4contactus.SpaceMemberRole
	if _, callerBrief := params.SpaceModuleEntry.Data.GetContactBriefByUserID(callerUserID); callerBrief != nil {
		callerRoles = callerBrief.Roles
	}
	targetIsCaller := doc.UserID != "" && doc.UserID == callerUserID
	return facade4invitus.ValidateSpaceMemberRoleWrite(callerRoles, targetIsCaller, doc.Roles, nil)
}

// refuseSecondBrief refuses re-creating contactID's brief from its document
// when another contact's brief already binds the document's user (REQ
// one-binding-per-user; setRoles and contact-edit check 8b): the user may have
// been bound to another contact since this one ended.
func refuseSecondBrief(module *dbo4contactus.ContactusSpaceDbo, contactID, userID string) error {
	if userID == "" {
		return nil
	}
	for id, brief := range module.Contacts {
		if id != contactID && brief != nil && brief.UserID == userID {
			return fmt.Errorf("%w: the contact's user is bound to another contact", facade.ErrBadRequest)
		}
	}
	return nil
}

// userBoundElsewhere reports whether a contact other than contactID binds
// userID in the Space: by its brief, or by its active document (REQ
// one-binding-per-user; an archived or deleted document binds nobody). The
// documents come from the existing userID query, so call it before the
// transaction's first write. contactID "" means a contact being created.
func userBoundElsewhere(ctx context.Context, tx dal.ReadSession, spaceID coretypes.SpaceID, module *dbo4contactus.ContactusSpaceDbo, contactID, userID string) (bool, error) {
	if refuseSecondBrief(module, contactID, userID) != nil {
		return true, nil
	}
	ids, err := activeContactIDsByUserID(ctx, tx, spaceID, userID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(ids, func(id string) bool { return id != contactID }), nil
}

// briefBindsMember reports whether a Space brief binds a user with the member
// role.
func briefBindsMember(brief *briefs4contactus.ContactBrief) bool {
	return brief != nil && brief.UserID != "" && slices.Contains(brief.Roles, const4contactus.SpaceMemberRoleMember)
}

func updateContactMembershipRoles(
	params *dal4contactus.ContactWorkerParams,
	brief *briefs4contactus.ContactBrief,
	roles []string,
) {
	var contactRolesChanged bool
	var briefRolesChanged bool
	for _, role := range roles {
		contactRolesChanged = params.Contact.Data.AddRole(role) || contactRolesChanged
		briefRolesChanged = brief.AddRole(role) || briefRolesChanged
	}
	if contactRolesChanged {
		params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("roles", params.Contact.Data.Roles))
	}
	if briefRolesChanged {
		params.AddSpaceModuleUpdates(
			update.ByFieldPath([]string{"contacts", params.Contact.ID, "roles"}, brief.Roles),
		)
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

func mergeMembershipRoles(existing, additions []string) []string {
	roles := append([]string(nil), existing...)
	for _, addition := range additions {
		found := false
		for _, role := range roles {
			if role == addition {
				found = true
				break
			}
		}
		if !found {
			roles = append(roles, addition)
		}
	}
	return roles
}
