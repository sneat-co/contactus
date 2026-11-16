package facade4contactus

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// ContactUserResolver resolves the userID linked to a Contactus contact record, so that
// other extensions can authorize the user linked to a contact (via ContactBrief.UserID,
// set by Invitus ClaimPersonalInvite) instead of requiring a manually entered SpaceID.
//
// It is designed to satisfy calendarius' facade4calendarius.FinancialAgreementContactUserResolver
// port by structural typing (same method signature) -- calendarius must not import contactus,
// so there is no compile-time assertion against that interface here.
type ContactUserResolver struct{}

// ResolveContactUserID returns the userID linked to the contact identified by
// spaceID+contactID, or "" when it links nobody: the contact does not exist,
// has not been claimed, is not active, has no brief (removed from the
// space), holds "excluded" or "ex-member", or its binding is split between
// its two copies. The binding is read the way every gate of this package
// reads it (bindingOf, invariant 4 of user_binding.go), so an evicted user
// is never resolved (Carbon review minor 8, round 5). It reads the contact
// and the Space's contactus record in one batch.
func (ContactUserResolver) ResolveContactUserID(ctx context.Context, reader dal.ReadSession, spaceID coretypes.SpaceID, contactID string) (userID string, err error) {
	contact := dal4contactus.NewContactEntry(spaceID, contactID)
	module := dal4contactus.NewContactusSpaceEntry(spaceID)
	if err = reader.GetMulti(ctx, []record.Record{contact.Record, module.Record}); err != nil {
		return "", fmt.Errorf("failed to get contact %s in space %s: %w", contactID, spaceID, err)
	}
	if !contact.Record.Exists() || !module.Record.Exists() || contact.Data.Status != dbmodels.StatusActive ||
		!module.Data.HasContact(contactID) || holdsEndedMembershipRole(module.Data, contact) {
		return "", nil
	}
	if bound := bindingOf(module.Data, contact).userIDs(); len(bound) == 1 {
		return bound[0], nil
	}
	return "", nil
}
