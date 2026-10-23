package dto4contactus

import (
	"strings"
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

	t.Run("invalid_contact_request", func(t *testing.T) {
		r := base
		r.ContactID = ""
		require.Error(t, r.Validate())
	})

	t.Run("empty_request_id", func(t *testing.T) {
		r := base
		r.RequestID = ""
		require.Error(t, r.Validate())
	})

	t.Run("whitespace_request_id", func(t *testing.T) {
		r := base
		r.RequestID = " operation-1 "
		require.Error(t, r.Validate())
	})

	t.Run("too_long_request_id", func(t *testing.T) {
		r := base
		r.RequestID = strings.Repeat("a", 101)
		require.Error(t, r.Validate())
	})

	t.Run("whitespace_user_id", func(t *testing.T) {
		r := base
		r.UserID = " user1 "
		require.Error(t, r.Validate())
	})

	t.Run("unknown_authorisation", func(t *testing.T) {
		r := base
		r.Authorisation = "unknown"
		require.Error(t, r.Validate())
	})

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
