package dto4contactus

import (
	"strings"

	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/validation"
)

type SetContactsStatusRequest struct {
	ContactsRequest
	Status string `json:"status"`
}

// Validate refuses a malformed request before any membership check runs: an
// unknown status is a client error (BadRequest), whoever sends it (finding
// F14 of spec/features/space-membership).
func (v SetContactsStatusRequest) Validate() error {
	if err := v.ContactsRequest.Validate(); err != nil {
		return err
	}
	switch v.Status {
	case dbmodels.StatusActive, dbmodels.StatusArchived, dbmodels.StatusDeleted:
		return nil
	}
	if strings.TrimSpace(v.Status) == "" {
		return validation.NewErrRequestIsMissingRequiredField("status")
	}
	return validation.NewErrBadRequestFieldValue("status", "must be one of: active, archived, deleted")
}
