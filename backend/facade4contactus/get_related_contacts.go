package facade4contactus

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"github.com/dal-go/record"
	core "github.com/sneat-co/sneat-go-core"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

const RelatedAsChild = "child"
const RelatedAsParent = "parent"

// GetRelatedContacts returns the contacts related to contacts as relatedAs
// ("child": descendants, "parent": ancestors) down to maxDeepness levels (-1:
// no limit), each once and never one of contacts themselves.
//
// A related contact is returned only when its document exists and it links
// back (linksBack): a key "<spaceID>_<contactID>" is ambiguous when either ID
// holds "_", so the link from the parent alone may name an unrelated contact.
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
	// Related contacts are keyed "<spaceID>_<contactID>"
	// (briefs4contactus.WithMultiSpaceContacts, dbmodels.NewSpaceItemID), and a
	// contact may relate to contacts of OTHER spaces. Only this space's keys are
	// followed: the prefix is matched exactly rather than split on the first
	// separator, so a key of another space is never read as a contact of this
	// one, and a contact ID containing the separator stays whole. A suffix that
	// is no valid contact ID is skipped (NewContactKey would panic on it).
	spaceKeyPrefix := string(spaceID) + dbmodels.SpaceItemIDSeparator
	var candidates []dal4contactus.ContactEntry
	linkedFrom := make(map[string][]dal4contactus.ContactEntry)
	for _, contact := range contacts {
		for relatedContactID, relatedContact := range contact.Data.Contacts {
			if relatedContact.RelatedAs != relatedAs {
				continue
			}
			itemID, ofThisSpace := strings.CutPrefix(relatedContactID, spaceKeyPrefix)
			if !ofThisSpace || !core.IsAlphanumericOrUnderscore(itemID) || visited[itemID] {
				continue
			}
			if _, found := dal4contactus.FindContactEntryByContactID(candidates, itemID); !found {
				candidates = append(candidates, dal4contactus.NewContactEntry(spaceID, itemID))
			}
			linkedFrom[itemID] = append(linkedFrom[itemID], contact)
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	records := make([]record.Record, len(candidates))
	for i, c := range candidates {
		records[i] = c.Record
	}
	if err := tx.GetMulti(ctx, records); err != nil {
		return nil, fmt.Errorf("failed to get contacts related as %v: %w", relatedAs, err)
	}
	var directlyRelated []dal4contactus.ContactEntry
	for _, candidate := range candidates {
		if candidate.Record.Exists() && slices.ContainsFunc(linkedFrom[candidate.ID], func(from dal4contactus.ContactEntry) bool {
			return linksBack(spaceKeyPrefix, relatedAs, from, candidate)
		}) {
			visited[candidate.ID] = true
			directlyRelated = append(directlyRelated, candidate)
		}
	}
	if len(directlyRelated) > 0 && (maxDeepness < 0 || deepness < maxDeepness) {
		indirectlyRelated, err := getRelatedContacts(ctx, tx, spaceID, relatedAs, deepness+1, maxDeepness, directlyRelated, visited)
		if err != nil {
			return nil, fmt.Errorf("failed to get indirectly related contacts: %w", err)
		}
		related = append(related, indirectlyRelated...)
	}
	return append(related, directlyRelated...), nil
}

// linksBack reports whether contact, which from relates to as relatedAs,
// confirms the relation itself: a child by its parentID or its own "parent"
// link to from, a parent by from's parentID or its own "child" link to from.
func linksBack(spaceKeyPrefix, relatedAs string, from, contact dal4contactus.ContactEntry) bool {
	back := contact.Data.Contacts[spaceKeyPrefix+from.ID]
	if relatedAs == RelatedAsChild {
		return contact.Data.ParentID == from.ID || (back != nil && back.RelatedAs == RelatedAsParent)
	}
	return from.Data.ParentID == contact.ID || (back != nil && back.RelatedAs == RelatedAsChild)
}
