package facade4contactus

import (
	"fmt"

	"github.com/sneat-co/contactus/backend/checks4contactus"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
)

var createContact = CreateContact

// CreateMember adds members to a space
func CreateMember(
	ctx facade.ContextWithUser,
	request dal4contactus.CreateMemberRequest,
) (
	contact dal4contactus.ContactEntry,
	err error,
) {
	if err = request.Validate(); err != nil {
		return contact, fmt.Errorf("invalid CreateMemberRequest: %w", err)
	}
	createContactRequest := dto4contactus.CreateContactRequest{
		SpaceRequest: request.SpaceRequest,
		WithRelated:  request.WithRelated,
		Status:       request.Status,
		Type:         briefs4contactus.ContactTypePerson,
		Person:       &request.CreatePersonRequest,
	}
	if !checks4contactus.IsSpaceMember(request.Roles) {
		createContactRequest.Roles = append(createContactRequest.Roles, const4contactus.SpaceMemberRoleMember)
	}
	if contact, err = createContact(ctx, false, createContactRequest); err != nil {
		return contact, err
	}
	if contact.Data == nil {
		return contact, fmt.Errorf("CreateContact returned nil response data")
	}
	if !checks4contactus.IsSpaceMember(contact.Data.Roles) {
		err = fmt.Errorf("created contact does not have space member role")
		return contact, err
	}
	return contact, err
}
