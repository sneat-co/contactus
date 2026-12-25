// Package actions4contactus contributes the Contactus conversational action
// catalog. Handlers call the injected application port only.
package actions4contactus

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/convo/convomodel"
	"github.com/sneat-co/sneat-go-core/convo/convoruntime"
	"github.com/sneat-co/sneat-go-core/convospec"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// CatalogID identifies this catalog.
const CatalogID = "contactus"

var configuredService contract4contactus.ConvoService = unconfiguredService{}

// ConfigureService binds the Contactus application capability at the host
// composition root. Passing nil is a startup configuration error.
func ConfigureService(service contract4contactus.ConvoService) {
	if service == nil {
		panic("contactus conversational service is nil")
	}
	configuredService = service
}

// Catalog returns the Contactus conversational capabilities. A service must be
// supplied by the host; an omitted service fails closed instead of allowing a
// bot package to reach persistence implicitly.
func Catalog(services ...contract4contactus.ConvoService) convoruntime.Catalog {
	service := configuredService
	if len(services) > 0 && services[0] != nil {
		service = services[0]
	}
	catalog := convoruntime.Catalog{
		ID:    CatalogID,
		Title: "Contacts (people in your space)",
		PromptHints: []string{
			`"add Jane Doe +353871234567 to contacts" means contacts.create with name and phone.`,
			`Deleting a contact is destructive and will be confirmed with the user.`,
		},
		Actions: []convoruntime.BoundAction{
			{Def: createDef, Execute: func(ctx convoruntime.ContextWithUser, spaceID coretypes.SpaceID, args map[string]any) (convomodel.ActionResult, error) {
				return executeCreate(service, ctx, spaceID, args)
			}},
			{Def: listDef, Execute: func(ctx convoruntime.ContextWithUser, spaceID coretypes.SpaceID, args map[string]any) (convomodel.ActionResult, error) {
				return executeList(service, ctx, spaceID, args)
			}},
			{Def: deleteDef,
				Resolve: func(ctx convoruntime.ContextWithUser, spaceID coretypes.SpaceID, args map[string]any) (map[string]any, string, error) {
					return resolveDelete(service, ctx, spaceID, args)
				},
				Execute: func(ctx convoruntime.ContextWithUser, spaceID coretypes.SpaceID, args map[string]any) (convomodel.ActionResult, error) {
					return executeDelete(service, ctx, spaceID, args)
				},
			},
		},
	}
	return catalog.MustWithRules(Rules, RuleFuncs)
}

var errServiceNotConfigured = errors.New("contactus conversational service is not configured")

type unconfiguredService struct{}

func (unconfiguredService) CreateContact(context.Context, contract4contactus.CreateContactRequest) (contract4contactus.Contact, error) {
	return contract4contactus.Contact{}, errServiceNotConfigured
}

func (unconfiguredService) ListContacts(context.Context, string) ([]contract4contactus.Contact, error) {
	return nil, errServiceNotConfigured
}

func (unconfiguredService) DeleteContact(context.Context, string, string) error {
	return errServiceNotConfigured
}

var createDef = convospec.ActionDef{
	ID:        "contacts.create",
	Extension: CatalogID,
	Summary:   "Create a contact",
	Description: "Creates a person contact in the space. Provide at least a name; " +
		"email and phone are optional.",
	Args: []convospec.ArgDef{
		{Name: "name", Type: convospec.ArgTypeString, Required: true, Description: "Full name, e.g. \"Jane Doe\""},
		{Name: "email", Type: convospec.ArgTypeString, Description: "Email address"},
		{Name: "phone", Type: convospec.ArgTypeString, Description: "Phone number"},
	},
	Examples: []convospec.Example{
		{UserText: "add Jane Doe jane@example.com to contacts", Args: map[string]any{"name": "Jane Doe", "email": "jane@example.com"}},
	},
	Result: "created contact ID and name",
}

var listDef = convospec.ActionDef{
	ID:        "contacts.list",
	Extension: CatalogID,
	Summary:   "List contacts of the space",
	Examples: []convospec.Example{
		{UserText: "list my contacts", Args: map[string]any{}},
	},
	Result: "contact names",
}

var deleteDef = convospec.ActionDef{
	ID:        "contacts.delete",
	Extension: CatalogID,
	Summary:   "Delete a contact",
	Confirm:   true,
	Args: []convospec.ArgDef{
		{Name: "name", Type: convospec.ArgTypeString, Description: "Contact name to delete (will be resolved to an ID)"},
		{Name: "contactID", Type: convospec.ArgTypeString, Description: "Exact contact ID, if known"},
	},
	Examples: []convospec.Example{
		{UserText: "delete contact John Smith", Args: map[string]any{"name": "John Smith"}},
	},
	Result: "confirmation of deletion",
}

func executeCreate(service contract4contactus.ConvoService, ctx convoruntime.ContextWithUser, spaceID coretypes.SpaceID, args map[string]any) (result convomodel.ActionResult, err error) {
	name, _ := args["name"].(string)
	email, _ := args["email"].(string)
	phone, _ := args["phone"].(string)
	contact, err := service.CreateContact(ctx, contract4contactus.CreateContactRequest{
		SpaceID: string(spaceID),
		Name:    name,
		Email:   email,
		Phone:   phone,
	})
	if err != nil {
		return result, err
	}
	result.Summary = fmt.Sprintf("Created contact %s.", name)
	result.Data = map[string]any{"contactID": contact.ID}
	return result, nil
}

func executeList(service contract4contactus.ConvoService, ctx convoruntime.ContextWithUser, spaceID coretypes.SpaceID, _ map[string]any) (result convomodel.ActionResult, err error) {
	contacts, err := service.ListContacts(ctx, string(spaceID))
	if err != nil {
		return result, err
	}
	names := make([]string, 0, len(contacts))
	for _, contact := range contacts {
		if contact.Name != "" {
			names = append(names, contact.Name)
		}
	}
	if len(names) == 0 {
		result.Summary = "You have no contacts in this space yet."
		return result, nil
	}
	sort.Strings(names)
	result.Summary = fmt.Sprintf("You have %d contact(s): %s.", len(names), strings.Join(names, ", "))
	result.Data = names
	return result, nil
}

// resolveDelete maps a contact name to a contact ID before confirmation.
func resolveDelete(service contract4contactus.ConvoService, ctx convoruntime.ContextWithUser, spaceID coretypes.SpaceID, args map[string]any) (map[string]any, string, error) {
	if contactID, _ := args["contactID"].(string); contactID != "" {
		return args, "Delete this contact?", nil
	}
	name, _ := args["name"].(string)
	if name == "" {
		return nil, "", convoruntime.ClarificationError{Question: "Which contact should I delete?"}
	}
	contacts, err := service.ListContacts(ctx, string(spaceID))
	if err != nil {
		return nil, "", err
	}
	var matchedIDs, matchedNames []string
	needle := strings.ToLower(name)
	for _, contact := range contacts {
		if strings.Contains(strings.ToLower(contact.Name), needle) {
			matchedIDs = append(matchedIDs, contact.ID)
			matchedNames = append(matchedNames, contact.Name)
		}
	}
	switch len(matchedIDs) {
	case 0:
		return nil, "", convoruntime.ClarificationError{Question: fmt.Sprintf("I could not find a contact matching %q.", name)}
	case 1:
		resolved := map[string]any{"contactID": matchedIDs[0], "name": matchedNames[0]}
		return resolved, fmt.Sprintf("Delete contact %q?", matchedNames[0]), nil
	default:
		sort.Strings(matchedNames)
		return nil, "", convoruntime.ClarificationError{
			Question: fmt.Sprintf("Multiple contacts match %q: %s. Which one?", name, strings.Join(matchedNames, ", ")),
		}
	}
}

func executeDelete(service contract4contactus.ConvoService, ctx convoruntime.ContextWithUser, spaceID coretypes.SpaceID, args map[string]any) (result convomodel.ActionResult, err error) {
	contactID, _ := args["contactID"].(string)
	if contactID == "" {
		return result, convoruntime.ClarificationError{Question: "Which contact should I delete?"}
	}
	if err = service.DeleteContact(ctx, string(spaceID), contactID); err != nil {
		return result, err
	}
	name, _ := args["name"].(string)
	if name == "" {
		name = contactID
	}
	result.Summary = fmt.Sprintf("Deleted contact %s.", name)
	return result, nil
}
