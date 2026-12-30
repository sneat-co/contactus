package facade4contactus

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/checks4contactus"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	core "github.com/sneat-co/sneat-go-core"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// ListSpaceMemberSuggestions projects the keyed Contactus directory and the
// supplied Space snapshot into picker suggestions, including unlinked people.
// The caller must authorize directory access and read space in tx. A directory
// brief can be stale. Review and save must recheck the selected IDs.
func ListSpaceMemberSuggestions(ctx context.Context, tx dal.ReadTransaction, space dbo4spaceus.SpaceEntry) ([]dto4contactus.ActiveSpaceMemberContact, error) {
	members, err := readSpaceMemberDirectory(ctx, tx, space)
	if err != nil {
		return nil, err
	}
	return spaceMemberSuggestions(members), nil
}

// ReviewSpaceMemberSuggestions rereads the directory once and checks only the
// selected IDs that it contains. The caller must authorize directory access and
// read space in tx. Unavailable selections are returned in input order and
// omitted from the suggestions so the caller can ask for a correction. Saving
// requires another check within the write transaction.
func ReviewSpaceMemberSuggestions(ctx context.Context, tx dal.ReadTransaction, space dbo4spaceus.SpaceEntry, selectedIDs []string) (suggestions []dto4contactus.ActiveSpaceMemberContact, unavailableIDs []string, err error) {
	if err := validateDistinctMemberContactIDs(selectedIDs); err != nil {
		return nil, nil, err
	}
	members, err := readSpaceMemberDirectory(ctx, tx, space)
	if err != nil {
		return nil, nil, err
	}
	unavailable, err := unavailableSpaceMemberContactIDs(ctx, tx, space.ID, members, selectedIDs)
	if err != nil {
		return nil, nil, err
	}
	for _, id := range unavailable {
		delete(members, id)
	}
	return spaceMemberSuggestions(members), unavailable, nil
}

func spaceMemberSuggestions(members map[string]*briefs4contactus.ContactBrief) []dto4contactus.ActiveSpaceMemberContact {
	out := make([]dto4contactus.ActiveSpaceMemberContact, 0, len(members))
	for id, brief := range members {
		out = append(out, dto4contactus.ActiveSpaceMemberContact{
			ContactID:   id,
			DisplayName: contactSummary(id, brief).Title,
		})
	}
	slices.SortFunc(out, func(a, b dto4contactus.ActiveSpaceMemberContact) int {
		if c := strings.Compare(strings.ToLower(a.DisplayName), strings.ToLower(b.DisplayName)); c != 0 {
			return c
		}
		return strings.Compare(a.ContactID, b.ContactID)
	})
	return out
}

var errInvalidMemberContacts = fmt.Errorf("%w: select distinct active Space member contacts", facade.ErrBadRequest)

// ValidateActiveSpaceMemberContacts checks each selected contact against the
// current directory, contact record, and any linked account. Call this in the
// already authorized transaction that read space, before writing selections.
func ValidateActiveSpaceMemberContacts(ctx context.Context, tx dal.ReadTransaction, space dbo4spaceus.SpaceEntry, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if err := validateDistinctMemberContactIDs(ids); err != nil {
		return err
	}
	members, err := readSpaceMemberDirectory(ctx, tx, space)
	if err != nil {
		return err
	}
	unavailable, err := unavailableSpaceMemberContactIDs(ctx, tx, space.ID, members, ids)
	if err != nil {
		return err
	}
	if len(unavailable) > 0 {
		return errInvalidMemberContacts
	}
	return nil
}

func validateDistinctMemberContactIDs(ids []string) error {
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !core.IsAlphanumericOrUnderscore(id) || seen[id] {
			return errInvalidMemberContacts
		}
		seen[id] = true
	}
	return nil
}

func unavailableSpaceMemberContactIDs(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, members map[string]*briefs4contactus.ContactBrief, ids []string) ([]string, error) {
	contacts := make(map[string]dal4contactus.ContactEntry, len(ids))
	users := make(map[string]dbo4userus.UserEntry)
	records := make([]record.Record, 0, 2*len(ids))
	for _, id := range ids {
		brief := members[id]
		if brief == nil {
			continue
		}
		contact := dal4contactus.NewContactEntry(spaceID, id)
		contacts[id] = contact
		records = append(records, contact.Record)
		if brief.UserID != "" {
			user := dbo4userus.NewUserEntry(brief.UserID)
			users[id] = user
			records = append(records, user.Record)
		}
	}
	if len(records) == 0 {
		return slices.Clone(ids), nil
	}
	if err := tx.GetMulti(ctx, records); err != nil {
		if record.IsNotFound(err) {
			// A batch-level failure leaves every selection unverified.
			return slices.Clone(ids), nil
		}
		return nil, fmt.Errorf("read selected Space member contacts: %w", err)
	}
	for _, entry := range records {
		if err := entry.Error(); err != nil {
			return nil, fmt.Errorf("decode selected Space member contacts: %w", err)
		}
	}
	var unavailable []string
	for _, id := range ids {
		contact, found := contacts[id]
		brief := members[id]
		if !found || !contact.Record.Exists() || contact.Data.UserID != brief.UserID || !profileRecordAvailable(contact, brief) {
			unavailable = append(unavailable, id)
			continue
		}
		if user, linked := users[id]; linked && !hasCurrentSpaceMemberContact(user, spaceID, id) {
			unavailable = append(unavailable, id)
		}
	}
	return unavailable, nil
}

func readSpaceMemberDirectory(ctx context.Context, tx dal.ReadTransaction, space dbo4spaceus.SpaceEntry) (map[string]*briefs4contactus.ContactBrief, error) {
	if tx == nil || space.Data == nil || space.Data.Status != dbmodels.StatusActive || coretypes.ValidateSpaceID(space.ID) != nil ||
		space.Record == nil || !space.Record.Key().Equal(dbo4spaceus.NewSpaceKey(space.ID)) || space.Record.Error() != nil || !space.Record.Exists() {
		return nil, facade.ErrForbidden
	}
	directory := dal4contactus.NewContactusSpaceEntry(space.ID)
	err := tx.Get(ctx, directory.Record)
	if err == nil {
		err = directory.Record.Error()
	}
	if err != nil {
		if record.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read Space member contact directory: %w", err)
	}
	if !directory.Record.Exists() {
		return nil, nil
	}
	linked := make(map[string]int, len(space.Data.UserIDs))
	for _, userID := range space.Data.UserIDs {
		linked[userID] = 0
	}
	members := make(map[string]*briefs4contactus.ContactBrief)
	for id, brief := range directory.Data.Contacts {
		if !profileContactAvailable(brief) || !brief.IsSpaceMember() || !core.IsAlphanumericOrUnderscore(id) {
			continue
		}
		if userID := brief.UserID; userID != "" {
			count, current := linked[userID]
			if !current || !core.IsAlphanumericOrUnderscore(userID) {
				continue
			}
			linked[userID] = count + 1
		}
		members[id] = brief
	}
	for id, brief := range members {
		if brief.UserID != "" && linked[brief.UserID] != 1 {
			delete(members, id)
		}
	}
	return members, nil
}

func hasCurrentSpaceMemberContact(user dbo4userus.UserEntry, spaceID coretypes.SpaceID, contactID string) bool {
	if !user.Record.Exists() || user.Data.Status != dbmodels.StatusActive || user.Data.MergedIntoUserID != "" ||
		!slices.Contains(user.Data.SpaceIDs, string(spaceID)) {
		return false
	}
	brief := user.Data.GetUserSpaceInfoByID(spaceID)
	// Older user profiles may omit the mirrored status.
	return brief != nil && brief.UserContactID == contactID && (brief.Status == "" || brief.Status == dbmodels.StatusActive) &&
		checks4contactus.IsSpaceMember(brief.Roles) &&
		!brief.HasRole(const4contactus.SpaceMemberRoleExcluded) && !brief.HasRole(const4contactus.SpaceMemberRoleExMember)
}
