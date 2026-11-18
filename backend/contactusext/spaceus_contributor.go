package contactusext

import (
	"fmt"
	"time"

	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	contractdal "github.com/sneat-co/sneat-ext-contracts/contactus/dal4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// spaceusContactusContributor implements facade4spaceus.ContactusSpaceContributor.
// It builds the contactus records (contactus space + creator member) that must be
// persisted when a new space is created, keeping spaceus decoupled from contactus DAL types.
type spaceusContactusContributor struct{}

func (spaceusContactusContributor) BuildSpaceCreationRecords(
	spaceID coretypes.SpaceID,
	userContactID string,
	creatorBrief briefs4contactus.ContactBrief,
	createdAt time.Time,
	byUserID string,
) (records []record.Record, err error) {
	contactusSpace := dal4contactus.NewContactusSpaceEntry(spaceID)
	contactusSpace.Data.AddContact(userContactID, &creatorBrief)
	// The creator's derived module UserIDs index must come from the creator's
	// own brief.UserID, never from the audit actor (byUserID), which may differ.
	if creatorBrief.UserID != "" {
		contactusSpace.Data.AddUserID(creatorBrief.UserID)
	}
	if err = contactusSpace.Data.Validate(); err != nil {
		return nil, fmt.Errorf("newly created contactus space record is not valid: %w", err)
	}
	contactusSpace.Record.MarkAsChanged()
	contactusSpace.Record.SetError(nil)

	memberRecords, err := newSpaceMemberCreationRecords(spaceID, userContactID, creatorBrief, createdAt, byUserID)
	if err != nil {
		return nil, err
	}
	return append([]record.Record{contactusSpace.Record}, memberRecords...), nil
}

func newSpaceMemberCreationRecords(spaceID coretypes.SpaceID, userContactID string, creatorBrief briefs4contactus.ContactBrief, createdAt time.Time, byUserID string) ([]record.Record, error) {
	member, err := newMemberContactEntryFromContactBrief(spaceID, userContactID, creatorBrief, createdAt, byUserID)
	if err != nil {
		return nil, fmt.Errorf("failed to create member's record: %w", err)
	}
	event, err := contractdal.NewAuthorityEventRecord(contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(spaceID), ContactID: userContactID, UserID: member.Data.UserID, MembershipGeneration: member.Data.MembershipGeneration, BindingGeneration: member.Data.BindingGeneration, Status: string(member.Data.Status), Member: true, TransitionKind: contract4contactus.ContactAuthorityTransitionCreation, ObservedAt: createdAt.UTC()})
	if err != nil {
		return nil, err
	}
	return []record.Record{member.Record, event}, nil
}

// newMemberContactEntryFromContactBrief creates a member record from member's brief.
// Moved here from spaceus/facade4spaceus/member_helpers.go as part of the contactus cycle-break.
func newMemberContactEntryFromContactBrief(
	spaceID coretypes.SpaceID,
	contactID string,
	memberBrief briefs4contactus.ContactBrief,
	now time.Time,
	byUserID string,
) (
	member dal4contactus.ContactEntry,
	err error,
) {
	if err = memberBrief.Validate(); err != nil {
		return member, fmt.Errorf("supplied member brief is not valid: %w", err)
	}
	member = dal4contactus.NewContactEntry(spaceID, contactID)
	member.Data.ContactBrief = memberBrief
	member.Data.RotateAuthorityGenerations()
	member.Data.Status = dbmodels.StatusActive
	_ = member.Data.AddRole(const4contactus.SpaceMemberRoleMember)
	member.Data.CreatedAt = now
	member.Data.CreatedBy = byUserID
	dbo4linkage.UpdateRelatedIDs(spaceID, &member.Data.WithRelated, &member.Data.WithRelatedIDs)
	member.Data.IncreaseVersion(now, byUserID)
	if err = member.Data.Validate(); err != nil {
		member.Record.SetError(err)
		return member, fmt.Errorf("failed to validate member data: %w", err)
	}
	member.Record.SetError(nil)
	return member, nil
}
