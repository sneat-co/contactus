package dbo4contactus

import (
	"fmt"

	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/strongo/strongoapp/with"
)

// SpaceContactsCollection defines collection name for space contacts.
// We have `SpaceID` prefix as it can belong only to a single space, and SpaceID is also in record key as prefix.
const SpaceContactsCollection = "contacts"

// ContactDbo belongs only to a single space
type ContactDbo struct {
	//dbmodels.WithSpaceID -- not needed as it's in record key
	//dbmodels.WithUserIDs

	briefs4contactus.ContactBase
	dbo4linkage.WithRelatedAndIDs
	with.CreatedFields
	with.TagsField
	with.CommChannelFields
	briefs4contactus.WithMultiSpaceContacts[*briefs4contactus.ContactBrief]
	WithInvitesToContactBriefs // dbo4invitus.WithInvites // Invites to become a space member or to connect as a contact
}

// Validate returns error if not valid
func (v ContactDbo) Validate() error {
	if err := v.ContactBase.Validate(); err != nil {
		return fmt.Errorf("ContactRecordBase is not valid: %w", err)
	}
	if err := v.CreatedFields.Validate(); err != nil {
		return err
	}
	if err := v.TagsField.Validate(); err != nil {
		return err
	}
	if err := v.WithInvitesToContactBriefs.Validate(); err != nil {
		return err
	}
	if err := v.WithRelatedAndIDs.Validate(); err != nil {
		return err
	}
	if err := v.CommChannelFields.Validate(); err != nil {
		return err
	}
	return nil
}

// GetContactBase exposes canonical contact data to neutral owning participants.
// It carries no persistence or authorization capability.
func (v *ContactDbo) GetContactBase() *briefs4contactus.ContactBase {
	if v == nil {
		return nil
	}
	return &v.ContactBase
}
