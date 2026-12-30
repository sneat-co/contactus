package facade4contactus

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	core "github.com/sneat-co/sneat-go-core"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/strongoapp/person"
)

const contactSearchLimit = 30

func SearchContacts(ctx facade.ContextWithUser, request dto4contactus.ContactSearchRequest) (dto4contactus.ContactSearchResult, error) {
	if err := request.Validate(); err != nil {
		return dto4contactus.ContactSearchResult{}, err
	}
	q := strings.ToLower(strings.TrimSpace(request.Query))
	var result dto4contactus.ContactSearchResult
	err := readContactProfiles(ctx, request.SpaceID, func(ctx context.Context, tx dal.ReadSession, space dbo4spaceus.SpaceEntry) error {
		directory := dal4contactus.NewContactusSpaceEntry(space.ID)
		if err := tx.Get(ctx, directory.Record); err != nil && !record.IsNotFound(err) {
			return err
		}
		contacts := make([]dto4contactus.ContactSummary, 0)
		for id, brief := range directory.Data.Contacts {
			if !profileContactAvailable(brief) || !core.IsAlphanumericOrUnderscore(id) {
				continue
			}
			summary := contactSummary(id, brief)
			if strings.Contains(strings.ToLower(summary.Title), q) {
				contacts = append(contacts, summary)
			}
		}
		slices.SortFunc(contacts, func(a, b dto4contactus.ContactSummary) int {
			if c := strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)); c != 0 {
				return c
			}
			return strings.Compare(a.ID, b.ID)
		})
		result = dto4contactus.ContactSearchResult{
			SpaceID:    space.ID,
			SpaceTitle: space.Data.Title,
			Contacts:   contacts[:min(len(contacts), contactSearchLimit)],
			Truncated:  len(contacts) > contactSearchLimit,
		}
		return nil
	})
	if err != nil {
		return dto4contactus.ContactSearchResult{}, err
	}
	return result, nil
}

func GetContactProfile(ctx facade.ContextWithUser, request dto4contactus.ContactProfileRequest) (dto4contactus.ContactProfile, error) {
	if err := request.Validate(); err != nil {
		return dto4contactus.ContactProfile{}, err
	}
	var result dto4contactus.ContactProfile
	err := readContactProfiles(ctx, request.SpaceID, func(ctx context.Context, tx dal.ReadSession, space dbo4spaceus.SpaceEntry) error {
		contact, err := dal4contactus.GetContactByID(ctx, tx, space.ID, request.ContactID)
		if err != nil {
			return err
		}
		if contact.Data.Status != dbmodels.StatusActive || !profileContactAvailable(&contact.Data.ContactBrief) {
			return facade.ErrNotFound
		}
		result = contactProfile(space, contact)
		return nil
	})
	if err != nil {
		return dto4contactus.ContactProfile{}, err
	}
	return result, nil
}

func SaveContactProfile(ctx facade.ContextWithUser, request dto4contactus.ContactProfileEdit) (dto4contactus.ContactProfile, error) {
	if err := request.Validate(); err != nil {
		return dto4contactus.ContactProfile{}, err
	}
	var result dto4contactus.ContactProfile
	err := dal4contactus.RunContactWorker(ctx, request.ContactRequest, func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams) error {
		if err := requireActiveProfileSpace(params.Space, ctx.User().GetUserID()); err != nil {
			return err
		}
		if err := params.GetRecords(ctx, tx); err != nil {
			return err
		}
		contact := params.Contact
		brief := params.SpaceModuleEntry.Data.Contacts[contact.ID]
		if contact.Data.Status != dbmodels.StatusActive || !profileContactAvailable(&contact.Data.ContactBrief) || !profileContactAvailable(brief) {
			return facade.ErrNotFound
		}
		if contact.Data.Version != *request.ExpectedRevision {
			return fmt.Errorf("%w: the contact changed. Reload it and review your changes again", facade.ErrConflict)
		}
		names := person.NameFields{}
		if contact.Data.Names != nil {
			names = *contact.Data.Names
		}
		applyProfileNameChanges(&names, request.Changes)
		update := dto4contactus.UpdateContactRequest{
			ContactRequest: request.ContactRequest,
			Names:          &names,
		}
		if err := update.Validate(); err != nil {
			return err
		}
		if err := updateLoadedContact(ctx, tx, update, params); err != nil {
			return err
		}
		result = contactProfile(params.Space, contact)
		return nil
	})
	if err != nil {
		return dto4contactus.ContactProfile{}, err
	}
	return result, nil
}

func readContactProfiles(ctx facade.ContextWithUser, spaceID coretypes.SpaceID, read func(context.Context, dal.ReadSession, dbo4spaceus.SpaceEntry) error) error {
	db, err := facade.GetSneatDB(ctx)
	if err != nil {
		return err
	}
	return db.RunReadonlyTransaction(ctx, func(ctxTx context.Context, tx dal.ReadTransaction) error {
		space := dbo4spaceus.NewSpaceEntry(spaceID)
		if err := tx.Get(ctxTx, space.Record); err != nil {
			return err
		}
		if err := requireActiveProfileSpace(space, ctx.User().GetUserID()); err != nil {
			return err
		}
		return read(ctxTx, tx, space)
	})
}

func requireActiveProfileSpace(space dbo4spaceus.SpaceEntry, userID string) error {
	if space.Data.Status != dbmodels.StatusActive || userID == "" || !space.Data.HasUser(userID) {
		return facade.ErrForbidden
	}
	return nil
}

func profileContactAvailable(brief *briefs4contactus.ContactBrief) bool {
	return brief != nil && brief.Type == briefs4contactus.ContactTypePerson &&
		!slices.Contains(brief.Roles, const4contactus.SpaceMemberRoleExcluded) &&
		!slices.Contains(brief.Roles, const4contactus.SpaceMemberRoleExMember)
}

func contactSummary(contactID string, brief *briefs4contactus.ContactBrief) dto4contactus.ContactSummary {
	var title string
	if brief.Names != nil {
		names := *brief.Names
		names.UserName = ""
		names.ScreenName = ""
		title = names.GetFullName()
	}
	if title == "" {
		title = brief.Title
	}
	if title == "" {
		title = brief.ShortTitle
	}
	if title == "" {
		title = "Contact"
	}
	return dto4contactus.ContactSummary{
		ID:      contactID,
		Title:   title,
		IsChild: slices.Contains(brief.Roles, const4contactus.SpaceMemberRoleChild),
	}
}

func contactProfile(space dbo4spaceus.SpaceEntry, contact dal4contactus.ContactEntry) dto4contactus.ContactProfile {
	result := dto4contactus.ContactProfile{
		ContactSummary: contactSummary(contact.ID, &contact.Data.ContactBrief),
		SpaceID:        space.ID,
		SpaceTitle:     space.Data.Title,
		Revision:       contact.Data.Version,
	}
	if names := contact.Data.Names; names != nil {
		result.FirstName = names.FirstName
		result.LastName = names.LastName
		result.Nickname = names.NickName
	}
	return result
}

func applyProfileNameChanges(names *person.NameFields, changes dto4contactus.ContactNameChanges) {
	// Editing first or last name supersedes the older full-name override.
	if changes.FirstName != nil && strings.TrimSpace(*changes.FirstName) != names.FirstName {
		names.FirstName = strings.TrimSpace(*changes.FirstName)
		names.FullName = ""
	}
	if changes.LastName != nil && strings.TrimSpace(*changes.LastName) != names.LastName {
		names.LastName = strings.TrimSpace(*changes.LastName)
		names.FullName = ""
	}
	if changes.Nickname != nil {
		names.NickName = strings.TrimSpace(*changes.Nickname)
	}
}
