package facade4contactus

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/dal-go/dalgo/dal"
	dalrecord "github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/slice"
)

// membershipEnding is what a writer that ends contacts (DeleteContact,
// SetContactsStatus to archived or deleted, and ArchiveContact with a cascade
// of one) does to the users those contacts bind: it gates every ending, then ends the access of each Space user whose
// access the ending removes, exactly as RemoveSpaceMember does
// (spec/features/space-membership, policy endingByStatusOrDelete =
// revokeAccess; findings F4 and M3). Without it the brief went and the user
// kept access with no brief: a Space user nobody could see or manage.
//
// Use: newMembershipEnding with the whole cascade and the briefs before the
// change, then prepare (reads), then gate each cascade contact before any
// brief is removed, then refuseEmptyingSpace and refuseLosingLastOwner, then
// readUsers before the first write, then revoke after the writer's own writes, and pass
// lostAccess(contactID) to the contact's authority transition so the
// member-removal hook notifies the departure.
type membershipEnding struct {
	params       *dal4contactus.ContactusSpaceWorkerParams
	cascade      []dal4contactus.ContactEntry
	briefsBefore map[string]*briefs4contactus.ContactBrief

	records   map[string]dbo4userus.UserEntry       // user records of every user a cascade contact binds
	namedDocs map[string]dal4contactus.ContactEntry // documents of named contacts outside the cascade whose brief does not bind the user
	users     []string                              // users whose access ends, each once, in gate order
	evidence  []string                              // users whose records the hook needs: the revoked ones and every holder
	byContact map[string][]string                   // contact ID -> the users its ending revokes
	removed   []string                              // users actually removed from the Space's userIDs
}

func newMembershipEnding(params *dal4contactus.ContactusSpaceWorkerParams, cascade []dal4contactus.ContactEntry, briefsBefore map[string]*briefs4contactus.ContactBrief) *membershipEnding {
	return &membershipEnding{params: params, cascade: cascade, briefsBefore: briefsBefore, byContact: map[string][]string{}}
}

// prepare reads, in one round trip, the user records of every user a cascade
// contact's document or brief binds: the gate needs the reference each record
// holds to the user's contact, and the hook needs the records as evidence.
// Call it before the gates and before the writer's first write.
func (e *membershipEnding) prepare(ctx context.Context, tx dal.ReadSession) error {
	e.records = map[string]dbo4userus.UserEntry{}
	var records []dalrecord.Record
	note := func(userID string) {
		if _, ok := e.records[userID]; userID == "" || ok {
			return
		}
		user := dbo4userus.NewUserEntry(userID)
		e.records[userID] = user
		records = append(records, user.Record)
	}
	for _, contact := range e.cascade {
		note(contact.Data.UserID)
		if brief := e.briefsBefore[contact.ID]; brief != nil {
			note(brief.UserID)
		}
	}
	if len(records) == 0 {
		return nil
	}
	if err := tx.GetMulti(ctx, records); err != nil {
		return fmt.Errorf("failed to read the user records of the users the contacts bind: %w", err)
	}
	// A named contact outside the cascade whose brief cannot confirm the
	// binding is confirmed by its document (legacy drift: its brief went).
	e.namedDocs = map[string]dal4contactus.ContactEntry{}
	for userID, user := range e.records {
		if named := e.recordNames(user); named != "" && !e.briefBinds(named, userID) && !e.inCascade(named) {
			e.namedDocs[named] = dal4contactus.NewContactEntry(e.params.Space.ID, named)
		}
	}
	docs := make([]dalrecord.Record, 0, len(e.namedDocs))
	for _, doc := range e.namedDocs {
		docs = append(docs, doc.Record)
	}
	if len(docs) == 0 {
		return nil
	}
	if err := tx.GetMulti(ctx, docs); err != nil {
		return fmt.Errorf("failed to read the documents of the contacts the user records name: %w", err)
	}
	return nil
}

// revokedBy lists the users whose access ends when contact ends with the rest
// of the cascade (Feature vocabulary "ends access"). A Space user the contact
// binds loses access through it when their own record names it as their
// contact and it binds them (by its brief, or by its document); when their
// record names no contact that binds them, when its brief binds them and no
// brief outside the cascade does. So ending a stale duplicate revokes nobody
// while the contact the record names survives, ending the named contact
// revokes even while a duplicate's brief survives, and the named contact ends
// the access nothing else represents even when its brief is already missing
// (finding M3; review r1 of PR #213).
func (e *membershipEnding) revokedBy(contact dal4contactus.ContactEntry) (users []string) {
	brief := e.briefsBefore[contact.ID]
	briefBinds := func(userID string) bool { return brief != nil && brief.UserID == userID }
	if brief != nil && brief.UserID != "" {
		users = append(users, brief.UserID)
	}
	if userID := contact.Data.UserID; userID != "" && !slices.Contains(users, userID) {
		users = append(users, userID)
	}
	return slices.DeleteFunc(users, func(userID string) bool {
		if !slices.Contains(e.params.Space.Data.UserIDs, userID) {
			return true
		}
		if named := e.namedContact(userID); named != "" {
			return named != contact.ID
		}
		return !briefBinds(userID) || e.boundOutsideCascade(userID)
	})
}

// recordNames is the contact a user's own record names for the Space, or "".
func (e *membershipEnding) recordNames(user dbo4userus.UserEntry) string {
	if !user.Record.Exists() {
		return ""
	}
	if info := user.Data.GetUserSpaceInfoByID(e.params.Space.ID); info != nil {
		return info.UserContactID
	}
	return ""
}

func (e *membershipEnding) briefBinds(contactID, userID string) bool {
	brief := e.briefsBefore[contactID]
	return brief != nil && brief.UserID == userID
}

func (e *membershipEnding) inCascade(contactID string) bool {
	return slices.ContainsFunc(e.cascade, func(c dal4contactus.ContactEntry) bool { return c.ID == contactID })
}

// namedContact is the contact userID's own record names for the Space, when
// that contact binds them: by its brief; by its document when it is in the
// cascade; or, outside the cascade, by its active document. Empty otherwise.
func (e *membershipEnding) namedContact(userID string) string {
	named := e.recordNames(e.records[userID])
	switch {
	case named == "":
		return ""
	case e.briefBinds(named, userID):
		return named
	}
	for _, c := range e.cascade {
		if c.ID == named {
			if c.Data.UserID == userID {
				return named
			}
			return ""
		}
	}
	if doc := e.namedDocs[named]; doc.Record.Exists() && doc.Data.UserID == userID && doc.Data.Status == dbmodels.StatusActive {
		return named
	}
	return ""
}

// boundOutsideCascade reports whether a brief of a contact the ending leaves
// in place binds userID.
func (e *membershipEnding) boundOutsideCascade(userID string) bool {
	for contactID, brief := range e.briefsBefore {
		if brief != nil && brief.UserID == userID && !slices.ContainsFunc(e.cascade, func(c dal4contactus.ContactEntry) bool {
			return c.ID == contactID
		}) {
			return true
		}
	}
	return false
}

// gate decides whether the caller may end contact, and records whom the
// ending revokes. It reports whether the ending ends a membership or access:
// the contact is a membership holder (dal4contactus.MembershipHolders), or it
// revokes someone (revokedBy). Those take the rule of RemoveSpaceMember
// (authorizeActingOnMembers). So does a contact that ends nothing but holds
// owner, admin or creator: an ordinary member could otherwise archive what a
// contributor may not. Any other contact passes. Call it for every contact
// before any brief is removed: the caller's own authority is read from the
// briefs.
func (e *membershipEnding) gate(contact dal4contactus.ContactEntry) (ends bool, err error) {
	briefBefore := e.briefsBefore[contact.ID]
	holders := dal4contactus.MembershipHolders(contact.Data.ContactBase, briefBefore)
	revoked := e.revokedBy(contact)
	ends = len(holders) > 0 || len(revoked) > 0
	if !ends && !holdsGrantorRole(contact.Data.ContactBase, briefBefore) {
		return false, nil
	}
	if err = authorizeActingOnMembers(e.params, contact.Data.ContactBase, briefBefore); err != nil {
		return ends, err
	}
	if !ends {
		return false, nil
	}
	for _, userID := range slices.Concat(holders, revoked) {
		if !slices.Contains(e.evidence, userID) {
			e.evidence = append(e.evidence, userID)
		}
	}
	e.byContact[contact.ID] = revoked
	for _, userID := range revoked {
		if !slices.Contains(e.users, userID) {
			e.users = append(e.users, userID)
		}
	}
	return true, nil
}

// refuseEmptyingSpace refuses an ending that would leave the Space with no
// users (REQ never-empty-space), as RemoveSpaceMember does. Call it after
// every gate, so a refused gate decides the error.
func (e *membershipEnding) refuseEmptyingSpace() error {
	if len(e.users) == 0 {
		return nil
	}
	for _, userID := range e.params.Space.Data.UserIDs {
		if !slices.Contains(e.users, userID) {
			return nil
		}
	}
	return fmt.Errorf("%w: the last member cannot leave the space; delete the space instead", facade.ErrBadRequest)
}

// refuseLosingLastOwner refuses an ending after which the Space would have
// users but no owner, when it has one now (REQ last-owner-stays): the cascade
// may end several owners at once, and may remove the brief that makes a user
// an owner without ending their access. Call it for every ending, right after
// refuseEmptyingSpace.
func (e *membershipEnding) refuseLosingLastOwner() error {
	usersAfter := slices.DeleteFunc(slices.Clone(e.params.Space.Data.UserIDs), func(userID string) bool {
		return slices.Contains(e.users, userID)
	})
	briefsAfter := maps.Clone(e.briefsBefore)
	for _, contact := range e.cascade {
		delete(briefsAfter, contact.ID)
	}
	return refuseLosingLastOwner(e.params, usersAfter, briefsAfter)
}

// readUsers returns what the records prepare read say about the Space, for
// the users whose access ends and every membership holder: the member-removal
// hook's evidence.
func (e *membershipEnding) readUsers() dal4contactus.UserSpaceContacts {
	evidence := make(dal4contactus.UserSpaceContacts, len(e.evidence))
	for _, userID := range e.evidence {
		if user := e.records[userID]; user.Record.Exists() {
			evidence.Note(e.params.Space.ID, user.ID, user.Data)
		}
	}
	return evidence
}

// revoke ends the access of every user whose access ends: it drops them from the
// Space's userIDs and the Contactus module's userIDs (queued, applied after
// the worker) and drops the Space from each one's own record (written now).
func (e *membershipEnding) revoke(ctx context.Context, tx dal.ReadwriteTransaction) error {
	if len(e.users) == 0 {
		return nil
	}
	space := e.params.Space
	spaceUserIDs, _ := slice.RemoveInPlace(space.Data.UserIDs, func(userID string) bool {
		if slices.Contains(e.users, userID) {
			e.removed = append(e.removed, userID)
			return true
		}
		return false
	})
	if len(e.removed) > 0 {
		space.Data.UserIDs = spaceUserIDs
		e.params.SpaceUpdates = append(e.params.SpaceUpdates, update.ByFieldName("userIDs", space.Data.UserIDs))
		// See removeMemberFromSpaceRecord: applySpaceUpdates needs the mark.
		space.Record.MarkAsChanged()
	}
	module := e.params.SpaceModuleEntry.Data
	if moduleUserIDs := slices.DeleteFunc(slices.Clone(module.UserIDs), func(userID string) bool {
		return slices.Contains(e.users, userID)
	}); len(moduleUserIDs) != len(module.UserIDs) {
		module.UserIDs = moduleUserIDs
		e.params.AddSpaceModuleUpdates(update.ByFieldName("userIDs", moduleUserIDs))
	}
	for _, userID := range e.users {
		user := e.records[userID]
		if !user.Record.Exists() || !userRecordListsSpace(user.Data, string(space.ID)) {
			continue
		}
		if err := txUpdate(ctx, tx, user.Record.Key(), updateUserRecordOnSpaceMemberRemoved(user.Data, space.ID)); err != nil {
			return err
		}
	}
	return nil
}

// lostAccess lists the users the ending of contactID removed from the Space's
// userIDs: departures the member-removal hook must see whatever any brief or
// user record says.
func (e *membershipEnding) lostAccess(contactID string) (userIDs []string) {
	for _, userID := range e.byContact[contactID] {
		if slices.Contains(e.removed, userID) {
			userIDs = append(userIDs, userID)
		}
	}
	return userIDs
}

// userRecordListsSpace reports whether user's own record still lists spaceID
// in any of the fields updateUserRecordOnSpaceMemberRemoved clears.
func userRecordListsSpace(user *dbo4userus.UserDbo, spaceID string) bool {
	_, hasBrief := user.Spaces[spaceID]
	return hasBrief || slices.Contains(user.SpaceIDs, spaceID) || user.DefaultSpaceID == spaceID
}
