package dto4contactus

import (
	"testing"

	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

func TestEnsureSpaceMemberRequestValidate(t *testing.T) {
	base := EnsureSpaceMemberRequest{
		ContactRequest: ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID("space1")},
			ContactID:    "contact1",
		},
		RequestID:     "operation-1",
		Authorisation: SpaceMembershipByManager,
	}
	require.NoError(t, base.Validate())

	selfJoin := base
	selfJoin.Authorisation = SpaceMembershipBySelfJoin
	selfJoin.UserID = "user1"
	require.NoError(t, selfJoin.Validate())

	selfJoin.UserID = ""
	require.Error(t, selfJoin.Validate())
	selfJoin.UserID = "user1"
	selfJoin.Owner = true
	require.Error(t, selfJoin.Validate())

	ownerWithoutUser := base
	ownerWithoutUser.Owner = true
	require.Error(t, ownerWithoutUser.Validate())
}
