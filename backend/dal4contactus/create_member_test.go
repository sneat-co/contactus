package dal4contactus

import (
	"testing"

	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/assert"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/validation"
)

func TestCreateMemberRequest_Validate(t *testing.T) {
	validPerson := dto4contactus.CreatePersonRequest{
		ContactBase: briefs4contactus.ContactBase{
			ContactBrief: briefs4contactus.ContactBrief{
				Type:     briefs4contactus.ContactTypePerson,
				Gender:   dbmodels.GenderFemale,
				AgeGroup: dbmodels.AgeGroupAdult,
				Names:    &person.NameFields{FirstName: "Bob"},
			},
			Status: dbmodels.StatusActive,
		},
	}

	t.Run("invalid_space_request", func(t *testing.T) {
		req := &CreateMemberRequest{}
		err := req.Validate()
		assert.Error(t, err)
	})

	t.Run("invalid_person_request", func(t *testing.T) {
		req := &CreateMemberRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: "space1"},
		}
		err := req.Validate()
		assert.Error(t, err)
	})

	t.Run("invalid_with_related", func(t *testing.T) {
		req := &CreateMemberRequest{
			SpaceRequest:        dto4spaceus.SpaceRequest{SpaceID: "space1"},
			CreatePersonRequest: validPerson,
			WithRelated: dbo4linkage.WithRelated{
				Related: dbo4linkage.RelatedModules{
					"": nil,
				},
			},
		}
		err := req.Validate()
		assert.Error(t, err)
	})

	t.Run("valid", func(t *testing.T) {
		req := &CreateMemberRequest{
			SpaceRequest:        dto4spaceus.SpaceRequest{SpaceID: "space1"},
			CreatePersonRequest: validPerson,
		}
		err := req.Validate()
		assert.NoError(t, err)
	})

	t.Run("user_binding_refused", func(t *testing.T) {
		// Finding F9: a created member contact binds no user.
		req := &CreateMemberRequest{
			SpaceRequest:        dto4spaceus.SpaceRequest{SpaceID: "space1"},
			CreatePersonRequest: validPerson,
		}
		req.UserID = "u2"
		err := req.Validate()
		assert.Error(t, err)
		assert.True(t, validation.IsBadRequestError(err), "%v", err)
	})
}
