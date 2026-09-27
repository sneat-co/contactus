package facade4contactus

import (
	"context"
	"testing"

	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/assert"
)

func TestRefuseToJoinSpace(t *testing.T) {
	t.Run("missing_space_id", func(t *testing.T) {
		req := RefuseToJoinSpaceRequest{Pin: 1234}
		err := req.Validate()
		assert.Error(t, err)

		err = RefuseToJoinSpace(nil, req)
		assert.Error(t, err)
	})

	t.Run("missing_pin", func(t *testing.T) {
		req := RefuseToJoinSpaceRequest{SpaceID: "space1"}
		err := req.Validate()
		assert.Error(t, err)

		err = RefuseToJoinSpace(nil, req)
		assert.Error(t, err)
	})

	t.Run("valid_request_returns_not_implemented", func(t *testing.T) {
		req := RefuseToJoinSpaceRequest{SpaceID: "space1", Pin: 1234}
		err := req.Validate()
		assert.NoError(t, err)

		ctx := facade.NewContextWithUserID(context.Background(), "user1")
		err = RefuseToJoinSpace(ctx, req)
		assert.EqualError(t, err, "not implemented")
	})
}
