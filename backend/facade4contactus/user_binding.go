package facade4contactus

import (
	"fmt"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
)

// refuseSecondUserBinding is the one check of the owner rule of 2026-11-16:
// "a user can be linked only to a single contact in a space".
//
// The invariant: within one Space, at most one contact that has a brief in the
// Space's contactus record (spaces/{s}/ext/contactus contacts.<id>) is bound to
// a given user. Every authority gate resolves a caller through those briefs
// (GetContactBriefByUserID here, facade4invitus contactBriefByUserID on the
// invite paths), so a second bound brief made a user an owner, or disarmed an
// owner, in a random share of requests.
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
	if userID == "" {
		return nil
	}
	for id, brief := range module.Contacts {
		if id != contactID && brief.UserID == userID {
			return fmt.Errorf("%w: a user can be linked only to a single contact in a space; the user is already linked to contact %s",
				facade.ErrBadRequest, id)
		}
	}
	return nil
}

// boundUserID is the user contact is bound to: its document's userID or,
// where the document has none, its brief's (the two copies drifted).
func boundUserID(module *dbo4contactus.ContactusSpaceDbo, contact dal4contactus.ContactEntry) string {
	if contact.Data.UserID != "" {
		return contact.Data.UserID
	}
	if brief := module.GetContactBriefByContactID(contact.ID); brief != nil {
		return brief.UserID
	}
	return ""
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
	return authorizeMembershipChange(&dal4contactus.ContactWorkerParams{ContactusSpaceWorkerParams: params, Contact: contact})
}

// authorizeBriefRestore gates giving contact, which has no brief, its brief
// back from its document: set_contacts_status active and update_contact. The
// brief carries the document's userID, so it makes the binding count again:
// it needs authority over the contact (authorizeBoundContactWrite) and must
// not be a second binding (refuseSecondUserBinding).
func authorizeBriefRestore(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry) error {
	if err := authorizeBoundContactWrite(params, contact); err != nil {
		return err
	}
	return refuseSecondUserBinding(params.SpaceModuleEntry.Data, contact.ID, contact.Data.UserID)
}
