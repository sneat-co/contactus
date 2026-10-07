package dal4contactus

import (
	"testing"

	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/assert"
	"github.com/strongo/strongoapp/person"
)

func TestContactGroupDto_Validate(t *testing.T) {
	t.Run("invalid_contact_group_brief", func(t *testing.T) {
		dto := &ContactGroupDto{}
		err := dto.Validate()
		assert.Error(t, err)
	})

	t.Run("invalid_with_multi_space_contacts", func(t *testing.T) {
		dto := &ContactGroupDto{
			ContactGroupBrief: briefs4contactus.ContactGroupBrief{
				Title: "Group 1",
			},
		}
		dto.AddContact("space1", "c1", &briefs4contactus.ContactBrief{Type: "invalid"})
		err := dto.Validate()
		assert.Error(t, err)
	})

	t.Run("valid", func(t *testing.T) {
		dto := &ContactGroupDto{
			ContactGroupBrief: briefs4contactus.ContactGroupBrief{
				Title: "Group 1",
			},
		}
		dto.AddContact("space1", "c1", &briefs4contactus.ContactBrief{
			Type:     briefs4contactus.ContactTypePerson,
			Gender:   dbmodels.GenderFemale,
			AgeGroup: dbmodels.AgeGroupAdult,
			Names:    &person.NameFields{FirstName: "C"},
		})
		err := dto.Validate()
		assert.NoError(t, err)
	})
}
