package botservice4contactus

import (
	"context"
	"testing"

	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/stretchr/testify/require"
)

func TestContactEditorUsesAuthenticatedFacade(t *testing.T) {
	editor := ContactEditor{}
	ctx, _ := newTestContext(t)
	space := dto4spaceus.SpaceRequest{SpaceID: testSpaceID}
	search := dto4contactus.ContactSearchRequest{SpaceRequest: space}
	list, err := editor.SearchContacts(ctx, search)
	require.NoError(t, err)
	require.Len(t, list.Contacts, 1)
	ref := dto4contactus.ContactProfileRequest{ContactRequest: dto4contactus.ContactRequest{
		SpaceRequest: space,
		ContactID:    list.Contacts[0].ID,
	}}
	profile, err := editor.GetContact(ctx, ref)
	require.NoError(t, err)
	first := "Edited"
	edit := dto4contactus.ContactProfileEdit{
		ContactProfileRequest: ref,
		ExpectedRevision:      &profile.Revision,
		Changes:               dto4contactus.ContactNameChanges{FirstName: &first},
	}
	updated, err := editor.SaveContact(ctx, edit)
	require.NoError(t, err)
	require.Equal(t, first, updated.FirstName)

	noUser := context.Background()
	_, err = editor.SearchContacts(noUser, search)
	require.Error(t, err)
	_, err = editor.GetContact(noUser, ref)
	require.Error(t, err)
	_, err = editor.SaveContact(noUser, edit)
	require.Error(t, err)
}
