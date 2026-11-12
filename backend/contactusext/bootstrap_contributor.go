// Copyright 2026 Sneat.app
package contactusext

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	contractdal "github.com/sneat-co/sneat-ext-contracts/contactus/dal4contactus"
	core "github.com/sneat-co/sneat-go-core"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// Core owns the company, reserved user, claims and replay. This participant
// supplies only Contactus-owned canonical records from the trusted inputs.
type contactusBootstrapContributor struct{}

func bootstrapOwnerContactID(spaceID coretypes.SpaceID, uid string) string {
	h := sha256.Sum256([]byte(string(spaceID) + "\x00" + uid))
	return "owner_" + hex.EncodeToString(h[:])[:32]
}
func newBootstrapContact(spaceID coretypes.SpaceID, id, uid, title, actor string, roles []string, now time.Time) (dal4contactus.ContactEntry, error) {
	contact := dal4contactus.NewContactEntry(spaceID, id)
	contact.Data.ContactBrief = briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson, Title: title, Gender: dbmodels.GenderUnknown, AgeGroup: dbmodels.AgeGroupUnknown, UserID: uid, Roles: slices.Clone(roles), Joined: true}
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.CreatedAt = now
	contact.Data.CreatedBy = actor
	contact.Data.IncreaseVersion(now, actor)
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.RotateAuthorityGenerations()
	if err := contact.Data.Validate(); err != nil {
		return contact, err
	}
	return contact, nil
}
func (contactusBootstrapContributor) BuildBootstrapContactRecords(spaceID coretypes.SpaceID, ownerUID, systemUID, systemContactID string, systemRoles []string, createdAt time.Time) ([]record.Record, error) {
	// Use the owning key constructor's exact predicate before constructing it;
	// malformed trusted bootstrap configuration must return an error, not panic.
	if systemContactID == "" || !core.IsAlphanumericOrUnderscore(systemContactID) {
		return nil, errors.New("invalid bootstrap system contact ID")
	}
	ownerContactID := bootstrapOwnerContactID(spaceID, ownerUID)
	if ownerContactID == systemContactID {
		return nil, errors.New("bootstrap owner and system contact identities collide")
	}
	owner, err := newBootstrapContact(spaceID, ownerContactID, ownerUID, "Owner", ownerUID, []string{const4contactus.SpaceMemberRoleOwner, const4contactus.SpaceMemberRoleMember}, createdAt)
	if err != nil {
		return nil, fmt.Errorf("invalid bootstrap owner contact: %w", err)
	}
	// Do not use the ordinary member builder: it adds 'member'. Reserved system
	// roles must remain EXACTLY those already validated by Core's role policy.
	system, err := newBootstrapContact(spaceID, systemContactID, systemUID, "System", ownerUID, systemRoles, createdAt)
	if err != nil {
		return nil, fmt.Errorf("invalid bootstrap system contact: %w", err)
	}
	module := dal4contactus.NewContactusSpaceEntry(spaceID)
	module.Data.AddContact(ownerContactID, &owner.Data.ContactBrief)
	module.Data.AddContact(systemContactID, &system.Data.ContactBrief)
	module.Data.AddUserID(ownerUID)
	module.Data.AddUserID(systemUID)
	// Both fresh module keys and briefs are already validated above; Core
	// additionally validates every full owning record before any insertion.
	records := []record.Record{module.Record, owner.Record, system.Record}
	for _, contact := range []dal4contactus.ContactEntry{owner, system} {
		event, e := contractdal.NewAuthorityEventRecord(contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(spaceID), ContactID: contact.ID, UserID: contact.Data.UserID, MembershipGeneration: contact.Data.MembershipGeneration, BindingGeneration: contact.Data.BindingGeneration, Status: string(contact.Data.Status), Member: dal4contactus.NewContactAuthorityState(contact.Data.ContactBase).Member, TransitionKind: contract4contactus.ContactAuthorityTransitionCreation, ObservedAt: createdAt.UTC()})
		if e != nil {
			return nil, e
		}
		records = append(records, event)
	}
	return records, nil
}
