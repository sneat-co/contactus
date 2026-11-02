package contactusext

import (
	"testing"
	"time"

	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
)

func TestSpaceusContactusContributor_BuildSpaceCreationRecords(t *testing.T) {
	contributor := spaceusContactusContributor{}
	now := time.Now()
	spaceID := coretypes.SpaceID("space1")
	userContactID := "contact1"
	byUserID := "user1"

	validBrief := briefs4contactus.ContactBrief{
		Type:     briefs4contactus.ContactTypePerson,
		Gender:   dbmodels.GenderFemale,
		AgeGroup: dbmodels.AgeGroupAdult,
		Names:    &person.NameFields{FirstName: "Alice"},
	}

	t.Run("success", func(t *testing.T) {
		records, err := contributor.BuildSpaceCreationRecords(spaceID, userContactID, validBrief, now, byUserID)
		require.NoError(t, err)
		require.Len(t, records, 3)
		require.Contains(t, records[2].Key().String(), "/ext/contactus/authorityEvents/", "creator epoch event must commit with creation records")
		require.NotNil(t, records[0])
		require.NotNil(t, records[1])
	})

	t.Run("creator_index_uses_creator_brief_user", func(t *testing.T) {
		creatorBrief := validBrief
		creatorBrief.UserID = "creator_user"
		auditActorID := "audit_actor"
		records, err := contributor.BuildSpaceCreationRecords(spaceID, userContactID, creatorBrief, now, auditActorID)
		require.NoError(t, err)
		require.Len(t, records, 3)

		spaceDbo, ok := records[0].Data().(*dbo4contactus.ContactusSpaceDbo)
		require.True(t, ok)
		require.Contains(t, spaceDbo.UserIDs, creatorBrief.UserID)
		require.NotContains(t, spaceDbo.UserIDs, auditActorID, "audit actor must not be indexed as the creator")

		event, ok := records[2].Data().(*contract4contactus.ContactAuthorityEvent)
		require.True(t, ok)
		require.Equal(t, creatorBrief.UserID, event.UserID)
		require.Equal(t, contract4contactus.ContactAuthorityTransitionCreation, event.TransitionKind)
	})

	t.Run("invalid_space_record", func(t *testing.T) {
		invalidBrief := briefs4contactus.ContactBrief{
			Type: "invalid_type",
		}
		records, err := contributor.BuildSpaceCreationRecords(spaceID, userContactID, invalidBrief, now, byUserID)
		require.Error(t, err)
		require.Contains(t, err.Error(), "newly created contactus space record is not valid")
		require.Nil(t, records)
	})

	t.Run("authority_event_identity_fails_closed", func(t *testing.T) {
		// An empty SpaceID is deliberately accepted by the contactus space and
		// member constructors for the spaceless /ext/contactus path, but an
		// authority event requires a space: space creation must refuse rather
		// than create member records whose epoch evidence can never be written.
		records, err := contributor.BuildSpaceCreationRecords(coretypes.SpaceID(""), userContactID, validBrief, now, byUserID)
		require.Error(t, err)
		require.Nil(t, records)
	})

	t.Run("member_validation_failure", func(t *testing.T) {
		// Valid brief so contactusSpace.Data.Validate() passes, but empty byUserID
		// causes member.Data.Validate() to fail on CreatedFields.Validate().
		records, err := contributor.BuildSpaceCreationRecords(spaceID, userContactID, validBrief, now, "")
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to create member's record")
		require.Nil(t, records)
	})
}

func TestNewMemberContactEntryFromContactBrief(t *testing.T) {
	now := time.Now()
	spaceID := coretypes.SpaceID("space1")
	contactID := "contact1"
	byUserID := "user1"

	t.Run("invalid_brief", func(t *testing.T) {
		invalidBrief := briefs4contactus.ContactBrief{
			Type: "invalid",
		}
		_, err := newMemberContactEntryFromContactBrief(spaceID, contactID, invalidBrief, now, byUserID)
		require.Error(t, err)
		require.Contains(t, err.Error(), "supplied member brief is not valid")
	})

	t.Run("invalid_member_data", func(t *testing.T) {
		validBrief := briefs4contactus.ContactBrief{
			Type:     briefs4contactus.ContactTypePerson,
			Gender:   dbmodels.GenderFemale,
			AgeGroup: dbmodels.AgeGroupAdult,
			Names:    &person.NameFields{FirstName: "Alice"},
		}
		// Zero time causes CreatedFields.Validate to fail
		_, err := newMemberContactEntryFromContactBrief(spaceID, contactID, validBrief, time.Time{}, byUserID)
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to validate member data")
	})

	t.Run("success", func(t *testing.T) {
		validBrief := briefs4contactus.ContactBrief{
			Type:     briefs4contactus.ContactTypePerson,
			Gender:   dbmodels.GenderFemale,
			AgeGroup: dbmodels.AgeGroupAdult,
			Names:    &person.NameFields{FirstName: "Alice"},
		}
		entry, err := newMemberContactEntryFromContactBrief(spaceID, contactID, validBrief, now, byUserID)
		require.NoError(t, err)
		require.Equal(t, contactID, entry.ID)
		require.Equal(t, dbmodels.StatusActive, entry.Data.Status)
	})
}

func TestRecreatedNativeMemberGetsNewEpochs(t *testing.T) {
	brief := briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson, Gender: dbmodels.GenderUnknown, AgeGroup: dbmodels.AgeGroupAdult, Names: &person.NameFields{FirstName: "Member"}}
	first, err := newMemberContactEntryFromContactBrief("space", "member", brief, time.Now(), "owner")
	require.NoError(t, err)
	second, err := newMemberContactEntryFromContactBrief("space", "member", brief, time.Now(), "owner")
	require.NoError(t, err)
	require.Len(t, first.Data.MembershipGeneration, 32)
	require.NotEqual(t, first.Data.MembershipGeneration, second.Data.MembershipGeneration)
	require.NotEqual(t, first.Data.BindingGeneration, second.Data.BindingGeneration)
}
