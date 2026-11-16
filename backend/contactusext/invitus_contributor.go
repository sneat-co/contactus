package contactusext

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/contactus/backend/facade4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/strongo/strongoapp/with"
)

// invitusContactusAccess implements facade4invitus.ContactusAccess.
// It runs contactus workers and adapts contactus DAL/DBO types to the
// contactus-free interfaces consumed by invitus, keeping invitus decoupled
// from the contactus module while preserving transaction atomicity (invitus
// owns the whole transaction via a single worker callback).
type invitusContactusAccess struct{}

// memberContact adapts dal4contactus.ContactEntry to facade4invitus.MemberContact.
type memberContact struct {
	entry dal4contactus.ContactEntry
	// hideMissing: the contact does not exist and the claim must not say so
	// before invitus has checked the invite's Space and PIN (invariant 5 of
	// facade4contactus/user_binding.go): Record answers nil, so invitus skips
	// its own "member record not found" answer, and RunSpaceContactsTx
	// returns the load error once the worker is through.
	hideMissing bool
}

func (m memberContact) ID() string       { return m.entry.ID }
func (m memberContact) Key() *record.Key { return m.entry.Key }
func (m memberContact) Record() record.Record {
	if m.hideMissing {
		return nil
	}
	return m.entry.Record
}
func (m memberContact) ContactBase() *briefs4contactus.ContactBase { return &m.entry.Data.ContactBase }
func (m memberContact) Emails() map[string]*with.CommunicationChannelProps {
	return m.entry.Data.Emails
}
func (m memberContact) Phones() map[string]*with.CommunicationChannelProps {
	return m.entry.Data.Phones
}

// spaceContactsSession adapts *dal4contactus.ContactusSpaceWorkerParams to facade4invitus.SpaceContactsSession.
type spaceContactsSession struct {
	params *dal4contactus.ContactusSpaceWorkerParams
	// claiming: the session of a read-write invitus flow (RunSpaceContactsTx:
	// claiming a personal invite, creating a mass invite), whose
	// LoadMemberContact decides whether the claimed contact may be claimed.
	// The read-only session (viewing an invite) loads it as it is.
	claiming bool
	// claimRefusal: why the contact LoadMemberContact loaded may not be
	// claimed (facade4contactus.RefuseInviteClaimOntoEndedMembership), or nil.
	// RunSpaceContactsTx returns it only after invitus's worker succeeded.
	claimRefusal   error
	inviterRefusal error
}

func (s *spaceContactsSession) Space() dbo4spaceus.SpaceEntry {
	return s.params.Space
}

func (s *spaceContactsSession) Contacts() map[string]*briefs4contactus.ContactBrief {
	return s.params.SpaceModuleEntry.Data.Contacts
}

func (s *spaceContactsSession) GetContactBriefByUserID(userID string) (id string, brief *briefs4contactus.ContactBrief) {
	return s.params.SpaceModuleEntry.Data.GetContactBriefByUserID(userID)
}

func (s *spaceContactsSession) AddContact(contactID string, brief *briefs4contactus.ContactBrief) {
	// Presence MUST be captured before Data.AddContact, which mutates the
	// in-memory Contacts map (and would therefore always report "present").
	isNewContact := !s.params.SpaceModuleEntry.Data.HasContact(contactID)

	// Data.AddContact writes the brief into the in-memory DBO and returns an
	// update.ByFieldPath({"contacts", contactID}, brief) -- a write of the
	// WHOLE contacts.<contactID> value.
	u := s.params.SpaceModuleEntry.Data.AddContact(contactID, brief)

	// Queue that whole-value write ONLY for a contact the brief map did not
	// have yet. Same guard, and same reason, as set_contact_status.go's
	// HasContact skip.
	//
	// NEW contact: nothing else in the flow queues its brief, and
	// facade4invitus.SpaceContactsSession.AddContact is void (its signature is
	// fixed by sneat-core-modules, outside this repo), so the update cannot be
	// returned to the caller. Dropped, the brief is simply never persisted:
	// Data.AddContact does not mark the record as changed, so
	// dal4spaceus.applySpaceModuleUpdates takes its "nothing queued, nothing
	// changed" no-op branch and the new entry is lost.
	//
	// EXISTING contact: leaf updates belong to the caller. The sole production
	// caller -- facade4invitus's updateContactusSpaceRecord, reached from
	// ClaimPersonalInvite -- calls AddContact on a contact that is already in
	// the map and then queues contacts.<id>.userID (and conditionally
	// contacts.<id>.roles) into the SAME transaction. Adding the parent
	// contacts.<id> path there produces one update batch holding a path and its
	// own prefix, which is rejected: dalgo2memory fails with `field path
	// segment "<id>" is not a map`, and the Firestore client rejects it
	// client-side before any RPC (`field path [contacts <id>] cannot be used in
	// the same update as [contacts <id> userID]`, DocumentRef.Update ->
	// checkNoDupOrPrefix). Beyond the hard error, the whole-value write would
	// also replace the brief from this lossy *ContactBrief snapshot, erasing
	// exactly the extension-owned brief fields the field-path writes exist to
	// protect.
	if isNewContact {
		s.AppendSpaceModuleUpdates(u)
	}
}

func (s *spaceContactsSession) AddSpaceModuleUserID(userID string) []update.Update {
	return s.params.SpaceModuleEntry.Data.AddUserID(userID)
}

func (s *spaceContactsSession) SpaceModuleUserIDs() []string {
	return s.params.SpaceModuleEntry.Data.UserIDs
}

func (s *spaceContactsSession) SpaceModuleRecordExists() bool {
	return s.params.SpaceModuleEntry.Record.Exists()
}

func (s *spaceContactsSession) SpaceModuleKey() *record.Key {
	return s.params.SpaceModuleEntry.Key
}

func (s *spaceContactsSession) SpaceModuleRecordError() error {
	return s.params.SpaceModuleEntry.Record.Error()
}

func (s *spaceContactsSession) AppendSpaceModuleUpdates(updates ...update.Update) {
	if len(updates) > 0 {
		s.params.SpaceModuleEntry.Record.MarkAsChanged()
	}
	s.params.SpaceModuleUpdates = append(s.params.SpaceModuleUpdates, updates...)
}

func (s *spaceContactsSession) AppendSpaceUpdates(updates ...update.Update) {
	// The space worker refuses to apply queued updates to a record that is not
	// marked as changed — claiming an invite died on exactly this when adding
	// the invitee's userID to the space ("space record should be marked as
	// changed before applying updates").
	if len(updates) > 0 {
		s.params.Space.Record.MarkAsChanged()
	}
	s.params.SpaceUpdates = append(s.params.SpaceUpdates, updates...)
}

func (s *spaceContactsSession) GetRecords(ctx context.Context, tx dal.ReadSession, extraRecords ...record.Record) error {
	if err := s.params.GetRecords(ctx, tx, extraRecords...); err != nil {
		return err
	}
	if !s.claiming {
		return nil
	}
	// Claim loads its invite here, before the PIN check. Read the inviter's
	// authority now but reveal no refusal until the worker validates the proof.
	for _, r := range extraRecords {
		if !r.Exists() {
			continue
		}
		if invite, ok := r.Data().(*dbo4invitus.InviteDbo); ok {
			s.inviterRefusal = facade4contactus.AuthorizeInviteFromUser(ctx, tx, s.params, invite.FromUserID)
			return nil
		}
	}
	// Mass-invite creation has no loaded invite and is authorized as its caller.
	return facade4contactus.AuthorizeInviteFromUser(ctx, tx, s.params, s.params.UserID())
}

func (s *spaceContactsSession) NewMemberContact(contactID string) facade4invitus.MemberContact {
	return memberContact{entry: dal4contactus.NewContactEntry(s.params.Space.ID, contactID)}
}

// LoadMemberContact loads the contact a personal invite is for. facade4invitus
// calls it only to read the invite's target, on the claim (accept or decline)
// and on viewing the invite. On the claim it records whether the contact may
// be claimed (facade4contactus.RefuseInviteClaimOntoEndedMembership) without
// refusing yet: invitus calls it BEFORE checking that the invite belongs to
// the requested Space and that the PIN matches, so refusing here told any
// signed-in caller, without the PIN and even with an invite of another Space,
// whether a contact was evicted (Carbon review M5, DeepSeek minor 2, round
// 5). RunSpaceContactsTx refuses once invitus's worker has succeeded.
func (s *spaceContactsSession) LoadMemberContact(ctx context.Context, getter dal.ReadSession, contactID string) (facade4invitus.MemberContact, error) {
	entry := dal4contactus.NewContactEntry(s.params.Space.ID, contactID)
	if err := getter.Get(ctx, entry.Record); err != nil {
		if s.claiming && record.IsNotFound(err) {
			// Whether the contact exists is not told before the Space and
			// PIN checks either (Fable review round 5, minor 5).
			s.claimRefusal = err
			return memberContact{entry: entry, hideMissing: true}, nil
		}
		return memberContact{entry: entry}, err
	}
	if s.claiming {
		s.claimRefusal = facade4contactus.RefuseInviteClaimOntoEndedMembership(s.params, entry)
	}
	return memberContact{entry: entry}, nil
}

// contactSession adapts *dal4contactus.ContactWorkerParams to facade4invitus.ContactSession.
type contactSession struct {
	spaceContactsSession
	params *dal4contactus.ContactWorkerParams
}

// GetRecords reads the space, its contactus record and the invited contact,
// then gates the invite (facade4contactus.AuthorizeInviteToContact). Only the
// invite-creation flow runs in a contactSession (RunContactTx), and it calls
// GetRecords first, before any write: facade4invitus has no hook of its own
// to refuse an invite onto a contact bound to another user or excluded.
func (s *contactSession) GetRecords(ctx context.Context, tx dal.ReadSession, extraRecords ...record.Record) error {
	if err := s.params.GetRecords(ctx, tx, extraRecords...); err != nil {
		return err
	}
	return facade4contactus.AuthorizeInviteToContact(s.params)
}

func (s *contactSession) Contact() facade4invitus.MemberContact {
	return memberContact{entry: s.params.Contact}
}

func (s *contactSession) GetContactInviteBriefByChannelAndInviterUserID(channel dbo4invitus.InviteChannel, inviterUserID string) (id string) {
	id, _ = s.params.Contact.Data.GetInviteBriefByChannelAndInviterUserID(channel, inviterUserID)
	return id
}

func (s *contactSession) AppendContactDeleteInviteBrief(inviteID string) {
	s.params.ContactUpdates = append(s.params.ContactUpdates, s.params.Contact.Data.DeleteInviteBrief(inviteID))
}

func (s *contactSession) AppendContactAddInviteBrief(inviteID, createdByUserID string, channel dbo4invitus.InviteChannel, createdTime time.Time) {
	s.params.ContactUpdates = append(s.params.ContactUpdates,
		s.params.Contact.Data.AddInviteBrief(inviteID, createdByUserID, channel, createdTime))
}

func (invitusContactusAccess) RunSpaceContactsTx(
	ctx facade.ContextWithUser,
	request dto4spaceus.SpaceRequest,
	worker func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, session facade4invitus.SpaceContactsSession) error,
) error {
	return dal4contactus.RunContactusSpaceWorker(ctx, request,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams) error {
			session := &spaceContactsSession{params: params, claiming: true}
			if err := worker(ctx, tx, session); err != nil {
				return err
			}
			// After the worker: a claim refused here was checked by invitus
			// for its Space and PIN first, so a caller without them gets
			// invitus's own answer whatever the contact's state (invariant 5
			// of facade4contactus/user_binding.go). The error aborts the
			// transaction: nothing the worker queued or wrote is committed,
			// and the queued space and module updates are never applied.
			if session.claimRefusal != nil {
				return session.claimRefusal
			}
			return session.inviterRefusal
		})
}

func (invitusContactusAccess) RunReadonlySpaceContactsTx(
	ctx context.Context,
	userCtx facade.UserContext,
	request dto4spaceus.SpaceRequest,
	worker func(ctx context.Context, tx dal.ReadTransaction, session facade4invitus.SpaceContactsSession) error,
) error {
	return dal4contactus.RunReadonlyContactusSpaceWorker(ctx, userCtx, request,
		func(ctx context.Context, tx dal.ReadTransaction, params *dal4contactus.ContactusSpaceWorkerParams) error {
			return worker(ctx, tx, &spaceContactsSession{params: params})
		})
}

func (invitusContactusAccess) RunContactTx(
	ctx facade.ContextWithUser,
	request facade4invitus.ContactRequest,
	worker func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, session facade4invitus.ContactSession) error,
) error {
	contactRequest := dto4contactusContactRequest(request)
	return dal4contactus.RunContactWorker(ctx, contactRequest,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams) error {
			session := &contactSession{
				spaceContactsSession: spaceContactsSession{params: params.ContactusSpaceWorkerParams},
				params:               params,
			}
			return worker(ctx, tx, session)
		})
}

func (invitusContactusAccess) GetSpaceMemberContactBrief(
	ctx context.Context,
	getter dal.ReadSession,
	spaceID coretypes.SpaceID,
	contactID string,
) (*briefs4contactus.ContactBrief, error) {
	member := dal4contactus.NewContactEntry(spaceID, contactID)
	if err := getter.Get(ctx, member.Record); err != nil {
		return nil, err
	}
	return &member.Data.ContactBrief, nil
}

func dto4contactusContactRequest(request facade4invitus.ContactRequest) dto4contactus.ContactRequest {
	return dto4contactus.ContactRequest{
		SpaceRequest: request.SpaceRequest,
		ContactID:    request.ContactID,
	}
}
