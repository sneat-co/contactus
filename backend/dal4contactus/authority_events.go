package dal4contactus

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/memberremoval4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	contractdal "github.com/sneat-co/sneat-ext-contracts/contactus/dal4contactus"
	core "github.com/sneat-co/sneat-go-core"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// MemberAuthority is native membership evidence, never project-role authority.
// Eligible legacy members remain visible to previews even before enrollment.
// NeedsEnrollment also covers a legacy member whose reciprocal facts are all
// valid but whose derived Contactus module UserIDs index is missing.
type MemberAuthority struct {
	SpaceID, ContactID, UserID              string
	MembershipGeneration, BindingGeneration string
	NeedsEnrollment                         bool
}

// contactAuthorityProof carries the read-only proof plus the module snapshot a
// repair plan needs. The module UserIDs index is derived metadata: only its
// membership of this exact user may be missing from an otherwise reciprocal,
// active membership graph.
type contactAuthorityProof struct {
	snapshot            MemberAuthority
	module              ContactusSpaceEntry
	moduleUserIDMissing bool
}

func ReadCurrentMemberAuthority(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, contactID, userID string) (MemberAuthority, error) {
	proof, err := readCurrentMemberAuthority(ctx, tx, spaceID, contactID, userID)
	return proof.snapshot, err
}

func readCurrentMemberAuthority(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, contactID, userID string) (contactAuthorityProof, error) {
	var empty contactAuthorityProof
	if tx == nil || coretypes.ValidateSpaceID(spaceID) != nil || !core.IsAlphanumericOrUnderscore(contactID) || userID == "" || strings.TrimSpace(userID) != userID || strings.ContainsAny(userID, "/\\") {
		return empty, errors.New("invalid native membership identity")
	}
	space := dbo4spaceus.NewSpaceEntry(spaceID)
	user := dbo4userus.NewUserEntry(userID)
	contact := NewContactEntry(spaceID, contactID)
	module := NewContactusSpaceEntry(spaceID)
	if err := tx.GetMulti(ctx, []record.Record{space.Record, user.Record, contact.Record, module.Record}); err != nil {
		return empty, err
	}
	userBrief := user.Data.GetUserSpaceInfoByID(spaceID)
	brief := module.Data.Contacts[contactID]
	if space.Data.Status != dbmodels.StatusActive || user.Data.Status != dbmodels.StatusActive || user.Data.MergedIntoUserID != "" || contact.Data.Status != dbmodels.StatusActive || contact.Data.UserID != userID || !slices.Contains(contact.Data.Roles, const4contactus.SpaceMemberRoleMember) || !slices.Contains(space.Data.UserIDs, userID) || !slices.Contains(user.Data.SpaceIDs, string(spaceID)) || userBrief == nil || userBrief.UserContactID != contactID || !slices.Contains(userBrief.Roles, const4contactus.SpaceMemberRoleMember) || brief == nil || brief.UserID != userID || !slices.Contains(brief.Roles, const4contactus.SpaceMemberRoleMember) {
		return empty, errors.New("current reciprocal membership is unproved")
	}
	// Missing epochs are legacy metadata; malformed nonempty epochs are never evidence.
	for _, epoch := range []string{contact.Data.MembershipGeneration, contact.Data.BindingGeneration} {
		if epoch == "" {
			continue
		}
		if err := (contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(spaceID), ContactID: contactID, MembershipGeneration: epoch, BindingGeneration: epoch, Status: "active", ObservedAt: time.Now().UTC()}).Validate(); err != nil {
			return empty, errors.New("invalid current native authority epoch")
		}
	}
	moduleUserIDMissing := !slices.Contains(module.Data.UserIDs, userID)
	epochsMissing := contact.Data.MembershipGeneration == "" || contact.Data.BindingGeneration == ""
	return contactAuthorityProof{
		snapshot: MemberAuthority{
			SpaceID:              string(spaceID),
			ContactID:            contactID,
			UserID:               userID,
			MembershipGeneration: contact.Data.MembershipGeneration,
			BindingGeneration:    contact.Data.BindingGeneration,
			NeedsEnrollment:      epochsMissing || moduleUserIDMissing,
		},
		module:              module,
		moduleUserIDMissing: moduleUserIDMissing,
	}, nil
}

// PreparedContactAuthorityEnrollment captures the ORIGINAL transaction. Prepare
// all cohort members before Apply: Apply performs writes only, with no queries.
type PreparedContactAuthorityEnrollment struct {
	tx            dal.ReadwriteTransaction
	snapshot      MemberAuthority
	event         contract4contactus.ContactAuthorityEvent
	moduleKey     *record.Key
	moduleUpdates []update.Update
	applied       bool
}

func PrepareContactAuthorityEnrollment(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, contactID, userID string) (*PreparedContactAuthorityEnrollment, error) {
	proof, err := readCurrentMemberAuthority(ctx, tx, spaceID, contactID, userID)
	if err != nil {
		return nil, err
	}
	plan := &PreparedContactAuthorityEnrollment{tx: tx, snapshot: proof.snapshot}
	if proof.moduleUserIDMissing {
		if updates := proof.module.Data.AddUserID(userID); len(updates) > 0 {
			plan.moduleKey = proof.module.Record.Key()
			plan.moduleUpdates = updates
		}
	}
	if proof.snapshot.MembershipGeneration == "" || proof.snapshot.BindingGeneration == "" {
		base := briefs4contactus.ContactBase{}
		base.RotateAuthorityGenerations()
		plan.snapshot.MembershipGeneration = base.MembershipGeneration
		plan.snapshot.BindingGeneration = base.BindingGeneration
		plan.event = contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(spaceID), ContactID: contactID, UserID: userID, MembershipGeneration: base.MembershipGeneration, BindingGeneration: base.BindingGeneration, Status: "active", Member: true, TransitionKind: contract4contactus.ContactAuthorityTransitionMetadataRepair, ObservedAt: time.Now().UTC()}
	}
	plan.snapshot.NeedsEnrollment = false
	return plan, nil
}
func (p *PreparedContactAuthorityEnrollment) Snapshot() MemberAuthority { return p.snapshot }

// Apply persists one prepared enrollment. It remains valid for a single-member
// cohort. A cohort with several members of the SAME Contactus space MUST use
// ApplyContactAuthorityEnrollmentPlans: each plan's derived module UserIDs
// index was read independently before any write, so applying two plans
// sequentially would write the second plan's snapshot over the first member's
// index addition.
func (p *PreparedContactAuthorityEnrollment) Apply(ctx context.Context) error {
	if p.applied {
		return nil
	}
	var (
		event record.Record
		err   error
	)
	if p.event.V != 0 {
		if event, err = contractdal.NewAuthorityEventRecord(p.event); err != nil {
			return err
		}
	}
	if len(p.moduleUpdates) > 0 {
		if err = p.tx.Update(ctx, p.moduleKey, p.moduleUpdates); err != nil {
			return err
		}
	}
	if event != nil {
		if err = p.tx.Update(ctx, NewContactKey(coretypes.SpaceID(p.snapshot.SpaceID), p.snapshot.ContactID), []update.Update{update.ByFieldName("membershipGeneration", p.snapshot.MembershipGeneration), update.ByFieldName("bindingGeneration", p.snapshot.BindingGeneration)}); err != nil {
			return err
		}
		if err = p.tx.Insert(ctx, event); err != nil {
			return err
		}
	}
	p.applied = true
	return nil
}

// ApplyContactAuthorityEnrollmentPlans persists a prepared cohort in one call.
//
// Prepare every member against the SAME original transaction before invoking
// this function. Each plan contains the module UserIDs array as it was read
// before any write, so the plans' full-array updates are unioned per module
// and persisted exactly once. That preserves every strongly proved candidate
// instead of letting the last sequential Apply overwrite the earlier member.
//
// The function performs no reads and keeps no transaction cache. It validates
// the whole cohort before its first write: nil plans, plans without an original
// transaction, non-comparable or different transactions, and a mix of already
// applied and unapplied plans are rejected. Passing the same plan pointer more
// than once is safe. An all-applied cohort is an idempotent no-op.
func ApplyContactAuthorityEnrollmentPlans(ctx context.Context, plans ...*PreparedContactAuthorityEnrollment) error {
	if len(plans) == 0 {
		return nil
	}
	unique := make([]*PreparedContactAuthorityEnrollment, 0, len(plans))
	seen := make(map[*PreparedContactAuthorityEnrollment]struct{}, len(plans))
	var tx dal.ReadwriteTransaction
	applied, unapplied := 0, 0
	for _, plan := range plans {
		if plan == nil {
			return errors.New("contact authority enrollment plan is nil")
		}
		if _, ok := seen[plan]; ok {
			continue
		}
		seen[plan] = struct{}{}
		if plan.tx == nil {
			return errors.New("contact authority enrollment plan has no original transaction")
		}
		if tx == nil {
			tx = plan.tx
		} else if !sameContactAuthorityTransaction(tx, plan.tx) {
			return errors.New("contact authority enrollment plans must share one comparable original transaction")
		}
		if plan.applied {
			applied++
		} else {
			unapplied++
		}
		unique = append(unique, plan)
	}
	if applied > 0 && unapplied > 0 {
		return errors.New("contact authority enrollment plans mix applied and unapplied plans")
	}
	if unapplied == 0 {
		return nil
	}

	type moduleUnion struct {
		owner   *PreparedContactAuthorityEnrollment
		userIDs []string
		seen    map[string]struct{}
	}
	unions := make(map[string]*moduleUnion)
	for _, plan := range unique {
		if len(plan.moduleUpdates) == 0 {
			continue
		}
		if plan.moduleKey == nil {
			return errors.New("contact authority enrollment module update has no module key")
		}
		key := plan.moduleKey.String()
		union := unions[key]
		if union == nil {
			union = &moduleUnion{owner: plan, seen: make(map[string]struct{})}
			unions[key] = union
		}
		for _, moduleUpdate := range plan.moduleUpdates {
			if moduleUpdate == nil || moduleUpdate.FieldName() != "userIDs" {
				return fmt.Errorf("unexpected contact authority enrollment module update for %s", key)
			}
			userIDs, ok := moduleUpdate.Value().([]string)
			if !ok {
				return fmt.Errorf("invalid userIDs module update value for %s", key)
			}
			for _, userID := range userIDs {
				if _, exists := union.seen[userID]; exists {
					continue
				}
				union.seen[userID] = struct{}{}
				union.userIDs = append(union.userIDs, userID)
			}
		}
	}
	for _, plan := range unique {
		if len(plan.moduleUpdates) == 0 {
			continue
		}
		union := unions[plan.moduleKey.String()]
		if union.owner == plan {
			plan.moduleUpdates = []update.Update{update.ByFieldName("userIDs", union.userIDs)}
		} else {
			plan.moduleUpdates = nil
		}
	}
	for _, plan := range unique {
		if err := plan.Apply(ctx); err != nil {
			return err
		}
	}
	return nil
}

func sameContactAuthorityTransaction(a, b dal.ReadwriteTransaction) bool {
	if a == nil || b == nil {
		return false
	}
	av, bv := reflect.ValueOf(a), reflect.ValueOf(b)
	if av.Type() != bv.Type() || !av.Comparable() || !bv.Comparable() {
		return false
	}
	return a == b
}

// NewContactAuthorityState captures only the scalar membership facts a producer
// observed before mutation. Epochs, timestamps and write-reason booleans are
// deliberately excluded from provenance.
func NewContactAuthorityState(base briefs4contactus.ContactBase) contract4contactus.ContactAuthorityState {
	return contract4contactus.ContactAuthorityState{
		UserID: base.UserID,
		Status: string(base.Status),
		Member: slices.Contains(base.Roles, const4contactus.SpaceMemberRoleMember),
	}
}

// InsertContactAuthorityEvent performs NO reads and participates in its native
// writer's original transaction. The event is immutable and role-free. The
// optional transition kind is producer-declared provenance; omitting it keeps
// legacy/unspecified callers explicitly unknown rather than silently native.
func InsertContactAuthorityEvent(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, contactID string, base briefs4contactus.ContactBase, at time.Time, transitionKind ...contract4contactus.ContactAuthorityTransitionKind) error {
	_, err := insertContactAuthorityEvent(ctx, tx, spaceID, contactID, base, at, transitionKind...)
	return err
}

func insertContactAuthorityEvent(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, contactID string, base briefs4contactus.ContactBase, at time.Time, transitionKind ...contract4contactus.ContactAuthorityTransitionKind) (eventID string, err error) {
	event := contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(spaceID), ContactID: contactID, UserID: base.UserID, MembershipGeneration: base.MembershipGeneration, BindingGeneration: base.BindingGeneration, Status: string(base.Status), Member: slices.Contains(base.Roles, const4contactus.SpaceMemberRoleMember), ObservedAt: at.UTC()}
	if len(transitionKind) > 0 {
		event.TransitionKind = transitionKind[0]
	}
	eventRecord, err := contractdal.NewAuthorityEventRecord(event)
	if err != nil {
		return "", err
	}
	if err = tx.Insert(ctx, eventRecord); err != nil {
		return "", err
	}
	return event.ID(), nil
}

// RecordContactAuthorityTransition inserts the authority event of a native
// transition from before to base, and when the transition ends a user's
// membership through this contact, enqueues the member-removal hook
// (memberremoval4contactus) in the same transaction, with the event as the
// proof that the change committed. It performs no reads.
func RecordContactAuthorityTransition(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, contactID string, before *contract4contactus.ContactAuthorityState, base briefs4contactus.ContactBase, at time.Time) error {
	return recordContactAuthorityTransition(ctx, tx, spaceID, contactID, before, base, at, nil)
}

// recordContactAuthorityTransition also enqueues the hook for declared: users
// a writer knows are losing access through this contact even when the
// contact's own authority facts do not show it (a brief bound to a user the
// contact record does not name).
func recordContactAuthorityTransition(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, contactID string, before *contract4contactus.ContactAuthorityState, base briefs4contactus.ContactBase, at time.Time, declared []string) error {
	after := NewContactAuthorityState(base)
	eventID, err := insertContactAuthorityEvent(ctx, tx, spaceID, contactID, base, at, contract4contactus.ClassifyContactAuthorityTransition(before, after))
	if err != nil {
		return err
	}
	return enqueueMemberRemovals(ctx, spaceID, contactID, departedUserIDs(before, after, declared), eventID)
}

// departedUserIDs lists, once each, the users who were active members through
// a contact before a transition and are not after it, plus declared.
func departedUserIDs(before *contract4contactus.ContactAuthorityState, after contract4contactus.ContactAuthorityState, declared []string) (userIDs []string) {
	add := func(userID string) {
		if userID != "" && !slices.Contains(userIDs, userID) {
			userIDs = append(userIDs, userID)
		}
	}
	if before != nil && isActiveMember(*before) && (!isActiveMember(after) || after.UserID != before.UserID) {
		add(before.UserID)
	}
	for _, userID := range declared {
		add(userID)
	}
	return userIDs
}

func isActiveMember(state contract4contactus.ContactAuthorityState) bool {
	return state.UserID != "" && state.Member && state.Status == string(dbmodels.StatusActive)
}

func enqueueMemberRemovals(ctx context.Context, spaceID coretypes.SpaceID, contactID string, userIDs []string, proofEventID string) error {
	for _, userID := range userIDs {
		if err := memberremoval4contactus.Enqueue(ctx, memberremoval4contactus.Departure{SpaceID: spaceID, ContactID: contactID, UserID: userID, ProofEventID: proofEventID}); err != nil {
			return err
		}
	}
	return nil
}
