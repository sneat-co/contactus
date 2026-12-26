package facade4contactus

import (
	"fmt"
	"maps"
	"slices"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
)

// Two rules protect a Space's owners (founder, 2026-12-26;
// spec/features/space-membership):
//
//   - REQ grantors-ended-by-grantors: a contributor manages members, but may
//     not archive, delete or remove a contact that holds owner, admin or
//     creator.
//   - REQ last-owner-stays: nobody, the owner included, may take a Space from
//     having an owner to having users but no owner.

// errLastOwner refuses a change that would leave a Space's users without an
// owner. The app and the bots show the text.
func errLastOwner() error {
	return fmt.Errorf("%w: a space must have an owner: make someone else an owner first, or archive the space", facade.ErrBadRequest)
}

// errOwnerOrAdminRequired refuses a caller with no grantor role who acts on a
// contact that holds one. The app and the bots show the text.
func errOwnerOrAdminRequired() error {
	return fmt.Errorf("%w: only an owner or admin can archive or remove an owner or admin: ask one of them to do it", facade.ErrForbidden)
}

// holdsGrantorRole reports whether the contact's document or its brief carries
// owner, admin or creator. Both count: when they have drifted apart, either
// one marks the contact as an owner's or an admin's.
func holdsGrantorRole(doc briefs4contactus.ContactBase, brief *briefs4contactus.ContactBrief) bool {
	return facade4invitus.HasElevatedSpaceMemberRole(doc.Roles) ||
		brief != nil && facade4invitus.HasElevatedSpaceMemberRole(brief.Roles)
}

// spaceHasOwner reports whether a brief that carries owner binds one of
// userIDs.
func spaceHasOwner(userIDs []string, briefs map[string]*briefs4contactus.ContactBrief) bool {
	for _, brief := range briefs {
		if brief != nil && brief.UserID != "" &&
			slices.Contains(brief.Roles, const4contactus.SpaceMemberRoleOwner) &&
			slices.Contains(userIDs, brief.UserID) {
			return true
		}
	}
	return false
}

// refuseLosingLastOwner refuses a change after which the Space would have the
// users usersAfter and the briefs briefsAfter, none of them an owner's, when it
// has an owner now. A Space that already has no owner is not blocked, so it
// can still be managed. Leaving no users at all is the caller's to refuse
// (refuseEmptyingSpace, refuseRemovalOfLastSpaceUser). Call it before the
// change is made in memory.
func refuseLosingLastOwner(params *dal4contactus.ContactusSpaceWorkerParams, usersAfter []string, briefsAfter map[string]*briefs4contactus.ContactBrief) error {
	if spaceHasOwner(params.Space.Data.UserIDs, params.SpaceModuleEntry.Data.Contacts) && !spaceHasOwner(usersAfter, briefsAfter) {
		return errLastOwner()
	}
	return nil
}

// refuseLosingLastOwnerByRoles applies refuseLosingLastOwner to a role edit
// that sets the roles of contactID's brief.
func refuseLosingLastOwnerByRoles(params *dal4contactus.ContactusSpaceWorkerParams, contactID string, roles []const4contactus.SpaceMemberRole) error {
	briefs := maps.Clone(params.SpaceModuleEntry.Data.Contacts)
	brief := *briefs[contactID]
	brief.Roles = roles
	briefs[contactID] = &brief
	return refuseLosingLastOwner(params, params.Space.Data.UserIDs, briefs)
}
