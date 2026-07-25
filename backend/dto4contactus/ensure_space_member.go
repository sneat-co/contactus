package dto4contactus

import (
	"strings"

	"github.com/strongo/validation"
)

// SpaceMembershipAuthorisation describes which trusted application policy
// authorised a contact to become a space member.
type SpaceMembershipAuthorisation string

const (
	// SpaceMembershipByManager is used when an existing owner, administrator,
	// or contributor assigns membership.
	SpaceMembershipByManager SpaceMembershipAuthorisation = "manager"
	// SpaceMembershipBySelfJoin is used by an application after it has evaluated
	// that extension's join policy. It is intentionally not exposed as an HTTP
	// endpoint by Contactus.
	SpaceMembershipBySelfJoin SpaceMembershipAuthorisation = "self_join"
)

// EnsureSpaceMemberRequest idempotently promotes an existing contact to a
// generic space member and optionally binds it to an existing Sneat user.
type EnsureSpaceMemberRequest struct {
	ContactRequest
	RequestID     string                       `json:"requestID"`
	UserID        string                       `json:"userID,omitempty"`
	Owner         bool                         `json:"owner,omitempty"`
	Authorisation SpaceMembershipAuthorisation `json:"authorisation"`
}

// Validate validates request shape. Permission checks happen transactionally.
func (v EnsureSpaceMemberRequest) Validate() error {
	if err := v.ContactRequest.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(v.RequestID) == "" {
		return validation.NewErrRequestIsMissingRequiredField("requestID")
	}
	if v.RequestID != strings.TrimSpace(v.RequestID) {
		return validation.NewErrBadRequestFieldValue("requestID", "must not have leading or trailing whitespace")
	}
	if len(v.RequestID) > 100 {
		return validation.NewErrBadRequestFieldValue("requestID", "must not exceed 100 characters")
	}
	if v.UserID != strings.TrimSpace(v.UserID) {
		return validation.NewErrBadRequestFieldValue("userID", "must not have leading or trailing whitespace")
	}
	switch v.Authorisation {
	case SpaceMembershipByManager:
		// A contact without an authenticated user is a valid member.
	case SpaceMembershipBySelfJoin:
		if v.UserID == "" {
			return validation.NewErrRequestIsMissingRequiredField("userID")
		}
		if v.Owner {
			return validation.NewErrBadRequestFieldValue("owner", "self-join cannot grant ownership")
		}
	default:
		return validation.NewErrBadRequestFieldValue("authorisation", "unknown value")
	}
	if v.Owner && v.UserID == "" {
		return validation.NewErrBadRequestFieldValue("owner", "ownership requires a userID")
	}
	return nil
}
