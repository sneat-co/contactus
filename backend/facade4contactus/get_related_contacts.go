package facade4contactus

import (
	"context"
	"fmt"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

const RelatedAsChild = "child"
const RelatedAsParent = "parent"

func GetRelatedContacts(
	ctx context.Context,
	tx dal.ReadTransaction,
	spaceID coretypes.SpaceID, relatedAs string,
	deepness, maxDeepness int,
	contacts []dal4contactus.ContactEntry,
) (
	related []dal4contactus.ContactEntry,
	err error,
) {
	switch relatedAs {
	case RelatedAsChild, RelatedAsParent: // OK
	default:
		return nil, fmt.Errorf("unknown relatedAs: [%s]", relatedAs)
	}
	// Related contacts are keyed "<spaceID>_<contactID>"
	// (briefs4contactus.WithMultiSpaceContacts, dbmodels.NewSpaceItemID), and a
	// contact may relate to contacts of OTHER spaces. Only this space's keys are
	// followed: the prefix is matched exactly rather than split on the first
	// separator, so a key of another space is never read as a contact of this
	// one, and a contact ID containing the separator stays whole.
	spaceKeyPrefix := string(spaceID) + dbmodels.SpaceItemIDSeparator
	var directlyRelated []dal4contactus.ContactEntry
	for _, contact := range contacts {
		for relatedContactID, relatedContact := range contact.Data.Contacts {
			if relatedContact.RelatedAs != relatedAs {
				continue
			}
			itemID, ofThisSpace := strings.CutPrefix(relatedContactID, spaceKeyPrefix)
			if !ofThisSpace || itemID == "" {
				continue
			}
			if _, found := dal4contactus.FindContactEntryByContactID(directlyRelated, itemID); !found {
				directlyRelated = append(directlyRelated, dal4contactus.NewContactEntry(spaceID, itemID))
			}
		}
	}

	if len(directlyRelated) > 0 {
		records := make([]record.Record, len(directlyRelated))
		for i, c := range directlyRelated {
			records[i] = c.Record
		}
		if err := tx.GetMulti(ctx, records); err != nil {
			return nil, fmt.Errorf("failed to get contacts related as %v: %w", relatedAs, err)
		}
		if maxDeepness < 0 || deepness < maxDeepness {
			indirectlyRelated, err := GetRelatedContacts(ctx, tx, spaceID, relatedAs, deepness+1, maxDeepness, directlyRelated)
			if err != nil {
				return nil, fmt.Errorf("failed to get indirectly related contacts: %w", err)
			}
			related = append(related, indirectlyRelated...)
		}
		related = append(related, directlyRelated...)
	}
	return
}
