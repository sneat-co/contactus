package dal4contactus

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
)

type ContactWorkerParams struct {
	*ContactusSpaceWorkerParams
	Contact        ContactEntry
	ContactUpdates []update.Update
	// InitializeAuthority is set only after a native membership writer has
	// authorized legacy enrollment. Profile edits never initialize authority.
	InitializeAuthority bool
	MembershipChanged   bool
	authorityBefore     *contract4contactus.ContactAuthorityState
	briefBefore         *briefMembership
	lostAccessUserIDs   []string
	userContacts        UserSpaceContacts
	users               map[string]dbo4userus.UserEntry // read by ReadUsersEvidence or ReadUser
}

// NoteUserRecord gives the member-removal hook what a user record the worker
// has read says about the Space (see UserSpaceContacts).
func (v *ContactWorkerParams) NoteUserRecord(userID string, user *dbo4userus.UserDbo) {
	if v.userContacts == nil {
		v.userContacts = make(UserSpaceContacts)
	}
	v.userContacts.Note(v.Space.ID, userID, user)
}

// SetUserContacts gives the member-removal hook the evidence a worker has
// gathered itself, from user records it read before its first write.
func (v *ContactWorkerParams) SetUserContacts(userContacts UserSpaceContacts) {
	v.userContacts = userContacts
}

// ReadMembershipEvidence reads the user records of the contact's
// MembershipHolders, for workers that end a membership without reading them
// otherwise. Call it after GetRecords and before the first write.
func (v *ContactWorkerParams) ReadMembershipEvidence(ctx context.Context, tx dal.ReadSession) error {
	return v.ReadUsersEvidence(ctx, tx, MembershipHolders(v.Contact.Data.ContactBase, v.SpaceModuleEntry.Data.Contacts[v.Contact.ID])...)
}

// ReadUsersEvidence reads the user records of userIDs as membership evidence,
// for a worker that captured the holders before it started editing the
// contact. Call it before the first write.
func (v *ContactWorkerParams) ReadUsersEvidence(ctx context.Context, tx dal.ReadSession, userIDs ...string) (err error) {
	if v.users, err = readUsers(ctx, tx, userIDs...); err != nil {
		return err
	}
	v.userContacts = userSpaceContactsOf(v.Space.ID, v.users)
	return nil
}

// ReadUser returns userID's record: the one ReadUsersEvidence or an earlier
// ReadUser read, or a fresh read, for which it must be called before the
// worker's first write. A missing record is no error: check Record.Exists().
func (v *ContactWorkerParams) ReadUser(ctx context.Context, tx dal.ReadSession, userID string) (dbo4userus.UserEntry, error) {
	if user, ok := v.users[userID]; ok {
		return user, nil
	}
	users, err := readUsers(ctx, tx, userID)
	if err != nil {
		return dbo4userus.UserEntry{}, err
	}
	if v.users == nil {
		v.users = users
	}
	v.users[userID] = users[userID]
	return users[userID], nil
}

// AddUserWhoLostAccess declares that the worker actually removed userID from
// the Space's userIDs in the current transaction, so the member-removal hook
// is enqueued for them whatever the contact document, briefs or user record
// say.
func (v *ContactWorkerParams) AddUserWhoLostAccess(userID string) {
	v.lostAccessUserIDs = append(v.lostAccessUserIDs, userID)
}

func (v *ContactWorkerParams) currentBrief() briefMembership {
	return newBriefMembership(v.SpaceModuleEntry.Data.Contacts[v.Contact.ID])
}

func (v *ContactWorkerParams) authority() contract4contactus.ContactAuthorityState {
	return NewContactAuthorityState(v.Contact.Data.ContactBase)
}
func (v *ContactWorkerParams) GetRecords(ctx context.Context, tx dal.ReadSession, records ...record.Record) error {
	if err := v.ContactusSpaceWorkerParams.GetRecords(ctx, tx, append(records, v.Contact.Record)...); err != nil {
		return err
	}
	if v.authorityBefore == nil && v.Contact.Record.Exists() {
		before := v.authority()
		v.authorityBefore = &before
	}
	if v.briefBefore == nil {
		// A copy: workers mutate the brief, including its roles, in place.
		brief := v.currentBrief()
		v.briefBefore = &brief
	}
	return nil
}

func NewContactWorkerParams(moduleParams *ContactusSpaceWorkerParams, contactID string) *ContactWorkerParams {
	return &ContactWorkerParams{
		ContactusSpaceWorkerParams: moduleParams,
		Contact:                    NewContactEntry(moduleParams.Space.ID, contactID),
	}
}

type ContactWorker = func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ContactWorkerParams) (err error)

func RunContactWorker(
	ctx facade.ContextWithUser,
	request dto4contactus.ContactRequest,
	worker ContactWorker,
) error {
	contactWorker := func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, moduleWorkerParams *ContactusSpaceWorkerParams) (err error) {
		params := NewContactWorkerParams(moduleWorkerParams, request.ContactID)
		if err = worker(ctx, tx, params); err != nil {
			return err
		}
		if err = applyContactUpdates(ctx, tx, params); err != nil {
			return err
		}
		return err
	}
	return RunContactusSpaceWorker(ctx, request.SpaceRequest, contactWorker)
}

func applyContactUpdates(ctx context.Context, tx dal.ReadwriteTransaction, params *ContactWorkerParams) (err error) {
	departure := contactDeparture{
		contactID:    params.Contact.ID,
		docAfter:     params.authority(),
		briefAfter:   params.currentBrief(),
		lostAccess:   params.lostAccessUserIDs,
		userContacts: params.userContacts,
	}
	if params.Contact.Record.Exists() {
		departure.docBefore = params.authorityBefore
	}
	if params.briefBefore != nil {
		departure.briefBefore = *params.briefBefore
	}
	departed := departure.departedUsers(params.SpaceModuleEntry.Data)
	if len(departed) > 0 && params.Contact.Record.Exists() {
		// A departure is always recorded by an authority event, which is the
		// member-removal hook's commit proof, even when the contact document
		// itself did not change (a brief-only role loss).
		params.MembershipChanged = true
	}

	authorityChanged := false
	if params.Contact.Record.Exists() && (params.InitializeAuthority || params.MembershipChanged || (params.authorityBefore != nil && *params.authorityBefore != params.authority())) {
		params.Contact.Data.RotateAuthorityGenerations()
		authorityChanged = true
		params.ContactUpdates = append(params.ContactUpdates,
			update.ByFieldName("membershipGeneration", params.Contact.Data.MembershipGeneration),
			update.ByFieldName("bindingGeneration", params.Contact.Data.BindingGeneration))
	}
	if len(params.ContactUpdates) > 0 {
		if err = tx.Update(ctx, params.Contact.Record.Key(), params.ContactUpdates); err != nil {
			return err
		}
		if authorityChanged {
			if err = recordContactAuthorityTransition(ctx, tx, params.Space.ID, params.Contact.ID, params.authorityBefore, params.Contact.Data.ContactBase, params.Started, departed); err != nil {
				return err
			}
		}
		params.ContactUpdates = nil
		params.InitializeAuthority = false
		params.MembershipChanged = false
		current := params.authority()
		params.authorityBefore = &current
	} else if len(departed) > 0 {
		// No contact document: only its brief bound the departing user.
		if err = recordDepartureWithoutContact(ctx, tx, params.Space.ID, params.Contact.ID, params.Started, departed); err != nil {
			return err
		}
	}
	// A second flush in the same transaction must not report the same
	// departure again.
	params.lostAccessUserIDs = nil
	briefNow := params.currentBrief()
	params.briefBefore = &briefNow
	return err
}

// FlushContactUpdates persists a native contact worker's queued changes once.
// The outer RunContactWorker flush is then a no-op, including authority epochs.
func FlushContactUpdates(ctx context.Context, tx dal.ReadwriteTransaction, params *ContactWorkerParams) error {
	return applyContactUpdates(ctx, tx, params)
}
