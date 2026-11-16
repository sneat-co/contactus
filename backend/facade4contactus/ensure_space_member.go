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
	if request.Authorisation == dto4contactus.SpaceMembershipByManager {
		_, actorBrief := callerContact(params.SpaceModuleEntry.Data, actorUserID)
		if !canManageMembership(actorBrief) {
			return errSpaceMembershipManagementRequired()
		}
	}

	// An excluded contact or an ex-member is not re-admitted as it stands:
	// its membership would count as ended (membershipEnded) the moment it was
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
		if userID = boundUserID(params.SpaceModuleEntry.Data, params.Contact); userID != "" {
			// Still the read phase: nothing has been written yet.
			targetUser = dbo4userus.NewUserEntry(userID)
			if err := tx.GetMulti(ctx, []dalrecord.Record{targetUser.Record}); err != nil {
				return fmt.Errorf("failed to load the bound user: %w", err)
			}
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
	// The user's brief carries the contact's roles -- all of them that a brief
	// can hold -- not just the ones granted now and not stale ones of an
	// earlier brief: a pre-promoted contact makes an admin, an earlier admin
	// brief of a since-demoted contact makes none (Carbon review M4).
	userRoles := userSpaceRolesOf(params.Contact.Data.Roles)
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
// contact's space membership: remove_space_member and archive_contact, and --
// per contact bound to a user, through authorizeBoundContactWrite -- every
// change of the roles, status or brief of such a contact: update_contact,
// delete_contact and set_contacts_status, cascades included.
//
// Either you manage membership in this space, or the contact is your own. The
// caller is resolved through callerAuthorityOverContact, the same helper
// validateContactRoleWrite uses, so no surface can develop its own subtly
// different idea of who the caller is. On every route the self branch is
// "leave the space": it only ever revokes the caller's own access. The rule
// itself must stay single.
func authorizeMembershipChange(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry) error {
	brief, targetIsCaller := callerAuthorityOverContact(params, contact)
	if targetIsCaller || canManageMembership(brief) {
		return nil
	}
	return errSpaceMembershipManagementRequired()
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

// holdsEndedMembershipRole reports whether contact holds "excluded" or
// "ex-member" on its document or on its brief in module: a contact whose
// membership was ended by a manager and must not be re-admitted as it stands.
func holdsEndedMembershipRole(module *dbo4contactus.ContactusSpaceDbo, contact dal4contactus.ContactEntry) bool {
	rolesOf := [][]string{contact.Data.Roles}
	if brief := module.GetContactBriefByContactID(contact.ID); brief != nil {
		rolesOf = append(rolesOf, brief.Roles)
	}
	for _, roles := range rolesOf {
		if slices.Contains(roles, const4contactus.SpaceMemberRoleExcluded) || slices.Contains(roles, const4contactus.SpaceMemberRoleExMember) {
			return true
		}
	}
	return false
}
