package facade4contactus

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// IsCurrentSpaceOwner proves the current canonical user's exact Contactus
// owner contact, reading only through the supplied session. Invoke it in every
// transaction callback; it does not replace VerifyPersonalSpaceOwner or the
// product's beneficiary/module authority.
func IsCurrentSpaceOwner(ctx context.Context, session dal.ReadSession, spaceID coretypes.SpaceID, userID string) (bool, error) {
	if session == nil || userID == "" || coretypes.ValidateSpaceID(spaceID) != nil {
		return false, nil
	}
	space, user, err := dal4spaceus.ReadSpaceOwnerInSession(ctx, session, spaceID, userID)
	if err != nil {
		if dal4spaceus.IsNotSpaceOwner(err) || record.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	if space.Data == nil || user.Data == nil || space.Data.Validate() != nil || user.Data.Validate() != nil {
		return false, nil
	}
	canonical := user.Data.GetUserSpaceInfoByID(spaceID)
	if canonical == nil || canonical.UserContactID == "" ||
		canonical.HasRole(const4contactus.SpaceMemberRoleExcluded) || canonical.HasRole(const4contactus.SpaceMemberRoleExMember) {
		return false, nil
	}
	entry := dal4contactus.NewContactusSpaceEntry(spaceID)
	if err = session.Get(ctx, entry.Record); err != nil {
		if record.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("read current Contactus owner: %w", err)
	}
	if !entry.Record.Exists() || entry.Data == nil {
		return false, nil
	}
	// Check nil entries before the contract validator, which dereferences them.
	for _, contact := range entry.Data.Contacts {
		if contact == nil {
			return false, nil
		}
	}
	// Every brief bound to the user, resolved the one way
	// (contactIDsBoundToUser): exactly one, the one the user's brief names.
	matches := contactIDsBoundToUser(entry.Data, userID)
	if entry.Data.Validate() != nil || len(matches) != 1 || matches[0] != canonical.UserContactID {
		return false, nil
	}
	// The caller's authority is read the one way (callerContact ->
	// authority4contactus.ResolveCaller, invariant 6 of user_binding.go); with
	// one match it is that brief's, and none for one holding excluded or
	// ex-member.
	if err = dal4contactus.ValidateCallerBindings(ctx, session, spaceID, entry.Data, userID); err != nil {
		return false, err
	}
	caller := callerContact(entry.Data, userID)
	return caller.ContactID() == matches[0] && caller.HasRole(const4contactus.SpaceMemberRoleOwner), nil
}
