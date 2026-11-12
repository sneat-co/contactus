package dal4contactus

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	c "github.com/sneat-co/sneat-core-modules/spaceus/contract4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	contractdal "github.com/sneat-co/sneat-ext-contracts/contactus/dal4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// PrivateMembership implements the native Contactus participant for Core's
// two-phase private admission coordinator. Trusted composition must authorize
// the product admission before invoking that coordinator. This is not a client
// endpoint and never creates personal user-space projections. The independent
// company reciprocal participant must also be supplied to Core.
// The trusted child bootstrap MUST install ContactusSpaceDbo.PrivateMembershipGate
// in its original child-creation transaction before exposing any generic route.
// Unmarked scopes are deliberately refused; InviteGate alone does not distinguish
// private products from legacy gated products that use personal user indexes.
type PrivateMembership struct{}

var _ c.PrivateMembershipMutationParticipant = (*PrivateMembership)(nil)
var _ c.PrivateContactContinuityReader = (*PrivateMembership)(nil)

// privateMembershipRow is a native per-UID uniqueness and continuity fence.
// It contains no profile, account handles, email, telephone or personal channels.
type privateMembershipRow struct {
	NativeEvent contract4contactus.ContactAuthorityEvent `json:"nativeEvent" firestore:"nativeEvent"`
	Event       c.VerifiedPrivateMembershipEvent         `json:"event" firestore:"event"`
	Active      bool                                     `json:"active" firestore:"active"`
}

func privateMembershipKey(spaceID coretypes.SpaceID, uid string) *record.Key {
	sum := sha256.Sum256([]byte(uid))
	return record.NewKeyWithParentAndID(NewContactusSpaceKey(spaceID), "privateMemberships", hex.EncodeToString(sum[:]))
}
func privateMembershipEventKey(spaceID coretypes.SpaceID, eventID string) *record.Key {
	sum := sha256.Sum256([]byte(eventID))
	return record.NewKeyWithParentAndID(NewContactusSpaceKey(spaceID), "privateMembershipEvents", hex.EncodeToString(sum[:]))
}
func privateMembershipError() error { return c.ErrPrivateMembershipAmbiguous }

func validPrivateMembershipTx(tx dal.ReadTransaction) bool {
	if tx == nil {
		return false
	}
	v := reflect.ValueOf(tx)
	if (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) && v.IsNil() {
		return false
	}
	switch any(tx).(type) {
	case dal.DB, dal.TransactionCoordinator, dal.ReadTransactionCoordinator, dal.ReadwriteTransactionCoordinator:
		return false
	}
	return true
}

// The native UID fence prevents competing new bindings; this bounded exact
// equality query also refuses legacy/corrupt duplicate contact documents even
// when a module projection has omitted one of them. No product index is used.
func provePrivateContactUniqueness(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, uid, contactID string, bound bool) error {
	parent := NewContactusSpaceKey(spaceID)
	q := dal.From(dal.NewCollectionRef(const4contactus.ContactsCollection, "", parent)).NewQuery().WhereField("userID", dal.Equal, uid).Limit(2).SelectIntoRecord(func() record.Record {
		return record.NewRecordWithData(record.NewIncompleteKey(const4contactus.ContactsCollection, reflect.String, parent), new(dbo4contactus.ContactDbo))
	})
	rows, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, tx)
	if err != nil {
		return err
	}
	if (!bound && len(rows) != 0) || (bound && (len(rows) != 1 || rows[0].Key().String() != NewContactKey(spaceID, contactID).String())) {
		return privateMembershipError()
	}
	return nil
}

// CheckGenericContactMutation fences existing generic writers once trusted
// bootstrap opts the module into native private authority. Their legacy profile,
// invite and role projections are unsupported here; the native participant
// remains the sole mutation path. Readonly adapters do not call this guard.
func CheckGenericContactMutation(module *dbo4contactus.ContactusSpaceDbo) error {
	if module.PrivateMembershipGate != "" {
		return fmt.Errorf("%w: private contacts require the native membership owner", facade.ErrForbidden)
	}
	return nil
}

// Match Core's conservative persisted history boundaries: never backdate an
// admission when storage rounds to microseconds; departures round down.
func canonicalPrivateMembershipTime(action c.PrivateMembershipMutationAction, t time.Time) time.Time {
	u := t.UTC()
	floor := u.Truncate(time.Microsecond)
	if action == c.PrivateMembershipMutationAdmit && !u.Equal(floor) {
		return floor.Add(time.Microsecond)
	}
	return floor
}

// PrepareMembershipMutationInTransaction reads every native record before any
// write. Apply is bound to this exact transaction. Generations/event identity
// come from the authorized coordinator; replay cannot revoke a later admission.
func (*PrivateMembership) PrepareMembershipMutationInTransaction(ctx context.Context, tx dal.ReadwriteTransaction, r c.PrivateMembershipMutationRequest) (c.PreparedPrivateMembershipMutation, error) {
	if !validPrivateMembershipTx(tx) {
		return nil, c.ErrPrivateMembershipUnavailable
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	r.OccurredAt = canonicalPrivateMembershipTime(r.Action, r.OccurredAt)
	if strings.TrimSpace(r.ActorUID) != r.ActorUID || strings.ContainsAny(r.ActorUID, "/\\") {
		return nil, c.ErrPrivateMembershipUnavailable
	}
	if !c.IsCanonicalAccountContinuityID(r.AccountContinuityID) || strings.TrimSpace(r.AuthorityEventID) == "" {
		return nil, c.ErrPrivateMembershipUnavailable
	}
	if err := dbo4spaceus.ValidateHistoryDocToken("contactID", r.ContactID); err != nil {
		return nil, err
	}
	// Ordinary generic roles cannot mint product-reserved mentor authority. A
	// role-only admission requires the gate's explicit native role declaration.
	if r.Action == c.PrivateMembershipMutationDepart {
		if len(r.Roles) != 0 {
			return nil, c.ErrPrivateMembershipForbidden
		}
	} else if r.SubjectKind == c.PrivateMembershipSubjectMember {
		if len(r.Roles) > 0 && !reflect.DeepEqual(r.Roles, []string{const4contactus.SpaceMemberRoleMember}) {
			return nil, c.ErrPrivateMembershipForbidden
		}
	} else if len(r.Roles) != 1 || !c.IsRoleOnlyInviteRoleForGate(r.InviteGate, r.Roles[0]) {
		return nil, c.ErrPrivateMembershipForbidden
	}
	space := dbo4spaceus.NewSpaceEntry(r.SpaceID)
	user := dbo4userus.NewUserEntry(r.ActorUID)
	contact := NewContactEntry(r.SpaceID, r.ContactID)
	module := NewContactusSpaceEntry(r.SpaceID)
	if err := tx.GetMulti(ctx, []record.Record{space.Record, user.Record, contact.Record, module.Record}); err != nil {
		return nil, err
	}
	if !space.Record.Exists() || !user.Record.Exists() || !contact.Record.Exists() || !module.Record.Exists() {
		return nil, c.ErrPrivateMembershipUnavailable
	}
	if space.Data.Validate() != nil || user.Data.Validate() != nil || contact.Data.ContactBase.Validate() != nil || module.Data.Validate() != nil {
		return nil, c.ErrPrivateMembershipUnavailable
	}
	if module.Data.PrivateMembershipGate != r.InviteGate {
		return nil, c.ErrPrivateMembershipForbidden
	}
	if space.Data.Status != dbmodels.StatusActive || space.Data.InviteGate != r.InviteGate || coretypes.SpaceID(space.Data.ParentSpaceID) != r.ParentSpaceID {
		return nil, c.ErrPrivateMembershipForbidden
	}
	if user.Data.Status != dbmodels.StatusActive || user.Data.MergedIntoUserID != "" || user.Data.BootstrapMarker != "" || user.Data.AccountContinuityID != r.AccountContinuityID {
		return nil, c.ErrPrivateMembershipMerged
	}
	if slices.Contains(user.Data.SpaceIDs, string(r.SpaceID)) || user.Data.GetUserSpaceInfoByID(r.SpaceID) != nil {
		return nil, privateMembershipError()
	}
	if contact.Data.UserID != "" && contact.Data.UserID != r.ActorUID {
		return nil, privateMembershipError()
	}
	if b := module.Data.Contacts[r.ContactID]; b == nil || (b.UserID != "" && b.UserID != r.ActorUID) {
		return nil, privateMembershipError()
	}
	for id, b := range module.Data.Contacts {
		if b != nil && id != r.ContactID && (len(b.Accounts) > 0 || b.UserID == r.ActorUID) {
			return nil, privateMembershipError()
		}
	}
	if err := provePrivateContactUniqueness(ctx, tx, r.SpaceID, r.ActorUID, r.ContactID, contact.Data.UserID == r.ActorUID); err != nil {
		return nil, err
	}
	row := privateMembershipRow{}
	rowRec := record.NewRecordWithData(privateMembershipKey(r.SpaceID, r.ActorUID), &row)
	if err := tx.Get(ctx, rowRec); err != nil && !record.IsNotFound(err) {
		return nil, err
	}
	event := c.VerifiedPrivateMembershipEvent{Action: r.Action, SpaceID: r.SpaceID, ParentSpaceID: r.ParentSpaceID, InviteGate: r.InviteGate, ActorUID: r.ActorUID, AccountContinuityID: r.AccountContinuityID, ContactID: r.ContactID, SubjectKind: r.SubjectKind, Roles: slices.Clone(r.Roles), MembershipGeneration: r.MembershipGeneration, BindingGeneration: r.BindingGeneration, AuthorityEventID: r.AuthorityEventID, OccurredAt: r.OccurredAt.UTC()}
	if err := event.Validate(); err != nil {
		return nil, err
	}
	previous := c.VerifiedPrivateMembershipEvent{}
	eventRec := record.NewRecordWithData(privateMembershipEventKey(r.SpaceID, r.AuthorityEventID), &previous)
	if err := tx.Get(ctx, eventRec); err != nil && !record.IsNotFound(err) {
		return nil, err
	}
	nativeEvent := contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(r.SpaceID), ContactID: r.ContactID, UserID: r.ActorUID, MembershipGeneration: r.MembershipGeneration, BindingGeneration: r.BindingGeneration, Status: "active", Member: r.Action == c.PrivateMembershipMutationAdmit && r.SubjectKind == c.PrivateMembershipSubjectMember, ObservedAt: r.OccurredAt.UTC()}
	if r.Action == c.PrivateMembershipMutationDepart {
		base := briefs4contactus.ContactBase{}
		base.RotateAuthorityGenerations()
		nativeEvent.MembershipGeneration = base.MembershipGeneration
		nativeEvent.BindingGeneration = base.BindingGeneration
	}
	nativeRecord, err := contractdal.NewAuthorityEventRecord(nativeEvent)
	if err != nil {
		return nil, err
	}
	plan := &preparedPrivateMembership{tx: tx, event: event, nativeEvent: nativeRecord}
	if eventRec.Exists() {
		if !reflect.DeepEqual(previous, event) || !rowRec.Exists() || !reflect.DeepEqual(row.Event, event) || row.Active != (r.Action == c.PrivateMembershipMutationAdmit) {
			return nil, c.ErrPrivateMembershipStaleGeneration
		}
		if contact.Data.UserID != r.ActorUID || contact.Data.MembershipGeneration != row.NativeEvent.MembershipGeneration || contact.Data.BindingGeneration != row.NativeEvent.BindingGeneration || !reflect.DeepEqual(contact.Data.Roles, r.Roles) {
			return nil, c.ErrPrivateMembershipStaleGeneration
		}
		plan.noop = true
		return plan, nil
	}
	if rowRec.Exists() {
		if row.NativeEvent.Validate() != nil || contact.Data.UserID != r.ActorUID || contact.Data.MembershipGeneration != row.NativeEvent.MembershipGeneration || contact.Data.BindingGeneration != row.NativeEvent.BindingGeneration {
			return nil, c.ErrPrivateMembershipStaleGeneration
		}
		if row.Event.Validate() != nil || row.Event.SpaceID != r.SpaceID || row.Event.ActorUID != r.ActorUID || row.Event.ContactID != r.ContactID || row.Event.AccountContinuityID != r.AccountContinuityID {
			return nil, privateMembershipError()
		}
	}
	if r.Action == c.PrivateMembershipMutationDepart {
		if !rowRec.Exists() || !row.Active || row.Event.SubjectKind != r.SubjectKind || row.Event.MembershipGeneration != r.MembershipGeneration || row.Event.BindingGeneration != r.BindingGeneration || contact.Data.MembershipGeneration != r.MembershipGeneration || contact.Data.BindingGeneration != r.BindingGeneration {
			return nil, c.ErrPrivateMembershipStaleGeneration
		}
	} else {
		if rowRec.Exists() && (row.Active || row.Event.MembershipGeneration == r.MembershipGeneration || row.Event.BindingGeneration == r.BindingGeneration) {
			return nil, c.ErrPrivateMembershipStaleGeneration
		}
		if contact.Data.Status != dbmodels.StatusActive {
			return nil, c.ErrPrivateMembershipForbidden
		}
	}
	if r.Action == c.PrivateMembershipMutationAdmit {
		for _, part := range []string{"membership:" + r.MembershipGeneration, "binding:" + r.BindingGeneration} {
			claim := c.VerifiedPrivateMembershipEvent{}
			sum := sha256.Sum256([]byte(part))
			cr := record.NewRecordWithData(record.NewKeyWithParentAndID(NewContactusSpaceKey(r.SpaceID), "privateMembershipGenerations", hex.EncodeToString(sum[:])), &claim)
			if err := tx.Get(ctx, cr); err != nil && !record.IsNotFound(err) {
				return nil, err
			}
			if cr.Exists() {
				return nil, c.ErrPrivateMembershipStaleGeneration
			}
			claim = event
			plan.claims = append(plan.claims, cr)
		}
	}
	userIDs := slices.Clone(space.Data.UserIDs)
	moduleUIDs := slices.Clone(module.Data.UserIDs)
	active := r.Action == c.PrivateMembershipMutationAdmit
	roles := slices.Clone(r.Roles)
	if active && r.SubjectKind == c.PrivateMembershipSubjectMember {
		if !slices.Contains(userIDs, r.ActorUID) {
			userIDs = append(userIDs, r.ActorUID)
		}
		if !slices.Contains(moduleUIDs, r.ActorUID) {
			moduleUIDs = append(moduleUIDs, r.ActorUID)
		}
	} else {
		userIDs = slices.DeleteFunc(userIDs, func(s string) bool { return s == r.ActorUID })
		moduleUIDs = slices.DeleteFunc(moduleUIDs, func(s string) bool { return s == r.ActorUID })
	}
	if !active {
		roles = nil
	}
	// Whitelist the group brief rather than copying personal contact/accounts.
	brief := briefs4contactus.ContactBrief{Type: contact.Data.Type, Title: contact.Data.GetTitle(), Joined: active}
	brief.UserID = r.ActorUID
	brief.Roles = roles
	if err := brief.Validate(); err != nil {
		return nil, fmt.Errorf("invalid private group brief: %w", err)
	}
	plan.updates = []record.Updates{
		{Record: space.Record, Updates: []update.Update{update.ByFieldName("userIDs", userIDs)}},
		{Record: module.Record, Updates: []update.Update{update.ByFieldName("privateMembershipGate", r.InviteGate), update.ByFieldName("userIDs", moduleUIDs), update.ByFieldPath([]string{"contacts", r.ContactID}, &brief)}},
		{Record: contact.Record, Updates: []update.Update{update.ByFieldName("userID", r.ActorUID), update.ByFieldName("roles", roles), update.ByFieldName("joined", active), update.ByFieldName("membershipGeneration", nativeEvent.MembershipGeneration), update.ByFieldName("bindingGeneration", nativeEvent.BindingGeneration)}},
	}
	row = privateMembershipRow{Event: event, Active: active, NativeEvent: nativeEvent}
	previous = event
	plan.row = rowRec
	plan.rowExists = rowRec.Exists()
	plan.eventRecord = eventRec
	return plan, nil
}

type preparedPrivateMembership struct {
	tx            dal.ReadwriteTransaction
	event         c.VerifiedPrivateMembershipEvent
	updates       []record.Updates
	row           record.Record
	rowExists     bool
	eventRecord   record.Record
	nativeEvent   record.Record
	claims        []record.Record
	noop, applied bool
}

func (p *preparedPrivateMembership) VerifiedEvent() (c.VerifiedPrivateMembershipEvent, error) {
	e := p.event
	e.Roles = slices.Clone(e.Roles)
	return e, e.Validate()
}
func (p *preparedPrivateMembership) Apply(ctx context.Context, tx dal.ReadwriteTransaction) error {
	if !sameContactAuthorityTransaction(p.tx, tx) {
		return errors.New("private membership plan requires its original transaction")
	}
	if p.noop || p.applied {
		return nil
	}
	for _, u := range p.updates {
		if err := tx.Update(ctx, u.Record.Key(), u.Updates); err != nil {
			return err
		}
	}
	if p.rowExists {
		if err := tx.Set(ctx, p.row); err != nil {
			return err
		}
	} else if err := tx.Insert(ctx, p.row); err != nil {
		return err
	}
	for _, claim := range p.claims {
		if err := tx.Insert(ctx, claim); err != nil {
			return err
		}
	}
	if err := tx.Insert(ctx, p.nativeEvent); err != nil {
		return err
	}
	if err := tx.Insert(ctx, p.eventRecord); err != nil {
		return err
	}
	p.applied = true
	return nil
}

// ReadContactContinuityInSession cross-checks the UID fence, immutable event,
// canonical contact and sanitized module index in the caller's read transaction.
func (*PrivateMembership) ReadContactContinuityInSession(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, uid, contactID string) (c.PrivateContactGenerationSnapshot, error) {
	var zero c.PrivateContactGenerationSnapshot
	if !validPrivateMembershipTx(tx) || coretypes.ValidateSpaceID(spaceID) != nil || strings.TrimSpace(uid) == "" || strings.TrimSpace(uid) != uid || strings.ContainsAny(uid, "/\\") || dbo4spaceus.ValidateHistoryDocToken("contactID", contactID) != nil {
		return zero, c.ErrPrivateMembershipUnavailable
	}
	row := privateMembershipRow{}
	r := record.NewRecordWithData(privateMembershipKey(spaceID, uid), &row)
	contact := NewContactEntry(spaceID, contactID)
	module := NewContactusSpaceEntry(spaceID)
	if err := tx.GetMulti(ctx, []record.Record{r, contact.Record, module.Record}); err != nil {
		return zero, err
	}
	if err := provePrivateContactUniqueness(ctx, tx, spaceID, uid, contactID, true); err != nil {
		return zero, err
	}
	e := row.Event
	if !r.Exists() || !row.Active || e.Validate() != nil || e.Action != c.PrivateMembershipMutationAdmit || e.SpaceID != spaceID || e.ActorUID != uid || e.ContactID != contactID {
		return zero, c.ErrPrivateMembershipForbidden
	}
	immutable := c.VerifiedPrivateMembershipEvent{}
	er := record.NewRecordWithData(privateMembershipEventKey(spaceID, e.AuthorityEventID), &immutable)
	if err := tx.Get(ctx, er); err != nil {
		return zero, err
	}
	if !er.Exists() || !reflect.DeepEqual(immutable, e) || contact.Data.Status != dbmodels.StatusActive || contact.Data.UserID != uid || contact.Data.MembershipGeneration != e.MembershipGeneration || contact.Data.BindingGeneration != e.BindingGeneration || !reflect.DeepEqual(contact.Data.Roles, e.Roles) {
		return zero, c.ErrPrivateMembershipStaleGeneration
	}
	for id, b := range module.Data.Contacts {
		if b != nil && (len(b.Accounts) > 0 || (b.UserID == uid && id != contactID)) {
			return zero, privateMembershipError()
		}
	}
	if row.NativeEvent.SpaceID != string(spaceID) || row.NativeEvent.Status != "active" || row.NativeEvent.Member != (e.SubjectKind == c.PrivateMembershipSubjectMember) {
		return zero, c.ErrPrivateMembershipStaleGeneration
	}
	nativeRec, err := contractdal.NewAuthorityEventRecord(row.NativeEvent)
	if err != nil {
		return zero, c.ErrPrivateMembershipUnavailable
	}
	expected := row.NativeEvent
	if err = tx.Get(ctx, nativeRec); err != nil {
		return zero, err
	}
	actual, ok := nativeRec.Data().(*contract4contactus.ContactAuthorityEvent)
	if !ok || !nativeRec.Exists() || !reflect.DeepEqual(*actual, expected) || expected.MembershipGeneration != e.MembershipGeneration || expected.BindingGeneration != e.BindingGeneration || expected.UserID != uid || expected.ContactID != contactID {
		return zero, c.ErrPrivateMembershipStaleGeneration
	}
	b := module.Data.Contacts[contactID]
	if module.Data.PrivateMembershipGate != e.InviteGate || b == nil || b.UserID != uid || !b.Joined || !reflect.DeepEqual(b.Roles, e.Roles) || (e.SubjectKind == c.PrivateMembershipSubjectMember) != slices.Contains(module.Data.UserIDs, uid) {
		return zero, privateMembershipError()
	}
	return c.PrivateContactGenerationSnapshot{SpaceID: spaceID, ContactID: contactID, ActorUID: uid, AccountContinuityID: e.AccountContinuityID, Status: dbmodels.StatusActive, Roles: slices.Clone(e.Roles), MembershipGeneration: e.MembershipGeneration, BindingGeneration: e.BindingGeneration, AuthorityEventID: e.AuthorityEventID}, nil
}
