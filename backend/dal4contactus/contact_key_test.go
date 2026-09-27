package dal4contactus

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewContactKey(t *testing.T) {
	t.Run("valid_alphanumeric_contact_id", func(t *testing.T) {
		key := NewContactKey("space1", "contact_123")
		require.NotNil(t, key)
		assert.Equal(t, "contact_123", key.ID)
		assert.Equal(t, "spaces/space1/ext/contactus/contacts/contact_123", key.String())
	})

	t.Run("invalid_contact_id_panics", func(t *testing.T) {
		assert.Panics(t, func() {
			_ = NewContactKey("space1", "contact@invalid!")
		})
	})
}
