package facade4contactus

import (
	"testing"
	"time"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
)

func TestCreateMember(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	uCtx := userCtx(ctx, testUserID)

	selfContact := dal4contactus.NewContactEntry(testSpaceID, "self1")
	selfContact.Data.Type = briefs4contactus.ContactTypePerson
	selfContact.Data.Status = dbmodels.StatusActive
	selfContact.Data.Gender = dbmodels.GenderTypeOther
	selfContact.Data.AgeGroup = dbmodels.AgeGroupUnknown
	selfContact.Data.Names = &person.NameFields{FirstName: "Self"}
	selfContact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	selfContact.Data.UserID = testUserID
	selfContact.Data.Roles = []string{const4contactus.SpaceMemberRoleMember}
	selfContact.Data.CreatedAt = time.Now()
	selfContact.Data.CreatedBy = testUserID
	selfContact.Data.IncreaseVersion(time.Now(), testUserID)
	require.NoError(t, selfContact.Data.Validate())
	insertContactAndBrief(t, db, selfContact, &selfContact.Data.ContactBrief)

	validPerson := dto4contactus.CreatePersonRequest{
		ContactBase: briefs4contactus.ContactBase{
			ContactBrief: briefs4contactus.ContactBrief{
				Type:     briefs4contactus.ContactTypePerson,
				Gender:   dbmodels.GenderFemale,
				AgeGroup: dbmodels.AgeGroupAdult,
				Names:    &person.NameFields{FirstName: "Member1"},
			},
			Status: dbmodels.StatusActive,
		},
	}

	t.Run("invalid_request", func(t *testing.T) {
		req := dal4contactus.CreateMemberRequest{}
		_, err := CreateMember(uCtx, req)
		assert.Error(t, err)
	})

	t.Run("success_without_roles_adds_member_role", func(t *testing.T) {
		req := dal4contactus.CreateMemberRequest{
			SpaceRequest:        dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			CreatePersonRequest: validPerson,
		}
		contact, err := CreateMember(uCtx, req)
		require.NoError(t, err)
		assert.NotNil(t, contact.Data)
		assert.Contains(t, contact.Data.Roles, const4contactus.SpaceMemberRoleMember)
	})

	t.Run("success_with_existing_member_role", func(t *testing.T) {
		req := dal4contactus.CreateMemberRequest{
			SpaceRequest:        dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			CreatePersonRequest: validPerson,
		}
		req.Roles = []string{string(const4contactus.SpaceMemberRoleMember)}
		contact, err := CreateMember(uCtx, req)
		require.NoError(t, err)
		assert.NotNil(t, contact.Data)
		assert.Contains(t, contact.Data.Roles, const4contactus.SpaceMemberRoleMember)
	})

	t.Run("create_contact_error", func(t *testing.T) {
		unauthorizedCtx := userCtx(ctx, "unauthorized_user")
		req := dal4contactus.CreateMemberRequest{
			SpaceRequest:        dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			CreatePersonRequest: validPerson,
		}
		_, err := CreateMember(unauthorizedCtx, req)
		assert.Error(t, err)
	})

	t.Run("nil_contact_data", func(t *testing.T) {
		orig := createContact
		defer func() { createContact = orig }()
		createContact = func(ctx facade.ContextWithUser, isCreator bool, request dto4contactus.CreateContactRequest) (dal4contactus.ContactEntry, error) {
			return dal4contactus.ContactEntry{}, nil
		}
		req := dal4contactus.CreateMemberRequest{
			SpaceRequest:        dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			CreatePersonRequest: validPerson,
		}
		_, err := CreateMember(uCtx, req)
		assert.EqualError(t, err, "CreateContact returned nil response data")
	})

	t.Run("missing_member_role", func(t *testing.T) {
		orig := createContact
		defer func() { createContact = orig }()
		createContact = func(ctx facade.ContextWithUser, isCreator bool, request dto4contactus.CreateContactRequest) (dal4contactus.ContactEntry, error) {
			entry := dal4contactus.NewContactEntry(testSpaceID, "c1")
			entry.Data.Roles = []string{"other_role"}
			return entry, nil
		}
		req := dal4contactus.CreateMemberRequest{
			SpaceRequest:        dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			CreatePersonRequest: validPerson,
		}
		_, err := CreateMember(uCtx, req)
		assert.EqualError(t, err, "created contact does not have space member role")
	})
}
