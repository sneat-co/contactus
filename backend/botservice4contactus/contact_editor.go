package botservice4contactus

import (
	"context"

	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/contactus/backend/facade4contactus"
)

// ContactEditor exposes only the profile operations needed by a contact card.
// Its caller supplies the current authenticated Sneat user context.
type ContactEditor struct{}

func (ContactEditor) SearchContacts(ctx context.Context, request dto4contactus.ContactSearchRequest) (dto4contactus.ContactSearchResult, error) {
	userCtx, err := contextWithUser(ctx)
	if err != nil {
		return dto4contactus.ContactSearchResult{}, err
	}
	return facade4contactus.SearchContacts(userCtx, request)
}

func (ContactEditor) GetContact(ctx context.Context, request dto4contactus.ContactProfileRequest) (dto4contactus.ContactProfile, error) {
	userCtx, err := contextWithUser(ctx)
	if err != nil {
		return dto4contactus.ContactProfile{}, err
	}
	return facade4contactus.GetContactProfile(userCtx, request)
}

func (ContactEditor) SaveContact(ctx context.Context, request dto4contactus.ContactProfileEdit) (dto4contactus.ContactProfile, error) {
	userCtx, err := contextWithUser(ctx)
	if err != nil {
		return dto4contactus.ContactProfile{}, err
	}
	return facade4contactus.SaveContactProfile(userCtx, request)
}
