package facade4contactus

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"slices"

	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dal4userus"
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
			return removeSpaceMemberTx(ctx, tx, request, params)
		})
}

func removeSpaceMemberTx(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	request dto4contactus.ContactRequest,
	params *dal4contactus.ContactWorkerParams,
) (err error) {

	if err = params.GetRecords(ctx, tx); err != nil {
		return err
	}

	// Same gate as archive_contact, and for a stronger reason: this route drops
	// real access, not just a role label. Until it was added, the only
	// authorisation was dal4spaceus.authorizeSpaceAccess ("the caller belongs
	// to the space"), so any authenticated member could evict any other member,
	// the owner included.
	//
	// SELF-REMOVAL IS ALLOWED and is the point of the self branch here: unlike
	// self-archive, removing your own contact really does end your membership,
	// so this is the "leave the space" action. See authorizeMembershipChange.
	if err = authorizeMembershipChange(params); err != nil {
		return err
	}

	if params.Contact.Record.Exists() {
		params.ContactUpdates = append(params.ContactUpdates, params.Contact.Data.RemoveRole(const4contactus.SpaceMemberRoleMember)...)
	}

	var memberUserID string
	var membersCount int

	memberUserID, membersCount, err = removeContactBrief(params)
	if err != nil {
		return
	}

	removeMemberFromSpaceRecord(params.SpaceWorkerParams, memberUserID, membersCount)

	if memberUserID != "" {
		memberUser := dbo4userus.NewUserEntry(memberUserID)
		if err = dal4userus.GetUser(ctx, tx, memberUser); err != nil {
			return
		}

		userUpdates := updateUserRecordOnSpaceMemberRemoved(memberUser.Data, request.SpaceID)
		if err = txUpdate(ctx, tx, memberUser.Record.Key(), userUpdates); err != nil {
			return err
		}
	}
	return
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
func updateUserRecordOnSpaceMemberRemoved(user *dbo4userus.UserDbo, spaceID coretypes.SpaceID) []update.Update {
	delete(user.Spaces, string(spaceID))
	user.SpaceIDs = slice.RemoveInPlaceByValue(user.SpaceIDs, string(spaceID))
	// Disjoint top-level fields, so this stays one legal update batch.
	return []update.Update{
		update.ByFieldName("spaces", user.Spaces),
		update.ByFieldName("spaceIDs", user.SpaceIDs),
	}
}

func removeMemberFromSpaceRecord(
	params *dal4spaceus.SpaceWorkerParams,
	contactUserID string,
	membersCount int,
) {
	if contactUserID != "" && slices.Contains(params.Space.Data.UserIDs, contactUserID) {
		params.Space.Data.UserIDs = slice.RemoveInPlaceByValue(params.Space.Data.UserIDs, contactUserID)
		params.SpaceUpdates = append(params.SpaceUpdates, update.ByFieldName("userIDs", params.Space.Data.UserIDs))
		// dal4spaceus.applySpaceUpdates has the same "marked as changed" guard
		// as applySpaceModuleUpdates ("space record should be marked as changed
		// before applying updates"), and SpaceWorkerParams has no
		// AddSpaceUpdates helper to pair the two, so the mark is explicit.
		// This defect was invisible until the space-MODULE one above was fixed,
		// because the module updates are applied first and failed the
		// transaction before this guard was ever reached.
		//
		// Marked only when something was queued: a space record marked changed
		// with an empty SpaceUpdates makes applySpaceUpdates fall into a
		// wholesale tx.Set of the space record.
		params.Space.Record.MarkAsChanged()
	}
	_ = membersCount
	//if params.SpaceID.Data.NumberOf[dbo4spaceus.NumberOfMembersFieldName] != membersCount {
	//	params.SpaceUpdates = append(params.SpaceUpdates, params.SpaceID.Data.SetNumberOf(dbo4spaceus.NumberOfMembersFieldName, membersCount))
	//}
}

func removeContactBrief(
	params *dal4contactus.ContactWorkerParams,
) (contactUserID string, membersCount int, err error) {

	for id, contactBrief := range params.SpaceModuleEntry.Data.Contacts {
		if id == params.Contact.ID {
			// AddSpaceModuleUpdates records the update AND marks the module
			// record as changed. A raw append to params.SpaceModuleUpdates does
			// only the first, and dal4spaceus.applySpaceModuleUpdates then
			// rejects the whole transaction with "space module record should be
			// marked as changed before applying updates" -- which is what made
			// POST /v0/contactus/remove_space_member fail outright for every
			// contact that had a brief. See sneat-co/contactus#81, and #80 for
			// the same defect in ArchiveContact.
			//
			// The two updates stay a legal single tx.Update: contacts.<id>
			// (a DeleteField) and the top-level userIDs are disjoint paths,
			// neither a prefix of the other. Pinned by
			// TestRemoveSpaceMember_QueuesOneLegalSpaceModuleUpdateBatch.
			params.AddSpaceModuleUpdates(params.SpaceModuleEntry.Data.RemoveContact(id))
			if contactBrief.UserID != "" {
				contactUserID = contactBrief.UserID
				userIDs := slice.RemoveInPlaceByValue(params.SpaceModuleEntry.Data.UserIDs, contactBrief.UserID)
				if len(userIDs) != len(params.SpaceModuleEntry.Data.UserIDs) {
					params.SpaceModuleEntry.Data.UserIDs = userIDs
					params.AddSpaceModuleUpdates(update.ByFieldName("userIDs", userIDs))
				}
			}
			break
		}
	}
	membersCount = len(params.SpaceModuleEntry.Data.GetContactBriefsByRoles(const4contactus.SpaceMemberRoleMember))
	return
}
