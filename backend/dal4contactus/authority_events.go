package dal4contactus

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	contractdal "github.com/sneat-co/sneat-ext-contracts/contactus/dal4contactus"
	core "github.com/sneat-co/sneat-go-core"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// MemberAuthority is native membership evidence, never project-role authority.
// Eligible legacy members remain visible to previews even before enrollment.
type MemberAuthority struct {
	SpaceID, ContactID, UserID              string
	MembershipGeneration, BindingGeneration string
	NeedsEnrollment                         bool
}

func ReadCurrentMemberAuthority(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, contactID, userID string) (MemberAuthority, error) {
	var empty MemberAuthority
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
	if space.Data.Status != dbmodels.StatusActive || user.Data.Status != dbmodels.StatusActive || user.Data.MergedIntoUserID != "" || contact.Data.Status != dbmodels.StatusActive || contact.Data.UserID != userID || !slices.Contains(contact.Data.Roles, "member") || !slices.Contains(space.Data.UserIDs, userID) || !slices.Contains(user.Data.SpaceIDs, string(spaceID)) || userBrief == nil || userBrief.UserContactID != contactID || !slices.Contains(userBrief.Roles, "member") || brief == nil || brief.UserID != userID || !slices.Contains(brief.Roles, "member") || !slices.Contains(module.Data.UserIDs, userID) {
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
	return MemberAuthority{SpaceID: string(spaceID), ContactID: contactID, UserID: userID, MembershipGeneration: contact.Data.MembershipGeneration, BindingGeneration: contact.Data.BindingGeneration, NeedsEnrollment: contact.Data.MembershipGeneration == "" || contact.Data.BindingGeneration == ""}, nil
}

// PreparedContactAuthorityEnrollment captures the ORIGINAL transaction. Prepare
// all cohort members before Apply: Apply performs writes only, with no queries.
type PreparedContactAuthorityEnrollment struct {
	tx       dal.ReadwriteTransaction
	snapshot MemberAuthority
	event    contract4contactus.ContactAuthorityEvent
	applied  bool
}

func PrepareContactAuthorityEnrollment(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, contactID, userID string) (*PreparedContactAuthorityEnrollment, error) {
	snapshot, err := ReadCurrentMemberAuthority(ctx, tx, spaceID, contactID, userID)
	if err != nil {
		return nil, err
	}
	plan := &PreparedContactAuthorityEnrollment{tx: tx, snapshot: snapshot}
	if snapshot.NeedsEnrollment {
		base := briefs4contactus.ContactBase{}
		base.RotateAuthorityGenerations()
		plan.snapshot.MembershipGeneration = base.MembershipGeneration
		plan.snapshot.BindingGeneration = base.BindingGeneration
		plan.snapshot.NeedsEnrollment = false
		plan.event = contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(spaceID), ContactID: contactID, UserID: userID, MembershipGeneration: base.MembershipGeneration, BindingGeneration: base.BindingGeneration, Status: "active", Member: true, ObservedAt: time.Now().UTC()}
	}
	return plan, nil
}
func (p *PreparedContactAuthorityEnrollment) Snapshot() MemberAuthority { return p.snapshot }
func (p *PreparedContactAuthorityEnrollment) Apply(ctx context.Context) error {
	if p.applied || p.event.V == 0 {
		return nil
	}
	event, err := contractdal.NewAuthorityEventRecord(p.event)
	if err != nil {
		return err
	}
	if err = p.tx.Update(ctx, NewContactKey(coretypes.SpaceID(p.snapshot.SpaceID), p.snapshot.ContactID), []update.Update{update.ByFieldName("membershipGeneration", p.snapshot.MembershipGeneration), update.ByFieldName("bindingGeneration", p.snapshot.BindingGeneration)}); err != nil {
		return err
	}
	if err = p.tx.Insert(ctx, event); err != nil {
		return err
	}
	p.applied = true
	return nil
}

// InsertContactAuthorityEvent performs NO reads and participates in its native
// writer's original transaction. The event is immutable and role-free.
func InsertContactAuthorityEvent(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, contactID string, base briefs4contactus.ContactBase, at time.Time) error {
	event, err := contractdal.NewAuthorityEventRecord(contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(spaceID), ContactID: contactID, UserID: base.UserID, MembershipGeneration: base.MembershipGeneration, BindingGeneration: base.BindingGeneration, Status: string(base.Status), Member: slices.Contains(base.Roles, "member"), ObservedAt: at.UTC()})
	if err != nil {
		return err
	}
	return tx.Insert(ctx, event)
}
