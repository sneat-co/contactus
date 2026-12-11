package dal4contactus

import (
	"context"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/memberremoval4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// briefMembership is the part of a contact's Space brief that binds a user
// as a member: the user it names and whether it carries the member role.
type briefMembership struct {
	userID string
	member bool
}

func newBriefMembership(brief *briefs4contactus.ContactBrief) briefMembership {
	if brief == nil {
		return briefMembership{}
	}
	return briefMembership{userID: brief.UserID, member: slices.Contains(brief.Roles, const4contactus.SpaceMemberRoleMember)}
}

func (b briefMembership) bindsMember() bool {
	return b.userID != "" && b.member
}

// contactDeparture is what one contact transition says about who leaves.
type contactDeparture struct {
	contactID   string
	docBefore   *contract4contactus.ContactAuthorityState // nil: no contact document before
	docAfter    contract4contactus.ContactAuthorityState
	briefBefore briefMembership
	briefAfter  briefMembership
	// lostAccess are users the writer removed from the Space's userIDs in the
	// same transaction. They have left the Space whatever any brief says.
	lostAccess []string
}

// departedUsers lists, once each, the users whose membership of the Space
// ends with this transition:
//   - every lostAccess user;
//   - the user the contact document bound as an active member before, unless
//     it still does after;
//   - the user the contact's brief bound with the member role before, unless
//     it still does after.
//
// A document or brief candidate is dropped while another contact's brief in
// the Space (module, after the transition's in-memory changes) still binds
// them with the member role: cleaning up a stale or duplicate contact does not
// end the membership the user holds through their current one.
func (d contactDeparture) departedUsers(module *dbo4contactus.ContactusSpaceDbo) (userIDs []string) {
	add := func(userID string) {
		if userID != "" && !slices.Contains(userIDs, userID) {
			userIDs = append(userIDs, userID)
		}
	}
	for _, userID := range d.lostAccess {
		add(userID)
	}
	var candidates []string
	if d.docBefore != nil && isActiveMember(*d.docBefore) && (!isActiveMember(d.docAfter) || d.docAfter.UserID != d.docBefore.UserID) {
		candidates = append(candidates, d.docBefore.UserID)
	}
	if d.briefBefore.bindsMember() && (!d.briefAfter.bindsMember() || d.briefAfter.userID != d.briefBefore.userID) {
		candidates = append(candidates, d.briefBefore.userID)
	}
	for _, userID := range candidates {
		if !bindsMemberElsewhere(module, d.contactID, userID) {
			add(userID)
		}
	}
	return userIDs
}

func isActiveMember(state contract4contactus.ContactAuthorityState) bool {
	return state.UserID != "" && state.Member && state.Status == string(dbmodels.StatusActive)
}

func bindsMemberElsewhere(module *dbo4contactus.ContactusSpaceDbo, contactID, userID string) bool {
	for id, brief := range module.Contacts {
		if id != contactID && brief != nil && brief.UserID == userID && slices.Contains(brief.Roles, const4contactus.SpaceMemberRoleMember) {
			return true
		}
	}
	return false
}

// RecordContactAuthorityTransition is for bulk writers that update contact
// documents themselves (DeleteContact, SetContactsStatus). It inserts the
// authority event of the transition from before to base, and when the
// transition ends a user's membership of the Space, enqueues the
// member-removal hook (memberremoval4contactus) in the same transaction, with
// the event as the proof that the change committed. briefBefore is the
// contact's brief as it was before the transaction changed anything; module
// is the Space's contacts module record with the transaction's in-memory
// changes already applied. It performs no reads.
func RecordContactAuthorityTransition(ctx context.Context, tx dal.ReadwriteTransaction, module *dbo4contactus.ContactusSpaceDbo, spaceID coretypes.SpaceID, contactID string, before *contract4contactus.ContactAuthorityState, briefBefore *briefs4contactus.ContactBrief, base briefs4contactus.ContactBase, at time.Time) error {
	departure := contactDeparture{
		contactID:   contactID,
		docBefore:   before,
		docAfter:    NewContactAuthorityState(base),
		briefBefore: newBriefMembership(briefBefore),
		briefAfter:  newBriefMembership(module.Contacts[contactID]),
	}
	return recordContactAuthorityTransition(ctx, tx, spaceID, contactID, before, base, at, departure.departedUsers(module))
}

func recordContactAuthorityTransition(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, contactID string, before *contract4contactus.ContactAuthorityState, base briefs4contactus.ContactBase, at time.Time, departed []string) error {
	eventID, err := insertContactAuthorityEvent(ctx, tx, spaceID, contactID, base, at, contract4contactus.ClassifyContactAuthorityTransition(before, NewContactAuthorityState(base)))
	if err != nil {
		return err
	}
	return enqueueMemberRemovals(ctx, spaceID, contactID, departed, eventID)
}

// recordDepartureWithoutContact covers a departure through a contact that has
// a brief but no document. It inserts an authority event for the contact as
// gone (unbound, not a member, deleted), with authority epochs drawn fresh for
// this transaction attempt, so the hook's tasks have the same commit proof as
// any other departure.
func recordDepartureWithoutContact(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, contactID string, at time.Time, departed []string) error {
	gone := briefs4contactus.ContactBase{Status: dbmodels.StatusDeleted}
	gone.RotateAuthorityGenerations()
	eventID, err := insertContactAuthorityEvent(ctx, tx, spaceID, contactID, gone, at, contract4contactus.ContactAuthorityTransitionNative)
	if err != nil {
		return err
	}
	return enqueueMemberRemovals(ctx, spaceID, contactID, departed, eventID)
}

func enqueueMemberRemovals(ctx context.Context, spaceID coretypes.SpaceID, contactID string, userIDs []string, proofEventID string) error {
	for _, userID := range userIDs {
		if err := memberremoval4contactus.Enqueue(ctx, memberremoval4contactus.Departure{SpaceID: spaceID, ContactID: contactID, UserID: userID, ProofEventID: proofEventID}); err != nil {
			return err
		}
	}
	return nil
}
