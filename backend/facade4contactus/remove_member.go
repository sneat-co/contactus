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

	"maps"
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

	// Same gate as archive_contact, which ends access too. Until it was added, the only
	// authorisation was dal4spaceus.authorizeSpaceAccess ("the caller belongs
	// to the space"), so any authenticated member could evict any other member,
	// the owner included.
	//
	// SELF-REMOVAL IS ALLOWED and is the point of the self branch here: this
	// is the "leave the space" action. See authorizeMembershipChange.
	if err = authorizeMembershipChange(params); err != nil {
		return err
	}

	// Before ANY update is queued or written.
	if err = refuseRemovalOfLastSpaceUser(params); err != nil {
		return err
	}
	if err = refuseRemovalOfLastOwner(params); err != nil {
		return err
	}

	// The user records of everyone the contact binds as a member (its document
	// and its brief), read before the brief is removed and before any write, so
	// the hook can tell a holder who still belongs through their own contact
	// from one who departs.
	if err = params.ReadMembershipEvidence(ctx, tx); err != nil {
		return err
	}

	if params.Contact.Record.Exists() {
		params.ContactUpdates = append(params.ContactUpdates, params.Contact.Data.RemoveRole(const4contactus.SpaceMemberRoleMember)...)
	}

	memberUserID, membersCount := removeContactBrief(params)
	if memberUserID != "" {
		params.MembershipChanged = true
	}

	if removeMemberFromSpaceRecord(params.SpaceWorkerParams, memberUserID, membersCount) {
		params.AddUserWhoLostAccess(memberUserID)
	}

	if memberUserID != "" {
		memberUser := dbo4userus.NewUserEntry(memberUserID)
		if err = dal4userus.GetUser(ctx, tx, memberUser); err != nil {
			return
		}
		params.NoteUserRecord(memberUserID, memberUser.Data)

		userUpdates := updateUserRecordOnSpaceMemberRemoved(memberUser.Data, request.SpaceID)
		if err = txUpdate(ctx, tx, memberUser.Record.Key(), userUpdates); err != nil {
			return err
		}
	}
	return
}

// refuseRemovalOfLastSpaceUser rejects any removal that would leave
// space.Data.UserIDs empty.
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
// It refuses only a space with NO users. A space with users but no owner is
// refused by refuseRemovalOfLastOwner.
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
// canManageMembership, so nobody can manage membership). When that last member
// is an owner, refuseRemovalOfLastOwner refuses it: a ghost is no owner.
func refuseRemovalOfLastSpaceUser(params *dal4contactus.ContactWorkerParams) error {
	brief := params.SpaceModuleEntry.Data.GetContactBriefByContactID(params.Contact.ID)
	if brief == nil || brief.UserID == "" {
		// No user is losing access, so the space cannot be emptied.
		return nil
	}
	var isSpaceUser bool
	var remaining int
	for _, userID := range params.Space.Data.UserIDs {
		if userID == brief.UserID {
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

// refuseRemovalOfLastOwner rejects a removal that would leave the space with
// users but no owner (REQ last-owner-stays). The removal takes away the
// contact's brief and the access of the user it binds.
func refuseRemovalOfLastOwner(params *dal4contactus.ContactWorkerParams) error {
	briefs := maps.Clone(params.SpaceModuleEntry.Data.Contacts)
	users := slices.Clone(params.Space.Data.UserIDs)
	if brief := briefs[params.Contact.ID]; brief != nil {
		users = slices.DeleteFunc(users, func(userID string) bool { return userID == brief.UserID })
	}
	delete(briefs, params.Contact.ID)
	return refuseLosingLastOwner(params.ContactusSpaceWorkerParams, users, briefs)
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

// removeMemberFromSpaceRecord drops contactUserID from the Space's userIDs and
// reports whether it was there to drop.
func removeMemberFromSpaceRecord(
	params *dal4spaceus.SpaceWorkerParams,
	contactUserID string,
	membersCount int,
) (removed bool) {
	if contactUserID != "" && slices.Contains(params.Space.Data.UserIDs, contactUserID) {
		removed = true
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
	return removed
}

func removeContactBrief(
	params *dal4contactus.ContactWorkerParams,
) (contactUserID string, membersCount int) {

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
