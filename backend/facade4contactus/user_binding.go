package facade4contactus

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
)

// refuseSecondUserBinding is the one check of the owner rule of 2026-11-16:
// "a user can be linked only to a single contact in a space".
//
// The invariant: within one Space, at most one contact that has a brief in the
// Space's contactus record (spaces/{s}/ext/contactus contacts.<id>) is bound to
// a given user. Every authority gate resolves a caller through those briefs
// (contactIDsBoundToUser here, facade4invitus contactBriefByUserID on the
// invite paths).
//
// A contact with no brief -- archived, deleted, or removed by
// remove_space_member, whose documents keep their userID -- grants nothing.
// It gets a brief back only through a writer that calls this check first
// (set_contacts_status active, update_contact rebuilding a missing brief), so
// it can never come back as a second binding.
//
// contactID is the contact being bound or given its brief back ("" for one
// that does not exist yet). It returns a validation error (facade.ErrBadRequest)
// if any OTHER brief is bound to userID; every match counts, whatever order the
// map yields.
func refuseSecondUserBinding(module *dbo4contactus.ContactusSpaceDbo, contactID, userID string) error {
	for _, id := range contactIDsBoundToUser(module, userID) {
		if id != contactID {
			return fmt.Errorf("%w: a user can be linked only to a single contact in a space; the user is already linked to contact %s",
				facade.ErrBadRequest, id)
		}
	}
	return nil
}

// boundUserID is THE answer to "which user is this contact bound to": its
// document's userID or, where the document has none, its brief's (the two
// copies drifted). Every authorization decision, role strip, access
// revocation and "is the target the caller" test asks this function, and a
// route that removes briefs asks it before the first brief leaves the
// in-memory record (endMemberships).
func boundUserID(module *dbo4contactus.ContactusSpaceDbo, contact dal4contactus.ContactEntry) string {
	if contact.Data.UserID != "" {
		return contact.Data.UserID
	}
	if brief := module.GetContactBriefByContactID(contact.ID); brief != nil {
		return brief.UserID
	}
	return ""
}

// contactIDsBoundToUser returns the ids of every brief bound to userID,
// LEAST authority first, then by id: the same order facade4invitus resolves a
// caller in (contactIDsBoundToUserID there). There is at most one outside old
// data (refuseSecondUserBinding). An empty userID matches nothing.
func contactIDsBoundToUser(module *dbo4contactus.ContactusSpaceDbo, userID string) []string {
	if userID == "" {
		return nil
	}
	var ids []string
	for id, brief := range module.Contacts {
		if brief.UserID == userID {
			ids = append(ids, id)
		}
	}
	sortLeastAuthorityFirst(module, ids)
	return ids
}

// sortLeastAuthorityFirst sorts the ids of briefs in module least authority
// first (no elevated role before one, no management authority before it),
// then by id.
func sortLeastAuthorityFirst(module *dbo4contactus.ContactusSpaceDbo, ids []string) {
	slices.SortFunc(ids, func(a, b string) int {
		ar, br := module.Contacts[a].Roles, module.Contacts[b].Roles
		if c := compareFalseFirst(facade4invitus.HasElevatedSpaceMemberRole(ar), facade4invitus.HasElevatedSpaceMemberRole(br)); c != 0 {
			return c
		}
		if c := compareFalseFirst(facade4invitus.HasSpaceManagementAuthority(ar), facade4invitus.HasSpaceManagementAuthority(br)); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
}

func compareFalseFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case !a:
		return -1
	default:
		return 1
	}
}

// callerContact is the caller's own contact the caller's authority is read
// from: the least authoritative of the briefs bound to the caller
// (contactIDsBoundToUser), or "" and nil. A caller holding a stale elevated
// duplicate never passes a gate by luck of map order.
func callerContact(module *dbo4contactus.ContactusSpaceDbo, callerUserID string) (contactID string, brief *briefs4contactus.ContactBrief) {
	if ids := contactIDsBoundToUser(module, callerUserID); len(ids) > 0 {
		return ids[0], module.Contacts[ids[0]]
	}
	return "", nil
}

// callerAuthorityOverContact resolves, for contact, the caller's OWN brief in
// the same space (the thing every role gate in this package reads as
// authority) and whether contact IS the caller's own.
//
// The caller's contacts are the briefs bound to the caller and, when contact
// is bound to the caller (boundUserID: its document, or its brief when the
// document has none), contact itself. Authority is the LEAST of them
// (sortLeastAuthorityFirst), and contact is the caller's own when it is any
// of them. Nothing depends on map iteration order.
//
// validateContactRoleWrite and authorizeMembershipChange both resolve the
// caller here, so no two gates can disagree on who the caller is.
func callerAuthorityOverContact(
	params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry,
) (brief *briefs4contactus.ContactBrief, targetIsCaller bool) {
	module, callerUserID := params.SpaceModuleEntry.Data, params.UserID()
	ids := contactIDsBoundToUser(module, callerUserID)
	targetIsCaller = slices.Contains(ids, contact.ID)
	if bound := boundUserID(module, contact); !targetIsCaller && bound != "" && bound == callerUserID {
		// Bound to the caller by its document only: the caller's own too, and
		// its brief, if it has one, counts towards the caller's authority.
		targetIsCaller = true
		if module.HasContact(contact.ID) {
			ids = append(ids, contact.ID)
			sortLeastAuthorityFirst(module, ids)
		}
	}
	if len(ids) > 0 {
		brief = module.Contacts[ids[0]]
	}
	return brief, targetIsCaller
}

// authorizeBoundContactWrite gates a change of the status, roles or binding of
// contact: when it is bound to a user, only that user or a membership manager
// may make it (authorizeMembershipChange). A plain member may never change
// them on a contact bound to another user. A contact bound to nobody needs no
// authority beyond the route's own.
func authorizeBoundContactWrite(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry) error {
	if boundUserID(params.SpaceModuleEntry.Data, contact) == "" {
		return nil
	}
	return authorizeMembershipChange(params, contact)
}

// authorizeBoundContactWrites applies authorizeBoundContactWrite to each of
// contacts, before anything is written.
func authorizeBoundContactWrites(params *dal4contactus.ContactusSpaceWorkerParams, contacts []dal4contactus.ContactEntry) error {
	for _, contact := range contacts {
		if err := authorizeBoundContactWrite(params, contact); err != nil {
			return err
		}
	}
	return nil
}

// authorizeBriefRestore gates giving contact, which has no brief, its brief
// back from its document: set_contacts_status active and update_contact. The
// brief carries the document's userID (boundUserID, as there is no brief), so
// it makes the binding count again: it needs authority over the contact
// (authorizeBoundContactWrite) and must not be a second binding
// (refuseSecondUserBinding).
func authorizeBriefRestore(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry) error {
	if err := authorizeBoundContactWrite(params, contact); err != nil {
		return err
	}
	return refuseSecondUserBinding(params.SpaceModuleEntry.Data, contact.ID, boundUserID(params.SpaceModuleEntry.Data, contact))
}
