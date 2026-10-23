package dto4contactus

import (
	"testing"

	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/with"
)

func TestCommChannelRequest_Validate(t *testing.T) {
	valid := CommChannelRequest{
		ContactRequest: ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
			ContactID:    "c1",
		},
		ChannelType: with.CommChannelTypeEmail,
		ChannelID:   "test@example.com",
	}
	require.NoError(t, valid.Validate())

	t.Run("phone_channel", func(t *testing.T) {
		r := valid
		r.ChannelType = with.CommChannelTypePhone
		r.ChannelID = "+123456789"
		require.NoError(t, r.Validate())
	})

	t.Run("invalid_contact_request", func(t *testing.T) {
		r := valid
		r.ContactID = ""
		require.Error(t, r.Validate())
	})

	t.Run("empty_channel_type", func(t *testing.T) {
		r := valid
		r.ChannelType = ""
		require.Error(t, r.Validate())
	})

	t.Run("unknown_channel_type", func(t *testing.T) {
		r := valid
		r.ChannelType = "unknown"
		require.Error(t, r.Validate())
	})

	t.Run("empty_channel_id", func(t *testing.T) {
		r := valid
		r.ChannelID = "   "
		require.Error(t, r.Validate())
	})

	t.Run("whitespace_channel_id", func(t *testing.T) {
		r := valid
		r.ChannelID = " test@example.com "
		require.Error(t, r.Validate())
	})
}

func TestAddCommChannelRequest_Validate(t *testing.T) {
	valid := AddCommChannelRequest{
		CommChannelRequest: CommChannelRequest{
			ContactRequest: ContactRequest{
				SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
				ContactID:    "c1",
			},
			ChannelType: with.CommChannelTypeEmail,
			ChannelID:   "test@example.com",
		},
		Type: "personal",
		Note: "My note",
	}
	require.NoError(t, valid.Validate())

	t.Run("invalid_comm_channel_request", func(t *testing.T) {
		r := valid
		r.ChannelID = ""
		require.Error(t, r.Validate())
	})

	t.Run("work_type", func(t *testing.T) {
		r := valid
		r.Type = "work"
		require.NoError(t, r.Validate())
	})

	t.Run("empty_type", func(t *testing.T) {
		r := valid
		r.Type = ""
		require.Error(t, r.Validate())
	})

	t.Run("unknown_type", func(t *testing.T) {
		r := valid
		r.Type = "other"
		require.Error(t, r.Validate())
	})

	t.Run("empty_note_clears_note", func(t *testing.T) {
		r := valid
		r.Note = "   "
		require.NoError(t, r.Validate())
		require.Equal(t, "", r.Note)
	})

	t.Run("whitespace_note", func(t *testing.T) {
		r := valid
		r.Note = " note "
		require.Error(t, r.Validate())
	})
}

func TestUpdateCommChannelRequest_Validate(t *testing.T) {
	valid := UpdateCommChannelRequest{}
	require.NoError(t, valid.Validate())

	t.Run("valid_types", func(t *testing.T) {
		for _, typ := range []string{"personal", "work", ""} {
			r := UpdateCommChannelRequest{Type: &typ}
			require.NoError(t, r.Validate())
		}
	})

	t.Run("unknown_type", func(t *testing.T) {
		typ := "other"
		r := UpdateCommChannelRequest{Type: &typ}
		require.Error(t, r.Validate())
	})

	t.Run("valid_note", func(t *testing.T) {
		note := "Clean note"
		r := UpdateCommChannelRequest{Note: &note}
		require.NoError(t, r.Validate())
	})

	t.Run("whitespace_note", func(t *testing.T) {
		note := " note "
		r := UpdateCommChannelRequest{Note: &note}
		require.Error(t, r.Validate())
	})
}

func TestPhoneRequests_Validate(t *testing.T) {
	validPhone := PhoneRequest{
		ContactRequest: ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
			ContactID:    "c1",
		},
		PhoneNumber: "+123456789",
	}
	require.NoError(t, validPhone.Validate())

	t.Run("invalid_contact_request", func(t *testing.T) {
		r := validPhone
		r.ContactID = ""
		require.Error(t, r.Validate())
	})

	t.Run("empty_phone_number", func(t *testing.T) {
		r := validPhone
		r.PhoneNumber = ""
		require.Error(t, r.Validate())
	})

	validAdd := AddPhoneRequest{
		PhoneRequest: validPhone,
		Type:         "mobile",
	}
	require.NoError(t, validAdd.Validate())

	t.Run("add_phone_invalid_parent", func(t *testing.T) {
		r := validAdd
		r.PhoneNumber = ""
		require.Error(t, r.Validate())
	})

	t.Run("add_phone_empty_type", func(t *testing.T) {
		r := validAdd
		r.Type = ""
		require.Error(t, r.Validate())
	})
}

func TestEmailRequests_Validate(t *testing.T) {
	validEmail := EmailRequest{
		ContactRequest: ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
			ContactID:    "c1",
		},
		EmailAddress: "test@example.com",
	}
	require.NoError(t, validEmail.Validate())

	t.Run("invalid_contact_request", func(t *testing.T) {
		r := validEmail
		r.ContactID = ""
		require.Error(t, r.Validate())
	})

	t.Run("empty_email_address", func(t *testing.T) {
		r := validEmail
		r.EmailAddress = "   "
		require.Error(t, r.Validate())
	})

	validAdd := AddEmailRequest{
		EmailRequest: validEmail,
		Type:         "work",
		Title:        "Work Email",
	}
	require.NoError(t, validAdd.Validate())

	t.Run("add_email_empty_type", func(t *testing.T) {
		r := validAdd
		r.Type = ""
		require.Error(t, r.Validate())
	})

	t.Run("add_email_whitespace_title", func(t *testing.T) {
		r := validAdd
		r.Title = " Work "
		require.Error(t, r.Validate())
	})
}
