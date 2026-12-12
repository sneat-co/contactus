package dto4contactus

import (
	"testing"

	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/strongo/validation"
)

func TestContactRequest_Validate(t *testing.T) {
	valid := ContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
		ContactID:    "contact1",
	}
	require.NoError(t, valid.Validate())

	t.Run("invalid_space_request", func(t *testing.T) {
		r := valid
		r.SpaceID = ""
		require.Error(t, r.Validate())
	})

	t.Run("empty_contact_id", func(t *testing.T) {
		r := valid
		r.ContactID = "  "
		require.Error(t, r.Validate())
	})
}

func TestContactsRequest_Validate(t *testing.T) {
	valid := ContactsRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
		ContactIDs:   []string{"c1", "c2"},
	}
	require.NoError(t, valid.Validate())

	t.Run("invalid_space_request", func(t *testing.T) {
		r := valid
		r.SpaceID = ""
		require.Error(t, r.Validate())
	})

	t.Run("empty_contact_ids", func(t *testing.T) {
		r := valid
		r.ContactIDs = nil
		require.Error(t, r.Validate())
	})

	t.Run("blank_contact_id_in_list", func(t *testing.T) {
		r := valid
		r.ContactIDs = []string{"c1", "   "}
		require.Error(t, r.Validate())
	})
}

func TestContactRequestWithOptionalMessage_Validate(t *testing.T) {
	valid := ContactRequestWithOptionalMessage{
		ContactRequest: ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
			ContactID:    "contact1",
		},
		Message: "hello",
	}
	require.NoError(t, valid.Validate())

	invalid := valid
	invalid.ContactID = ""
	require.Error(t, invalid.Validate())
}

func TestSetContactsStatusRequest_Validate(t *testing.T) {
	valid := SetContactsStatusRequest{
		ContactsRequest: ContactsRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
			ContactIDs:   []string{"c1"},
		},
		Status: "active",
	}
	require.NoError(t, valid.Validate())

	t.Run("invalid_contacts_request", func(t *testing.T) {
		r := valid
		r.ContactIDs = nil
		require.Error(t, r.Validate())
	})

	t.Run("empty_status", func(t *testing.T) {
		r := valid
		r.Status = "  "
		require.Error(t, r.Validate())
	})

	t.Run("known_statuses", func(t *testing.T) {
		for _, status := range []string{"active", "archived", "deleted"} {
			r := valid
			r.Status = status
			require.NoError(t, r.Validate(), status)
		}
	})

	t.Run("unknown_status_is_bad_request", func(t *testing.T) {
		// F14: refused at the request, as a client error, not later as a
		// record-validation failure.
		for _, status := range []string{"bogus", "Active", "draft"} {
			r := valid
			r.Status = status
			err := r.Validate()
			require.Error(t, err, status)
			require.True(t, validation.IsBadRequestError(err), "%s: %v", status, err)
		}
	})
}

func TestContactsDetails(t *testing.T) {
	t.Run("phone_contact_as_string", func(t *testing.T) {
		p := PhoneContact{PhoneNumber: 1234567890}
		assert.Equal(t, "+1234567890", p.PhoneNumberAsString())
	})

	t.Run("email_contact_set_email", func(t *testing.T) {
		ec := EmailContact{}
		// with mixed case
		res := ec.SetEmail("User@Example.com", true)
		assert.Equal(t, "user@example.com", res.EmailAddress)
		assert.Equal(t, "User@Example.com", res.EmailAddressOriginal)
		assert.True(t, res.EmailConfirmed)

		// with all lowercase
		res2 := ec.SetEmail("user@example.com", false)
		assert.Equal(t, "user@example.com", res2.EmailAddress)
		assert.Equal(t, "", res2.EmailAddressOriginal)
		assert.False(t, res2.EmailConfirmed)
	})

	t.Run("contact_details_full_name", func(t *testing.T) {
		// 1. Both first and last with username
		cd1 := ContactDetails{}
		cd1.FirstName = "John"
		cd1.LastName = "Doe"
		cd1.UserName = "jdoe"
		assert.Equal(t, "John Doe (@jdoe)", cd1.FullName())

		// same username as name (equal fold)
		cd1Same := ContactDetails{}
		cd1Same.FirstName = "John"
		cd1Same.LastName = "Doe"
		cd1Same.UserName = "john doe"
		assert.Equal(t, "John Doe", cd1Same.FullName())

		// 2. Only first name
		cd2 := ContactDetails{}
		cd2.FirstName = "John"
		cd2.UserName = "johny"
		assert.Equal(t, "John (@johny)", cd2.FullName())

		// 3. Only last name
		cd3 := ContactDetails{}
		cd3.LastName = "Smith"
		assert.Equal(t, "Smith", cd3.FullName())

		// 4. Only username
		cd4 := ContactDetails{}
		cd4.UserName = "superhero"
		assert.Equal(t, "superhero", cd4.FullName())

		// 5. Only nickname
		cd5 := ContactDetails{}
		cd5.NickName = "Spidey"
		assert.Equal(t, "Spidey", cd5.FullName())

		// 6. No name
		cd6 := ContactDetails{}
		assert.Equal(t, NoName, cd6.FullName())
	})
}
