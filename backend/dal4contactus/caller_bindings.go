package dal4contactus

import (
	"context"
	"fmt"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// ValidateCallerBindings reads every contact that could supply this user's
// authority in the same transaction as the mutation. A brief alone cannot
// prove ownership: old data may bind its document to a different user.
// Missing, inactive and contradictory sources fail closed; no repair is made.
func ValidateCallerBindings(ctx context.Context, tx dal.ReadSession, spaceID coretypes.SpaceID, module *dbo4contactus.ContactusSpaceDbo, userID string) error {
	if userID == "" {
		return nil
	}
	var ids []string
	for id, brief := range module.Contacts {
		if brief != nil && brief.UserID == userID {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		contact := NewContactEntry(spaceID, id)
		if err := tx.Get(ctx, contact.Record); err != nil {
			if record.IsNotFound(err) {
				return fmt.Errorf("%w: caller contact is unavailable", facade.ErrForbidden)
			}
			return err
		}
		if !contact.Record.Exists() || contact.Data.Status != dbmodels.StatusActive || (contact.Data.UserID != "" && contact.Data.UserID != userID) {
			return fmt.Errorf("%w: caller contact binding is not authoritative", facade.ErrForbidden)
		}
	}
	return nil
}
