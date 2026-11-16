package dto4contactus

import (
	"strings"

	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"

	"github.com/strongo/validation"
)

type SetContactsStatusRequest struct {
	ContactsRequest
	Status string `json:"status"`
}

func (v SetContactsStatusRequest) Validate() error {
	if err := v.ContactsRequest.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(v.Status) == "" {
		return validation.NewErrRequestIsMissingRequiredField("status")
	}
	// The statuses a contact record accepts (ContactBase.Validate): any other
	// value used to reach the write phase and fail record validation (500).
	switch v.Status {
	case briefs4contactus.ContactStatusActive, briefs4contactus.ContactStatusArchived, briefs4contactus.ContactStatusDeleted:
		return nil
	default:
		return validation.NewErrBadRequestFieldValue("status", "unknown value: "+v.Status)
	}
}
