package facade4contactus

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

const RelatedAsChild = "child"
const RelatedAsParent = "parent"

// GetRelatedContacts returns the contacts related to contacts as relatedAs,
// transitively up to maxDeepness levels (unbounded when negative), each once
// and never one of the given contacts.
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
	visited := make(map[string]bool, len(contacts))
	for _, contact := range contacts {
		visited[contact.ID] = true
	}
	return getRelatedContacts(ctx, tx, spaceID, relatedAs, deepness, maxDeepness, contacts, visited)
}

// getRelatedContacts carries one visited set through the traversal, so
// siblings are all kept, a shared descendant is read once, and a cycle ends.
func getRelatedContacts(
	ctx context.Context,
	tx dal.ReadTransaction,
	spaceID coretypes.SpaceID, relatedAs string,
	deepness, maxDeepness int,
	contacts []dal4contactus.ContactEntry,
	visited map[string]bool,
) (
	related []dal4contactus.ContactEntry,
	err error,
) {
	var directlyRelated []dal4contactus.ContactEntry
	for _, contact := range contacts {
		for relatedContactID, relatedContact := range contact.Data.Contacts {
			if relatedContact.RelatedAs == relatedAs {
				itemID := dbmodels.SpaceItemID(relatedContactID).ItemID()
				if !visited[itemID] {
					visited[itemID] = true
					directlyRelated = append(directlyRelated, dal4contactus.NewContactEntry(spaceID, itemID))
				}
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
			indirectlyRelated, err := getRelatedContacts(ctx, tx, spaceID, relatedAs, deepness+1, maxDeepness, directlyRelated, visited)
			if err != nil {
				return nil, fmt.Errorf("failed to get indirectly related contacts: %w", err)
			}
			related = append(related, indirectlyRelated...)
		}
		related = append(related, directlyRelated...)
	}
	return
}
