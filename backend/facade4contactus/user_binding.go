package facade4contactus

import (
	"fmt"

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
