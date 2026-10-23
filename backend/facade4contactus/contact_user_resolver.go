package facade4contactus

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ContactUserResolver resolves the userID linked to a Contactus contact record, so that
// other extensions can authorize the user linked to a contact (via ContactBrief.UserID,
// set by Invitus ClaimPersonalInvite) instead of requiring a manually entered SpaceID.
//
// It is designed to satisfy calendarius' facade4calendarius.FinancialAgreementContactUserResolver
// port by structural typing (same method signature) -- calendarius must not import contactus,
// so there is no compile-time assertion against that interface here.
type ContactUserResolver struct{}

// ResolveContactUserID returns the userID linked to the contact identified by spaceID+contactID,
// or "" if the contact does not exist or has not been claimed by a user yet (unclaimed contact).
func (ContactUserResolver) ResolveContactUserID(ctx context.Context, reader dal.ReadSession, spaceID coretypes.SpaceID, contactID string) (userID string, err error) {
	contact, err := dal4contactus.GetContactByID(ctx, reader, spaceID, contactID)
	if err != nil {
		if record.IsNotFound(err) {
			return "", nil
		}
		return "", fmt.Errorf("failed to get contact %s in space %s: %w", contactID, spaceID, err)
	}
	if !contact.Record.Exists() {
		return "", nil
	}
	return contact.Data.UserID, nil
}
