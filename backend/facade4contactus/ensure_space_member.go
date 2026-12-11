package facade4contactus

import (
	"context"
	"fmt"
	"slices"

	"github.com/dal-go/dalgo/dal"
	dalrecord "github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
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

	// A normal membership operation must never attach or reactivate a
	// server-assigned role from a stale contact or user projection.
	var userRolesBefore []string
	if targetUser.Data != nil {
		if info := targetUser.Data.GetUserSpaceInfoByID(request.SpaceID); info != nil {
			userRolesBefore = info.Roles
		}
	}
	projections := slices.Concat(params.Contact.Data.Roles, contactBrief.Roles, userRolesBefore)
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
	if existingContactID, _ := params.SpaceModuleEntry.Data.GetContactBriefByUserID(request.UserID); existingContactID != "" &&
		existingContactID != request.ContactID {
		return fmt.Errorf("%w: user is already represented by another contact", facade.ErrBadRequest)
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

// authorizeMembershipEnd gates the bulk writers (DeleteContact,
// SetContactsStatus) when they end a user's membership through a contact --
// an active, user-bound member document, or a brief (briefBefore, as it was
// before the change) that binds a user with the member role -- by the same
// rule authorizeMembershipChange applies to RemoveSpaceMember and
// ArchiveContact. Without it, any member of a Space could delete or archive
// another member's contact -- the payer's included -- and so trigger every
// extension's member-removal hook (seat release, payer-left cancellation).
// Any other contact passes. Call it before the writer removes any brief: the
// caller's own authority is read from the briefs.
func authorizeMembershipEnd(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry, briefBefore *briefs4contactus.ContactBrief) error {
	if len(dal4contactus.MembershipHolders(contact.Data.ContactBase, briefBefore)) == 0 {
		return nil
	}
	var briefUserID string
	if briefBefore != nil {
		briefUserID = briefBefore.UserID
	}
	return authorizeActingOnMembers(params, contact.Data.UserID, briefUserID)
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
