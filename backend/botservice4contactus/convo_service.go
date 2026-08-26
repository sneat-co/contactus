// Package botservice4contactus adapts Contactus application facades to the
// persistence-free conversational client contract.
package botservice4contactus

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/contactus/backend/facade4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// Service implements the Contactus conversational client contract using the
// existing membership-gated application facades.
type Service struct{}

// New returns the default Contactus conversational service implementation.
func New() contract4contactus.ConvoService {
	return Service{}
}

func contextWithUser(ctx context.Context) (facade.ContextWithUser, error) {
	userCtx, ok := ctx.(facade.ContextWithUser)
	if !ok {
		return nil, fmt.Errorf("contactus conversational service requires a user context")
	}
	return userCtx, nil
}

// CreateContact creates a person contact through the Contactus application
// facade, mapping the compact client request at this boundary.
func (Service) CreateContact(ctx context.Context, request contract4contactus.CreateContactRequest) (contract4contactus.Contact, error) {
	userCtx, err := contextWithUser(ctx)
	if err != nil {
		return contract4contactus.Contact{}, err
	}
	name := &person.NameFields{}
	if firstName, lastName, found := strings.Cut(request.Name, " "); found {
		name.FirstName, name.LastName = firstName, lastName
	} else {
		name.FirstName = request.Name
	}
	personRequest := &dto4contactus.CreatePersonRequest{
		ContactBase: briefs4contactus.ContactBase{
			Status: dbmodels.StatusActive,
			ContactBrief: briefs4contactus.ContactBrief{
				Type:     briefs4contactus.ContactTypePerson,
				Gender:   dbmodels.GenderUnknown,
				AgeGroup: dbmodels.AgeGroupUnknown,
				Names:    name,
			},
		},
	}
	if request.Email != "" {
		personRequest.Emails = map[string]*with.CommunicationChannelProps{
			request.Email: channelProps(userCtx),
		}
	}
	if request.Phone != "" {
		personRequest.Phones = map[string]*with.CommunicationChannelProps{
			request.Phone: channelProps(userCtx),
		}
	}
	contact, err := facade4contactus.CreateContact(userCtx, false, dto4contactus.CreateContactRequest{
		Status:       dbmodels.StatusActive,
		Type:         briefs4contactus.ContactTypePerson,
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID(request.SpaceID)},
		Person:       personRequest,
	})
	if err != nil {
		return contract4contactus.Contact{}, err
	}
	return contract4contactus.Contact{ID: contact.ID, Name: contactName(name)}, nil
}

func channelProps(ctx facade.ContextWithUser) *with.CommunicationChannelProps {
	props := &with.CommunicationChannelProps{Type: with.CommunicationChannelTypePersonal}
	props.CreatedAt = time.Now()
	props.CreatedBy = ctx.User().GetUserID()
	return props
}

func contactName(name *person.NameFields) string {
	if name == nil {
		return ""
	}
	return strings.TrimSpace(strings.Join(strings.Fields(name.FirstName+" "+name.LastName), " "))
}

// ListContacts returns compact presentation-safe Contactus contact views.
func (Service) ListContacts(ctx context.Context, spaceID string) ([]contract4contactus.Contact, error) {
	userCtx, err := contextWithUser(ctx)
	if err != nil {
		return nil, err
	}
	briefs, err := facade4contactus.GetContactBriefs(userCtx, dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID(spaceID)})
	if err != nil {
		return nil, err
	}
	contacts := make([]contract4contactus.Contact, 0, len(briefs))
	for id, brief := range briefs {
		if brief == nil {
			continue
		}
		if name := contactName(brief.Names); name != "" {
			contacts = append(contacts, contract4contactus.Contact{ID: id, Name: name})
		}
	}
	return contacts, nil
}

// DeleteContact deletes a Contactus contact through the application facade.
func (Service) DeleteContact(ctx context.Context, spaceID, contactID string) error {
	userCtx, err := contextWithUser(ctx)
	if err != nil {
		return err
	}
	return facade4contactus.DeleteContact(userCtx, dto4contactus.ContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID(spaceID)},
		ContactID:    contactID,
	})
}
