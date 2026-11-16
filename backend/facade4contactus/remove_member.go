package facade4contactus

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"slices"

	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/strongo/slice"
)

// RemoveSpaceMember removes members from a space
func RemoveSpaceMember(ctx facade.ContextWithUser, request dto4contactus.ContactRequest) (err error) {
	if err = request.Validate(); err != nil {
		return err
	}
	return dal4contactus.RunContactWorker(ctx, request,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction,
			params *dal4contactus.ContactWorkerParams,
		) (err error) {
			return removeSpaceMemberTx(ctx, tx, params)
		})
}

func removeSpaceMemberTx(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	params *dal4contactus.ContactWorkerParams,
) (err error) {

	if err = params.GetRecords(ctx, tx); err != nil {
		return err
	}

	// Same gate as archive_contact, and for a stronger reason: this route drops
	// real access, not just a role label. Until it was added, the only
	// authorisation was dal4spaceus.authorizeSpaceAccess ("the caller belongs
	// to the space"), so any authenticated member could evict any other member,
	// the owner included. It applies to an unbound contact too;
	// endMemberships applies it again to a bound one.
	//
	// SELF-REMOVAL IS ALLOWED and is the point of the self branch here:
	// removing your own contact ends your membership, so this is the "leave
	// the space" action (as self-archive is too). See
	// authorizeMembershipChange.
	if err = authorizeMembershipChange(params.ContactusSpaceWorkerParams, params.Contact, true); err != nil {
		return err
	}

	if params.Contact.Record.Exists() {
		// The document's copy takes the route's delta: member revoked
		// (roleWrite, the one role-write primitive).
		if roles := (roleWrite{revoke: []string{const4contactus.SpaceMemberRoleMember}}).onto(documentCopy, params.Contact.Data.Roles); !slices.Equal(roles, params.Contact.Data.Roles) {
			params.Contact.Data.Roles = roles
			params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("roles", roles))
		}
	}
	// The brief goes, the document stays (without authority roles), the
	// bound user loses access: the one routine every membership-ending route
	// uses. It refuses to leave the space with no users (refuseEmptyingSpace).
	return endContactMembership(ctx, tx, params, true)
}

// refuseEmptyingSpace rejects any removal of `removing` that would leave
// spaceUserIDs (space.Data.UserIDs) empty, on every route that ends a
// membership (endMemberships).
//
// dal4spaceus.authorizeSpaceAccess gates EVERY write to a space on membership
// in that list, so a space with zero users is unreachable forever: not by the
// person who just left, not by an admin, not by any route in this repo. There
// is no recovery path, no soft delete and no override. The call used to return
// nil and silently strand the space document, its module records and every
// contact under it.
//
// NO FRONTEND CALLER REACHES THIS ROUTE TODAY. An earlier version of this
// comment claimed the shipped "Leave team" button did; it does not. That button
// (space-member-page.component.ts) calls ContactService.removeSpaceMember, which
// posts to `contactus/remove_team_member` -- a path registered nowhere, so it
// 404s (tracked separately). The one place with the correct path,
// member-invites.service.ts's removeMember(), has no caller, and the
// member-removal page is a "Not implemented yet" stub.
//
// The guard is still required. `POST /v0/contactus/remove_space_member` is a
// registered, authenticated route (api4contactus/routes.go), reachable today by
// any non-browser caller -- other Sneat products, bots, scripts, curl -- and by
// the frontend the moment its path is corrected. An invariant this
// unrecoverable should not depend on a client bug for its safety.
//
// Deliberately narrow: it refuses only the end state no product decision could
// want -- a space with NO users. It says nothing about the genuinely open
// question of whether the last OWNER may leave while ordinary members remain;
// that is a founder decision and stays untouched here.
//
// Because authorizeSpaceAccess already requires the caller to be in UserIDs,
// the last remaining user is necessarily the caller, so in practice this only
// ever refuses a self-removal. It is written unconditionally anyway: the
// invariant is about the space, not about who asked.
//
// KNOWN LIMITATION (pre-existing drift, deliberately not addressed here): the
// guard counts entries in space.Data.UserIDs, not membership briefs. In a
// drifted space whose UserIDs holds a "ghost" -- a user id with no brief in the
// contactus module record -- the last real member may still leave, because the
// ghost counts as a remaining user. The space then stays reachable (the ghost
// passes authorizeSpaceAccess) but unadministrable (a nil brief fails
// callerAuthority.CanManage, so nobody can manage membership). That is a strictly
// better outcome than the total orphaning this guard prevents, and repairing
// UserIDs/brief drift belongs with the last-manager question rather than here.
func refuseEmptyingSpace(spaceUserIDs []string, removing ...string) error {
	var isSpaceUser bool
	var remaining int
	for _, userID := range spaceUserIDs {
		if slices.Contains(removing, userID) {
			isSpaceUser = true
		} else {
			remaining++
		}
	}
	if isSpaceUser && remaining == 0 {
		return fmt.Errorf(
			"%w: the last member cannot leave the space; delete the space instead",
			facade.ErrBadRequest)
	}
	return nil
}

// updateUserRecordOnSpaceMemberRemoved drops the space from the removed user's
// own record and returns the updates that persist BOTH halves of that.
//
// It used to mutate `Spaces` and `SpaceIDs` in memory but return only the
// `spaces` update, so `spaceIDs` was never written. dbo4userus.UserDbo's
// validateSpaces requires len(Spaces) == len(SpaceIDs) and that every key of
// Spaces appears in SpaceIDs, so the STORED record was left failing its own
// validation -- and the stale spaceIDs entry kept advertising a space the user
// had been removed from. Pinned by
// TestRemoveSpaceMember_LeavesUserRecordSelfConsistent.
//
// DefaultSpaceID is cleared for the same reason, one rule further down the same
// validator: validateSpaces ends with
//
//	if v.DefaultSpaceID != "" {
//	    if !slices.Contains(v.SpaceIDs, v.DefaultSpaceID) { ...not in spaceIDs }
//	}
//
// so a default pointing at the removed space leaves the stored record invalid
// again -- an outcome the spaceIDs fix EXPOSES, because before it the stale
// spaceIDs entry kept the default nominally present. Cleared rather than
// repointed at some other remaining space: the validator explicitly treats ""
// as valid (the check is guarded by != ""), and nothing in core-modules or this
// fleet writes the field at all, so choosing a replacement would be inventing
// policy the dbo does not express.
func updateUserRecordOnSpaceMemberRemoved(user *dbo4userus.UserDbo, spaceID coretypes.SpaceID) []update.Update {
	delete(user.Spaces, string(spaceID))
	user.SpaceIDs = slice.RemoveInPlaceByValue(user.SpaceIDs, string(spaceID))
	// Disjoint top-level fields, so this stays one legal update batch.
	updates := []update.Update{
		update.ByFieldName("spaces", user.Spaces),
		update.ByFieldName("spaceIDs", user.SpaceIDs),
	}
	if user.DefaultSpaceID == string(spaceID) {
		user.DefaultSpaceID = ""
		updates = append(updates, update.ByFieldName("defaultSpaceRef", ""))
	}
	return updates
}
