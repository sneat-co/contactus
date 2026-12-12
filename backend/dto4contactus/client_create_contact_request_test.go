package dto4contactus

import (
	"encoding/json"
	"testing"

	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/validation"
)

func validClientPersonRequest() ClientCreateContactRequest {
	return ClientCreateContactRequest{CreateContactRequest: CreateContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
		Status:       "active",
		Type:         briefs4contactus.ContactTypePerson,
		Person: &CreatePersonRequest{
			ContactBase: briefs4contactus.ContactBase{
				Status: dbmodels.StatusActive,
				ContactBrief: briefs4contactus.ContactBrief{
					Type:     briefs4contactus.ContactTypePerson,
					Gender:   dbmodels.GenderFemale,
					AgeGroup: dbmodels.AgeGroupAdult,
					Names:    &person.NameFields{FirstName: "Alice"},
				},
			},
		},
	}}
}

// Finding F9: a client may not bind a user to a contact it creates.
func TestClientCreateContactRequest_Validate(t *testing.T) {
	t.Run("valid_person_without_user", func(t *testing.T) {
		require.NoError(t, validClientPersonRequest().Validate())
	})
	t.Run("valid_company", func(t *testing.T) {
		r := ClientCreateContactRequest{CreateContactRequest: CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
			Status:       "active",
			Type:         briefs4contactus.ContactTypeCompany,
			Company:      &CreateCompanyRequest{Title: "Company", CountryID: "US"},
		}}
		require.NoError(t, r.Validate())
	})
	t.Run("person_user_refused_as_bad_request", func(t *testing.T) {
		r := validClientPersonRequest()
		r.Person.UserID = "u2"
		err := r.Validate()
		require.Error(t, err)
		require.True(t, validation.IsBadRequestError(err), "%v", err)
		// The internal request type still accepts it: internal callers bind.
		require.NoError(t, r.CreateContactRequest.Validate())
	})
	t.Run("embedded_request_errors_first", func(t *testing.T) {
		r := validClientPersonRequest()
		r.Status = ""
		require.Error(t, r.Validate())
	})
	t.Run("json_body_is_the_create_contact_shape", func(t *testing.T) {
		body := `{"spaceID":"space1","status":"active","type":"person","person":{"type":"person","status":"active","gender":"female","ageGroup":"adult","names":{"firstName":"Alice"},"userID":"u2"}}`
		var r ClientCreateContactRequest
		require.NoError(t, json.Unmarshal([]byte(body), &r))
		require.Equal(t, coretypes.SpaceID("space1"), r.SpaceID)
		require.Equal(t, "u2", r.Person.UserID)
		require.True(t, validation.IsBadRequestError(r.Validate()))
	})
}

func TestRefuseClientUserBinding(t *testing.T) {
	require.NoError(t, RefuseClientUserBinding("userID", ""))
	err := RefuseClientUserBinding("userID", "u1")
	require.True(t, validation.IsBadRequestError(err), "%v", err)
	require.Contains(t, err.Error(), "userID")
}
