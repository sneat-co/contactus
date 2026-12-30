package facade4contactus

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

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
	"github.com/strongo/validation"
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
	profile, err := getContactProfile(ctx, request)
	return profile.ContactProfile, err
}

func GetWebContactProfile(ctx facade.ContextWithUser, request dto4contactus.ContactProfileRequest) (dto4contactus.WebContactProfile, error) {
	profile, err := getContactProfile(ctx, request)
	return profile.web(), err
}

func getContactProfile(ctx facade.ContextWithUser, request dto4contactus.ContactProfileRequest) (contactProfileSnapshot, error) {
	if err := request.Validate(); err != nil {
		return contactProfileSnapshot{}, err
	}
	var result contactProfileSnapshot
	err := readContactProfiles(ctx, request.SpaceID, func(ctx context.Context, tx dal.ReadSession, space dbo4spaceus.SpaceEntry) error {
		directory := dal4contactus.NewContactusSpaceEntry(space.ID)
		if err := tx.Get(ctx, directory.Record); err != nil {
			return err
		}
		brief := directory.Data.Contacts[request.ContactID]
		if !profileContactAvailable(brief) {
			return facade.ErrNotFound
		}
		contact, err := dal4contactus.GetContactByID(ctx, tx, space.ID, request.ContactID)
		if err != nil {
			return err
		}
		if !profileRecordAvailable(contact, brief) {
			return facade.ErrNotFound
		}
		result = contactProfile(space, contact)
		return nil
	})
	if err != nil {
		return contactProfileSnapshot{}, profileLookupError(err)
	}
	return result, nil
}

func SaveContactProfile(ctx facade.ContextWithUser, request dto4contactus.ContactProfileEdit) (dto4contactus.ContactProfile, error) {
	profile, err := saveContactProfile(ctx, dto4contactus.WebContactProfileEdit{
		ContactProfileRequest: request.ContactProfileRequest,
		ExpectedRevision:      request.ExpectedRevision,
		Changes:               dto4contactus.WebContactNameChanges{ContactNameChanges: request.Changes},
	}, nil)
	return profile.ContactProfile, err
}

func SaveWebContactProfile(ctx facade.ContextWithUser, request dto4contactus.WebContactProfileEdit) (dto4contactus.WebContactProfile, error) {
	profile, err := saveContactProfile(ctx, request, validateWebContactNames)
	return profile.web(), err
}

func saveContactProfile(
	ctx facade.ContextWithUser,
	request dto4contactus.WebContactProfileEdit,
	validateNames func(dto4contactus.WebContactNameChanges) error,
) (contactProfileSnapshot, error) {
	if err := request.Validate(); err != nil {
		return contactProfileSnapshot{}, err
	}
	var result contactProfileSnapshot
	err := dal4contactus.RunContactWorker(ctx, request.ContactRequest, func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams) error {
		if err := requireActiveProfileSpace(params.Space, ctx.User().GetUserID()); err != nil {
			return err
		}
		if err := params.GetRecords(ctx, tx); err != nil {
			return err
		}
		contact := params.Contact
		brief := params.SpaceModuleEntry.Data.Contacts[contact.ID]
		if !profileRecordAvailable(contact, brief) {
			return facade.ErrNotFound
		}
		if contact.Data.Version != *request.ExpectedRevision {
			return fmt.Errorf("%w: the contact changed. Reload it and review your changes again", facade.ErrConflict)
		}
		if validateNames != nil {
			if err := validateNames(request.Changes); err != nil {
				return err
			}
		}
		names := person.NameFields{}
		if contact.Data.Names != nil {
			names = *contact.Data.Names
		}
		applyProfileNameChanges(&names, request.Changes)
		if !profileHasOtherName(names) && names.FullName == "" && names.FirstName == "" &&
			names.LastName == "" && strings.TrimSpace(names.NickName) == "" {
			return validation.NewErrBadRequestFieldValue("names", "keep at least one name")
		}
		update := dto4contactus.UpdateContactRequest{
			ContactRequest: request.ContactRequest,
			Names:          &names,
		}
		// Validate the record with the reviewed names while keeping the original
		// names available so the update writer detects and stores whitespace repairs.
		validatedContact := *contact.Data
		validatedContact.Names = &names
		if err := validateContactBeforeUpdate(&validatedContact); err != nil {
			return err
		}
		if err := updateLoadedContact(ctx, tx, update, params); err != nil {
			return err
		}
		result = contactProfile(params.Space, contact)
		return nil
	})
	if err != nil {
		return contactProfileSnapshot{}, profileLookupError(err)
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

func profileLookupError(err error) error {
	if record.IsNotFound(err) {
		return facade.ErrNotFound
	}
	return err
}

func profileRecordAvailable(contact dal4contactus.ContactEntry, brief *briefs4contactus.ContactBrief) bool {
	return contact.Data.Status == dbmodels.StatusActive &&
		profileContactAvailable(&contact.Data.ContactBrief) &&
		profileContactAvailable(brief) &&
		slices.Equal(slices.Sorted(slices.Values(contact.Data.Roles)), slices.Sorted(slices.Values(brief.Roles)))
}

func profileHasOtherName(names person.NameFields) bool {
	return strings.TrimSpace(names.MiddleName) != "" ||
		strings.TrimSpace(names.UserName) != "" ||
		strings.TrimSpace(names.ScreenName) != ""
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
		title = profileFallbackTitle(brief)
	}
	return dto4contactus.ContactSummary{
		ID:      contactID,
		Title:   title,
		IsChild: slices.Contains(brief.Roles, const4contactus.SpaceMemberRoleChild),
	}
}

func profileFallbackTitle(brief *briefs4contactus.ContactBrief) string {
	if brief.Title != "" {
		return brief.Title
	}
	if brief.ShortTitle != "" {
		return brief.ShortTitle
	}
	return "Contact"
}

type contactProfileSnapshot struct {
	dto4contactus.ContactProfile
	names         person.NameFields
	fallbackTitle string
}

func (p contactProfileSnapshot) web() dto4contactus.WebContactProfile {
	names := p.names
	names.UserName = ""
	names.ScreenName = ""
	// The web displays the middle name as part of the composed name when
	// the user leaves Full name empty. Search and chat keep their title format.
	if names.MiddleName != "" {
		if names.LastName != "" {
			names.LastName = names.MiddleName + " " + names.LastName
		} else {
			names.LastName = names.MiddleName
		}
	}
	title := names.GetFullName()
	if title == "" {
		title = p.fallbackTitle
		if title == "" {
			title = "Contact"
		}
	}
	return dto4contactus.WebContactProfile{
		ID: p.ID, Title: title, SpaceID: p.SpaceID, SpaceTitle: p.SpaceTitle, Revision: p.Revision,
		FirstName: p.FirstName, MiddleName: p.names.MiddleName, LastName: p.LastName,
		Nickname: p.Nickname, FullName: p.FullName, FallbackTitle: p.fallbackTitle,
		HasRetainedName: strings.TrimSpace(p.names.UserName) != "" || strings.TrimSpace(p.names.ScreenName) != "",
	}
}

func contactProfile(space dbo4spaceus.SpaceEntry, contact dal4contactus.ContactEntry) contactProfileSnapshot {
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
		result.FullName = names.FullName
		result.HasOtherName = profileHasOtherName(*names)
		if result.HasOtherName && strings.TrimSpace(names.FullName) == "" {
			result.FallbackTitle = profileFallbackTitle(&contact.Data.ContactBrief)
		}
	}
	fallbackTitle := contact.Data.Title
	if fallbackTitle == "" {
		fallbackTitle = contact.Data.ShortTitle
	}
	snapshot := contactProfileSnapshot{ContactProfile: result, fallbackTitle: fallbackTitle}
	if contact.Data.Names != nil {
		snapshot.names = *contact.Data.Names
	}
	return snapshot
}

func validateWebContactNames(changes dto4contactus.WebContactNameChanges) error {
	const maxNameLength = 50 // Match the Angular names form's UTF-16 length limit.
	for _, field := range []struct {
		key   string
		value *string
	}{
		{"firstName", changes.FirstName},
		{"middleName", changes.MiddleName},
		{"lastName", changes.LastName},
		{"nickname", changes.Nickname},
		{"fullName", changes.FullName},
	} {
		if field.value == nil {
			continue
		}
		length := 0
		for _, char := range strings.TrimSpace(*field.value) {
			length += utf16.RuneLen(char)
			if length > maxNameLength {
				return validation.NewErrBadRequestFieldValue(field.key, "use 50 or fewer characters")
			}
		}
	}
	return nil
}

func applyProfileNameChanges(names *person.NameFields, changes dto4contactus.WebContactNameChanges) {
	if changes.FirstName != nil {
		names.FirstName = *changes.FirstName
	}
	if changes.LastName != nil {
		names.LastName = *changes.LastName
	}
	if changes.MiddleName != nil {
		names.MiddleName = *changes.MiddleName
	}
	if changes.FullName != nil {
		names.FullName = *changes.FullName
	}
	if changes.Nickname != nil {
		names.NickName = strings.TrimSpace(*changes.Nickname)
	}
	names.FirstName = strings.TrimSpace(names.FirstName)
	names.LastName = strings.TrimSpace(names.LastName)
	names.MiddleName = strings.TrimSpace(names.MiddleName)
	names.FullName = strings.TrimSpace(names.FullName)
}
