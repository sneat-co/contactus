package facade4contactus

import (
	"context"
	"fmt"
	"slices"

	"github.com/dal-go/dalgo/dal"
	dalrecord "github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
)

// A Space user's roles are stored twice: on the brief of the contact that
// binds them, which every Contactus gate reads, and on their own user record
// (spaces.{S}.roles), which core-modules reads to decide who may archive or
// delete a Space (dal4spaceus.ReadSpaceOwnerInSession). A writer that changes
// the brief's roles writes the user record in the same transaction (REQ
// user-record-mirrors-roles of spec/features/space-membership).

// userSpaceRoles are the roles a user record gets for a brief that carries
// briefRoles: the same strings, as the grant paths write them.
// dbo4userus.UserSpaceBrief.Validate accepts product strings such as
// "group:<id>" too, but refuses an empty list, so a brief without roles gives
// "member": the user has access to the Space, and no authority.
func userSpaceRoles(briefRoles []string) []string {
	if len(briefRoles) == 0 {
		return []string{const4contactus.SpaceMemberRoleMember}
	}
	return slices.Clone(briefRoles)
}

// mirrorsRolesOf reports whether a brief that binds userID has a user record
// to mirror its roles to: the user must have access to the Space.
func mirrorsRolesOf(params *dal4contactus.ContactusSpaceWorkerParams, userID string) bool {
	return userID != "" && slices.Contains(params.Space.Data.UserIDs, userID)
}

// queueUserSpaceRoles queues the roles of contactID's brief for user's record.
// It leaves alone a record that is missing, does not list the Space, or names
// another contact there (the brief is then a stale duplicate), and it queues
// nothing when the roles already match.
func queueUserSpaceRoles(params *dal4contactus.ContactusSpaceWorkerParams, contactID string, user dbo4userus.UserEntry, briefRoles []string) {
	if !user.Record.Exists() {
		return
	}
	info := user.Data.GetUserSpaceInfoByID(params.Space.ID)
	if info == nil || info.UserContactID != contactID {
		return
	}
	roles := userSpaceRoles(briefRoles)
	if sameRoles(roles, info.Roles) {
		return
	}
	info.Roles = roles
	params.RecordUpdates = append(params.RecordUpdates, dalrecord.Updates{
		Record:  user.Record,
		Updates: []update.Update{update.ByFieldPath([]string{"spaces", string(params.Space.ID), "roles"}, roles)},
	})
}

func sameRoles(a, b []string) bool {
	in := func(roles []string) func(string) bool {
		return func(role string) bool { return !slices.Contains(roles, role) }
	}
	return !slices.ContainsFunc(a, in(b)) && !slices.ContainsFunc(b, in(a))
}

// mirrorContactRoles mirrors briefRoles, the new roles of the worker's contact
// brief that binds userID, to that user's record. It may read the record, so
// call it before the first write.
func mirrorContactRoles(ctx context.Context, tx dal.ReadSession, params *dal4contactus.ContactWorkerParams, userID string, briefRoles []string) error {
	if !mirrorsRolesOf(params.ContactusSpaceWorkerParams, userID) {
		return nil
	}
	user, err := params.ReadUser(ctx, tx, userID)
	if err != nil {
		return fmt.Errorf("failed to read the user record of the contact's user: %w", err)
	}
	queueUserSpaceRoles(params.ContactusSpaceWorkerParams, params.Contact.ID, user, briefRoles)
	return nil
}

// mirrorRecreatedBriefs mirrors the roles of briefs re-created from their
// documents. It reads the user records together, so call it before the first
// write.
func mirrorRecreatedBriefs(ctx context.Context, tx dal.ReadSession, params *dal4contactus.ContactusSpaceWorkerParams, recreated []dal4contactus.ContactEntry) error {
	users := map[string]dbo4userus.UserEntry{} // by contact ID
	var records []dalrecord.Record
	for _, contact := range recreated {
		if userID := contact.Data.UserID; mirrorsRolesOf(params, userID) {
			user := dbo4userus.NewUserEntry(userID)
			users[contact.ID] = user
			records = append(records, user.Record)
		}
	}
	if len(records) == 0 {
		return nil
	}
	if err := tx.GetMulti(ctx, records); err != nil {
		return fmt.Errorf("failed to read the user records of the restored contacts' users: %w", err)
	}
	for _, contact := range recreated {
		if user, ok := users[contact.ID]; ok {
			queueUserSpaceRoles(params, contact.ID, user, contact.Data.Roles)
		}
	}
	return nil
}
