package dto4contactus

import (
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	core "github.com/sneat-co/sneat-go-core"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/strongo/validation"
)

// ContactSearchRequest searches the current Space's active person directory.
// Empty query lists the first page of contacts.
type ContactSearchRequest struct {
	dto4spaceus.SpaceRequest
	Query string `json:"query,omitempty"`
}

type ContactSummary struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// IsChild indicates the Space child role. It does not indicate the person's age.
	IsChild bool `json:"isChild"`
}

type ContactSearchResult struct {
	SpaceID    coretypes.SpaceID `json:"spaceID"`
	SpaceTitle string            `json:"spaceTitle"`
	Contacts   []ContactSummary  `json:"contacts"`
	Truncated  bool              `json:"truncated"`
}

type ContactProfileRequest struct {
	ContactRequest
}

func (r ContactProfileRequest) Validate() error {
	if err := r.ContactRequest.Validate(); err != nil {
		return err
	}
	if !core.IsAlphanumericOrUnderscore(r.ContactID) {
		return validation.NewErrBadRequestFieldValue("contactID", "invalid contact identifier")
	}
	return nil
}

// ContactProfile is the minimal profile returned to an authorized caller.
type ContactProfile struct {
	ContactSummary
	SpaceID    coretypes.SpaceID `json:"spaceID"`
	SpaceTitle string            `json:"spaceTitle"`
	FirstName  string            `json:"firstName"`
	LastName   string            `json:"lastName"`
	Nickname   string            `json:"nickname"`
	Revision   int               `json:"revision"`
	// FullName is a stored display-name override kept by first name, last name and nickname edits.
	FullName string `json:"fullName,omitempty"`
	// HasOtherName indicates that an uneditable name remains, without revealing its value.
	HasOtherName bool `json:"hasOtherName,omitempty"`
	// FallbackTitle is relevant when all editable names may be cleared.
	FallbackTitle string `json:"fallbackTitle,omitempty"`
}

// ContactNameChanges omits fields the user did not edit. An empty string
// clears the field.
type ContactNameChanges struct {
	FirstName *string `json:"firstName,omitempty"`
	LastName  *string `json:"lastName,omitempty"`
	Nickname  *string `json:"nickname,omitempty"`
}

type ContactProfileEdit struct {
	ContactProfileRequest
	ExpectedRevision *int               `json:"expectedRevision"`
	Changes          ContactNameChanges `json:"changes"`
}

// WebContactProfile adds names that only the reviewed web editor exposes.
type WebContactProfile struct {
	ID              string            `json:"id"`
	Title           string            `json:"title"`
	SpaceID         coretypes.SpaceID `json:"spaceID"`
	SpaceTitle      string            `json:"spaceTitle"`
	Revision        int               `json:"revision"`
	FirstName       string            `json:"firstName"`
	MiddleName      string            `json:"middleName,omitempty"`
	LastName        string            `json:"lastName"`
	Nickname        string            `json:"nickname"`
	FullName        string            `json:"fullName,omitempty"`
	HasRetainedName bool              `json:"hasRetainedName,omitempty"`
	FallbackTitle   string            `json:"fallbackTitle,omitempty"`
}

type WebContactNameChanges struct {
	ContactNameChanges
	MiddleName *string `json:"middleName,omitempty"`
	FullName   *string `json:"fullName,omitempty"`
}

type WebContactProfileEdit struct {
	ContactProfileRequest
	ExpectedRevision *int                  `json:"expectedRevision"`
	Changes          WebContactNameChanges `json:"changes"`
}

func (r ContactProfileEdit) Validate() error {
	return validateProfileEdit(r.ContactProfileRequest, r.ExpectedRevision, r.Changes.hasChanges())
}

func (r WebContactProfileEdit) Validate() error {
	return validateProfileEdit(r.ContactProfileRequest, r.ExpectedRevision,
		r.Changes.hasChanges() || r.Changes.MiddleName != nil || r.Changes.FullName != nil)
}

func (c ContactNameChanges) hasChanges() bool {
	return c.FirstName != nil || c.LastName != nil || c.Nickname != nil
}

func validateProfileEdit(ref ContactProfileRequest, revision *int, hasChanges bool) error {
	if err := ref.Validate(); err != nil {
		return err
	}
	if revision == nil || *revision < 0 {
		return validation.NewErrBadRequestFieldValue("expectedRevision", "the reviewed revision is required")
	}
	if !hasChanges {
		return validation.NewErrBadRequestFieldValue("changes", "at least one name change is required")
	}
	return nil
}
