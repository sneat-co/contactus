package dal4contactus

import (
	"testing"

	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/stretchr/testify/assert"
)

func TestNewContactusSpaceModuleKey(t *testing.T) {
	t.Run("empty_space_id_is_spaceless_ext_key", func(t *testing.T) {
		key := NewContactusSpaceKey("")
		if assert.NotNil(t, key) {
			assert.Equal(t, "ext/"+string(const4contactus.ExtensionID), key.String())
			assert.Equal(t, const4contactus.ExtensionID, key.ID)
		}
	})
	t.Run("should_pass", func(t *testing.T) {
		key := NewContactusSpaceKey("space1")
		if assert.NotNil(t, key) {
			assert.Equal(t, "spaces/space1/ext/"+string(const4contactus.ExtensionID), key.String())
			assert.Equal(t, const4contactus.ExtensionID, key.ID)
		}
	})
}

func TestNewContactusSpaceModuleEntry(t *testing.T) {
	t.Run("with_id", func(t *testing.T) {
		entry := NewContactusSpaceEntry("space1")
		assert.NotNil(t, entry.Data)
		entry.Record.SetError(nil)
		assert.Same(t, entry.Data, entry.Record.Data())
	})
	t.Run("with_empty_id", func(t *testing.T) {
		entry := NewContactusSpaceEntry("")
		if assert.NotNil(t, entry.Data) {
			assert.Equal(t, "ext/"+string(const4contactus.ExtensionID), entry.Record.Key().String())
			assert.Equal(t, const4contactus.ExtensionID, entry.ID)
		}
	})
}

func TestNewContactusSpaceModuleEntryWithData(t *testing.T) {
	t.Run("nil_data", func(t *testing.T) {
		assert.Panics(t, func() {
			_ = NewContactusSpaceEntryWithData("space1", nil)
		})
	})
	t.Run("not_nil_data", func(t *testing.T) {
		data := new(dbo4contactus.ContactusSpaceDbo)
		entry := NewContactusSpaceEntryWithData("space1", data)
		assert.NotNil(t, entry.Data)
		assert.Same(t, data, entry.Data)
		entry.Record.SetError(nil)
		assert.Same(t, data, entry.Record.Data())
	})
}
