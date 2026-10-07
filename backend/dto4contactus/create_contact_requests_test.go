package dto4contactus

import (
	"testing"

	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

func TestCreateBasicContactRequest_Validate(t *testing.T) {
	valid := CreateBasicContactRequest{Title: "Basic Title"}
	require.NoError(t, valid.Validate())

	invalid := CreateBasicContactRequest{Title: "   "}
	require.Error(t, invalid.Validate())
}

func TestCreateLocationRequest_Validate(t *testing.T) {
	valid := CreateLocationRequest{
		Title:   "Office",
		Address: dbmodels.Address{City: "London", CountryID: "GB"},
	}
	require.NoError(t, valid.Validate())

	t.Run("empty_title", func(t *testing.T) {
		r := valid
		r.Title = "   "
		require.Error(t, r.Validate())
	})

	t.Run("invalid_address", func(t *testing.T) {
		r := valid
		r.Address.CountryID = ""
		require.Error(t, r.Validate())
	})
}

func TestCreateCompanyRequest_Validate(t *testing.T) {
	valid := CreateCompanyRequest{
		Title:     "Acme",
		CountryID: "US",
		VATNumber: "12345",
	}
	require.NoError(t, valid.Validate())

	t.Run("empty_title", func(t *testing.T) {
		r := valid
		r.Title = "   "
		require.Error(t, r.Validate())
	})

	t.Run("address_invalid", func(t *testing.T) {
		r := valid
		r.Address = &dbmodels.Address{City: "NYC", CountryID: ""}
		require.Error(t, r.Validate())
	})

	t.Run("address_country_mismatch", func(t *testing.T) {
		r := valid
		r.Address = &dbmodels.Address{City: "NYC", CountryID: "GB"}
		require.Error(t, r.Validate())
	})

	t.Run("no_address_and_no_country", func(t *testing.T) {
		r := valid
		r.CountryID = ""
		require.Error(t, r.Validate())
	})

	t.Run("vat_number_untrimmed", func(t *testing.T) {
		r := valid
		r.VATNumber = " 12345 "
		require.Error(t, r.Validate())
	})
}

func TestCreatePersonRequest_Validate(t *testing.T) {
	valid := CreatePersonRequest{
		ContactBase: briefs4contactus.ContactBase{
			Status: dbmodels.StatusActive,
			ContactBrief: briefs4contactus.ContactBrief{
				Type:     briefs4contactus.ContactTypePerson,
				Gender:   dbmodels.GenderFemale,
				AgeGroup: dbmodels.AgeGroupAdult,
				Names:    &person.NameFields{FirstName: "Alice"},
			},
		},
	}
	require.NoError(t, valid.Validate())

	t.Run("invalid_contact_base", func(t *testing.T) {
		r := valid
		r.Status = ""
		require.Error(t, r.Validate())
	})

	t.Run("invalid_emails", func(t *testing.T) {
		r := valid
		r.Emails = map[string]*with.CommunicationChannelProps{"not-an-email": {}}
		require.Error(t, r.Validate())
	})

	t.Run("invalid_phones", func(t *testing.T) {
		r := valid
		r.Phones = map[string]*with.CommunicationChannelProps{"": nil}
		require.Error(t, r.Validate())
	})
}

func TestSetRolesRequest_Validate(t *testing.T) {
	valid := SetRolesRequest{
		Add:    []string{const4contactus.SpaceMemberRoleAdmin},
		Remove: []string{const4contactus.SpaceMemberRoleCreator},
	}
	require.NoError(t, valid.Validate())

	t.Run("empty_add_and_remove", func(t *testing.T) {
		r := SetRolesRequest{}
		require.Error(t, r.Validate())
	})

	t.Run("same_add_and_remove", func(t *testing.T) {
		r := SetRolesRequest{
			Add:    []string{"admin"},
			Remove: []string{"admin"},
		}
		require.Error(t, r.Validate())
	})

	t.Run("removing_member_role", func(t *testing.T) {
		r := SetRolesRequest{
			Remove: []string{const4contactus.SpaceMemberRoleMember},
		}
		require.Error(t, r.Validate())
	})
}

func TestUpdateContactRequest_Validate(t *testing.T) {
	vat := "VAT123"
	dob := "1990-01-01"
	valid := UpdateContactRequest{
		ContactRequest: ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
			ContactID:    "c1",
		},
		Address:     &dbmodels.Address{City: "Dublin", CountryID: "IE"},
		AgeGroup:    dbmodels.AgeGroupAdult,
		VatNumber:   &vat,
		Gender:      dbmodels.GenderFemale,
		DateOfBirth: &dob,
		Names:       &person.NameFields{FirstName: "Jane"},
		Roles: &SetRolesRequest{
			Add: []string{const4contactus.SpaceMemberRoleAdmin},
		},
	}
	require.NoError(t, valid.Validate())

	t.Run("invalid_contact_request", func(t *testing.T) {
		r := valid
		r.ContactID = ""
		require.Error(t, r.Validate())
	})

	t.Run("no_fields_provided", func(t *testing.T) {
		r := UpdateContactRequest{
			ContactRequest: valid.ContactRequest,
		}
		require.Error(t, r.Validate())
	})

	t.Run("invalid_address", func(t *testing.T) {
		r := valid
		r.Address = &dbmodels.Address{City: "Dublin", CountryID: ""}
		require.Error(t, r.Validate())
	})

	t.Run("invalid_age_group", func(t *testing.T) {
		r := valid
		r.AgeGroup = "invalid_age_group"
		require.Error(t, r.Validate())
	})

	t.Run("invalid_roles", func(t *testing.T) {
		r := valid
		r.Roles = &SetRolesRequest{}
		require.Error(t, r.Validate())
	})

	t.Run("vat_number_with_spaces", func(t *testing.T) {
		badVat := " VAT123 "
		r := valid
		r.VatNumber = &badVat
		require.Error(t, r.Validate())
	})

	t.Run("invalid_names", func(t *testing.T) {
		r := valid
		r.Names = &person.NameFields{}
		require.Error(t, r.Names.Validate())
		require.Error(t, r.Validate())
	})

	t.Run("unknown_gender", func(t *testing.T) {
		r := valid
		r.Gender = "invalid_gender"
		require.Error(t, r.Validate())
	})

	t.Run("dob_with_whitespace", func(t *testing.T) {
		badDob := " 1990-01-01 "
		r := valid
		r.DateOfBirth = &badDob
		require.Error(t, r.Validate())
	})

	t.Run("dob_unparseable", func(t *testing.T) {
		badDob := "01-01-1990"
		r := valid
		r.DateOfBirth = &badDob
		require.Error(t, r.Validate())
	})

	t.Run("dob_empty_string", func(t *testing.T) {
		emptyDob := ""
		r := valid
		r.DateOfBirth = &emptyDob
		require.NoError(t, r.Validate())
	})
}

func TestCreateContactRequest_Validate(t *testing.T) {
	validPerson := CreateContactRequest{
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
	}
	require.NoError(t, validPerson.Validate())

	t.Run("invalid_space_request", func(t *testing.T) {
		r := validPerson
		r.SpaceID = ""
		require.Error(t, r.Validate())
	})

	t.Run("empty_status", func(t *testing.T) {
		r := validPerson
		r.Status = ""
		require.Error(t, r.Validate())
	})

	t.Run("invalid_status", func(t *testing.T) {
		r := validPerson
		r.Status = "archived"
		require.Error(t, r.Validate())
	})

	t.Run("empty_type", func(t *testing.T) {
		r := validPerson
		r.Type = ""
		require.Error(t, r.Validate())
	})

	t.Run("person_type_nil_person", func(t *testing.T) {
		r := validPerson
		r.Person = nil
		require.Error(t, r.Validate())
	})

	t.Run("person_type_invalid_person", func(t *testing.T) {
		r := validPerson
		r.Person = &CreatePersonRequest{}
		require.Error(t, r.Validate())
	})

	t.Run("company_type_valid_and_errors", func(t *testing.T) {
		r := CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
			Status:       "draft",
			Type:         briefs4contactus.ContactTypeCompany,
			Company:      &CreateCompanyRequest{Title: "Company", CountryID: "US"},
		}
		require.NoError(t, r.Validate())

		rNil := r
		rNil.Company = nil
		require.Error(t, rNil.Validate())

		rInvalid := r
		rInvalid.Company = &CreateCompanyRequest{}
		require.Error(t, rInvalid.Validate())
	})

	t.Run("location_type_valid_and_errors", func(t *testing.T) {
		r := CreateContactRequest{
			SpaceRequest:    dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
			Status:          "active",
			Type:            briefs4contactus.ContactTypeLocation,
			ParentContactID: "parent1",
			Location: &CreateLocationRequest{
				Title:   "HQ",
				Address: dbmodels.Address{City: "Dublin", CountryID: "IE"},
			},
		}
		require.NoError(t, r.Validate())

		rNil := r
		rNil.Location = nil
		require.Error(t, rNil.Validate())

		rInvalid := r
		rInvalid.Location = &CreateLocationRequest{}
		require.Error(t, rInvalid.Validate())

		rNoParent := r
		rNoParent.ParentContactID = ""
		require.Error(t, rNoParent.Validate())
	})

	t.Run("default_type_valid_and_errors", func(t *testing.T) {
		r := CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
			Status:       "active",
			Type:         "animal",
			Basic:        &CreateBasicContactRequest{Title: "Dog"},
		}
		require.NoError(t, r.Validate())

		rNil := r
		rNil.Basic = nil
		require.Error(t, rNil.Validate())

		rInvalid := r
		rInvalid.Basic = &CreateBasicContactRequest{Title: ""}
		require.Error(t, rInvalid.Validate())
	})

	t.Run("type_mismatches", func(t *testing.T) {
		// Person != nil but type != person
		r1 := validPerson
		r1.Type = briefs4contactus.ContactTypeCompany
		r1.Company = &CreateCompanyRequest{Title: "Company", CountryID: "US"}
		require.Error(t, r1.Validate())

		// Company != nil but type != company
		r2 := validPerson
		r2.Company = &CreateCompanyRequest{Title: "Company", CountryID: "US"}
		require.Error(t, r2.Validate())

		// Location != nil but type != location
		r3 := validPerson
		r3.Location = &CreateLocationRequest{Title: "Office", Address: dbmodels.Address{City: "NYC", CountryID: "US"}}
		require.Error(t, r3.Validate())
	})

	t.Run("roles_invalid", func(t *testing.T) {
		r := validPerson
		r.Roles = []string{""}
		require.Error(t, r.Validate())
	})

	t.Run("status_mismatch_with_person", func(t *testing.T) {
		r := validPerson
		r.Status = "draft"
		r.Person.Status = dbmodels.StatusActive
		require.Error(t, r.Validate())
	})

	t.Run("with_related_invalid", func(t *testing.T) {
		r := validPerson
		r.WithRelated = dbo4linkage.WithRelated{
			Related: dbo4linkage.RelatedModules{
				"": nil,
			},
		}
		require.Error(t, r.Validate())
	})

	t.Run("accounts_invalid", func(t *testing.T) {
		r := validPerson
		r.Accounts = []string{"not-valid-account"}
		require.Error(t, r.Validate())

		r.Accounts = []string{":invalid"}
		require.Error(t, r.Validate())
	})

	t.Run("emails_invalid", func(t *testing.T) {
		r := validPerson
		r.Emails = map[string]*with.CommunicationChannelProps{"not-an-email": {}}
		require.Error(t, r.Validate())
	})

	t.Run("phones_invalid", func(t *testing.T) {
		r := validPerson
		r.Phones = map[string]*with.CommunicationChannelProps{"": nil}
		require.Error(t, r.Validate())
	})
}
