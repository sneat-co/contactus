package dal4contactus

import (
	"context"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/memberremoval4contactus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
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

// UserSpaceContacts is the member-removal hook's evidence about duplicate
// bindings: for each user whose record a writer read before its first write,
// the contact that user's own record names as theirs in the Space ("" when it
// names none). A user with no entry has no evidence: their departure is
// emitted.
type UserSpaceContacts map[string]string

// Note records what userID's own user record says about the Space.
func (u UserSpaceContacts) Note(spaceID coretypes.SpaceID, userID string, user *dbo4userus.UserDbo) {
	if brief := user.GetUserSpaceInfoByID(spaceID); brief != nil {
		u[userID] = brief.UserContactID
		return
	}
	u[userID] = ""
}

// ReadUserSpaceContacts reads the user records of userIDs ("" and repeats
// skipped) and returns what each existing one says about the Space. Firestore
// refuses a read after a write, so writers call it before their first write.
func ReadUserSpaceContacts(ctx context.Context, tx dal.ReadSession, spaceID coretypes.SpaceID, userIDs ...string) (UserSpaceContacts, error) {
	users, err := readUsers(ctx, tx, userIDs...)
	if err != nil {
		return nil, err
	}
	return userSpaceContactsOf(spaceID, users), nil
}

func userSpaceContactsOf(spaceID coretypes.SpaceID, users map[string]dbo4userus.UserEntry) UserSpaceContacts {
	evidence := make(UserSpaceContacts, len(users))
	for _, user := range users {
		if user.Record.Exists() {
			evidence.Note(spaceID, user.ID, user.Data)
		}
	}
	return evidence
}

// readUsers reads the user records of userIDs in one call, by user ID ("" and
// repeats skipped). A missing record is no error: its Record does not exist.
func readUsers(ctx context.Context, tx dal.ReadSession, userIDs ...string) (map[string]dbo4userus.UserEntry, error) {
	users := make(map[string]dbo4userus.UserEntry, len(userIDs))
	var records []record.Record
	for _, userID := range userIDs {
		if _, seen := users[userID]; userID == "" || seen {
			continue
		}
		user := dbo4userus.NewUserEntry(userID)
		users[userID] = user
		records = append(records, user.Record)
	}
	if len(records) == 0 {
		return users, nil
	}
	if err := tx.GetMulti(ctx, records); err != nil {
		return nil, err
	}
	return users, nil
}

// MembershipHolders lists the users a contact binds as a member: the user of
// its document when that document is an active member, and the user of its
// brief when the brief carries the member role. The users whose membership a
// change to the contact can end.
func MembershipHolders(doc briefs4contactus.ContactBase, brief *briefs4contactus.ContactBrief) (userIDs []string) {
	if state := NewContactAuthorityState(doc); isActiveMember(state) {
		userIDs = append(userIDs, state.UserID)
	}
	if b := newBriefMembership(brief); b.bindsMember() && !slices.Contains(userIDs, b.userID) {
		userIDs = append(userIDs, b.userID)
	}
	return userIDs
}

// contactDeparture is what one contact transition says about who leaves.
type contactDeparture struct {
	contactID   string
	docBefore   *contract4contactus.ContactAuthorityState // nil: no contact document before
	docAfter    contract4contactus.ContactAuthorityState
	briefBefore briefMembership
	briefAfter  briefMembership
	// lostAccess are users the writer actually removed from the Space's
	// userIDs in the same transaction. They have left the Space whatever any
	// brief or user record says.
	lostAccess   []string
	userContacts UserSpaceContacts
}

// departedUsers lists, once each, the users whose membership of the Space
// ends with this transition:
//   - every lostAccess user;
//   - the user the contact document bound as an active member before, unless
//     it still does after;
//   - the user the contact's brief bound with the member role before, unless
//     it still does after.
//
// When the document and the brief name different users, both are listed.
//
// The default is to list a user. A document or brief candidate is dropped
// only on the user's own evidence: their user record names a different
// contact as theirs in the Space, and that contact's brief (module, after the
// transition's in-memory changes) still binds them as a member. Cleaning up a
// stale duplicate contact does not end the membership the user holds through
// the contact their own record points to; a brief alone never suppresses.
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
		if !d.memberThroughOwnContact(module, userID) {
			add(userID)
		}
	}
	return userIDs
}

func isActiveMember(state contract4contactus.ContactAuthorityState) bool {
	return state.UserID != "" && state.Member && state.Status == string(dbmodels.StatusActive)
}

// memberThroughOwnContact reports whether userID's own user record names
// another contact as theirs and that contact's brief binds them as a member.
func (d contactDeparture) memberThroughOwnContact(module *dbo4contactus.ContactusSpaceDbo, userID string) bool {
	own := d.userContacts[userID]
	if own == "" || own == d.contactID {
		return false
	}
	brief := newBriefMembership(module.Contacts[own])
	return brief.bindsMember() && brief.userID == userID
}

// RecordContactAuthorityTransition is for bulk writers that update contact
// documents themselves (DeleteContact, SetContactsStatus). It inserts the
// authority event of the transition from before to base, and when the
// transition ends a user's membership of the Space, enqueues the
// member-removal hook (memberremoval4contactus) in the same transaction, with
// the event as the proof that the change committed. briefBefore is the
// contact's brief as it was before the transaction changed anything; module
// is the Space's contacts module record with the transaction's in-memory
// changes already applied; userContacts is what the writer read, before its
// first write, from the user records of the contact's MembershipHolders;
// lostAccess are the users the writer removed from the Space's userIDs
// through this contact, who depart whatever any brief or record says. It
// performs no reads.
func RecordContactAuthorityTransition(ctx context.Context, tx dal.ReadwriteTransaction, module *dbo4contactus.ContactusSpaceDbo, userContacts UserSpaceContacts, spaceID coretypes.SpaceID, contactID string, before *contract4contactus.ContactAuthorityState, briefBefore *briefs4contactus.ContactBrief, base briefs4contactus.ContactBase, at time.Time, lostAccess ...string) error {
	departure := contactDeparture{
		contactID:    contactID,
		lostAccess:   lostAccess,
		userContacts: userContacts,
		docBefore:    before,
		docAfter:     NewContactAuthorityState(base),
		briefBefore:  newBriefMembership(briefBefore),
		briefAfter:   newBriefMembership(module.Contacts[contactID]),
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
// any other departure. The event uses the existing authorityEvents collection
// and schema; no contact document is written, so no stored epoch matches the
// event's, and a consumer that rereads current authority finds no document,
// which means no membership through this contact.
//
// This amends the event contract in sneat-ext-contracts contract4contactus
// (ContactAuthorityEvent: "Store in the SAME transaction as the new contact
// epochs"; ClassifyContactAuthorityTransition: "emit a ContactAuthorityEvent
// only after a real server-owned epoch write") for this one case: a departure
// whose contact has no document. Where that wording and this one disagree,
// this one wins.
// Founder ruling, 2026-12-11, verbatim: "Synthetic event (Recommended)". Keep
// the synthetic deleted event in the existing events collection and schema,
// and amend the event contract to allow a departure with no contact document.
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
