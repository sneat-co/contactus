package dto4contactus

import (
	"testing"

	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/stretchr/testify/require"
)

func TestContactProfileEditValidation(t *testing.T) {
	revision := 0
	empty := ""
	ref := ContactProfileRequest{ContactRequest: ContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: "space1"},
		ContactID:    "contact1",
	}}
	valid := ContactProfileEdit{
		ContactProfileRequest: ref,
		ExpectedRevision:      &revision,
		Changes:               ContactNameChanges{LastName: &empty},
	}
	require.NoError(t, valid.Validate())
	malformed := valid
	malformed.ContactID = "with/slash"
	require.Error(t, malformed.Validate())
	malformed = valid
	malformed.ExpectedRevision = nil
	require.Error(t, malformed.Validate())
	malformed = valid
	malformed.Changes = ContactNameChanges{}
	require.Error(t, malformed.Validate())
	ref.SpaceID = ""
	require.Error(t, ref.Validate())
}

func TestWebContactProfileEditAcceptsExplicitClears(t *testing.T) {
	revision := 3
	empty := ""
	edits := []WebContactNameChanges{
		{FullName: &empty},
		{MiddleName: &empty},
	}
	req := WebContactProfileEdit{
		ContactProfileRequest: ContactProfileRequest{ContactRequest: ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: "space1"},
			ContactID:    "contact1",
		}},
		ExpectedRevision: &revision,
	}
	require.Error(t, req.Validate())
	for _, changes := range edits {
		req.Changes = changes
		require.NoError(t, req.Validate())
	}
}
