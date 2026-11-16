package facade4contactus

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// The regression net for the root cause of three review rounds: "which user
// is this contact bound to" and "is the caller this contact's user" were
// answered in several places from different copies (the document's userID,
// the brief's, the user record), and the routes that end a membership each
// had their own copy of the logic. Every membership-ending route must leave
// the SAME post-state whichever copy carries the binding and whatever state
// the bound user's own record is in.

const tableUserID, tableContactID = "tableuser", "tablecontact"

// tableBinding is where the target contact's binding to tableUserID is
// stored.
type tableBinding struct{ onDocument, onBrief bool }

var tableBindings = map[string]tableBinding{
	"bound on document and brief": {onDocument: true, onBrief: true},
	"bound on document only":      {onDocument: true},
	"bound on brief only":         {onBrief: true},
}

// tableUserState is the state of users/{tableUserID}.
type tableUserState int

const (
	tableUserWithBrief tableUserState = iota
	tableUserWithoutBrief
	tableUserMissing
)

var tableUserStates = map[string]tableUserState{
	"user record has the space brief": tableUserWithBrief,
	"user record has no space brief":  tableUserWithoutBrief,
	"user record missing":             tableUserMissing,
}

var tableCallers = map[string]string{
	"plain member": roleGateMemberUserID,
	"manager":      roleGateOwnerUserID,
	"bound user":   tableUserID,
}

// tableRoute is one membership-ending route, with the roles its target is
// seeded with.
type tableRoute struct {
	roles []string
	run   func(ctx context.Context, callerUserID, contactID string) error
}

func tableRoutes() map[string]tableRoute {
	memberAdmin := []string{const4contactus.SpaceMemberRoleMember, roleAdmin}
	byCaller := func(route func(ctx facade.ContextWithUser, contactID string) error) func(ctx context.Context, callerUserID, contactID string) error {
		return func(ctx context.Context, callerUserID, contactID string) error {
			return route(userCtx(ctx, callerUserID), contactID)
		}
	}
	updateRoles := func(add, remove []string) func(ctx facade.ContextWithUser, contactID string) error {
		return func(ctx facade.ContextWithUser, contactID string) error {
			_, _, _, err := UpdateContact(ctx, setRolesRequest(contactID, add, remove))
			return err
		}
	}
	setStatus := func(status string) func(ctx facade.ContextWithUser, contactID string) error {
		return func(ctx facade.ContextWithUser, contactID string) error {
			return SetContactsStatus(ctx, statusRequest(contactID, status))
		}
	}
	return map[string]tableRoute{
		"remove_space_member": {memberAdmin, byCaller(func(ctx facade.ContextWithUser, contactID string) error {
			return RemoveSpaceMember(ctx, removeMemberRequest(contactID))
		})},
		"archive_contact": {memberAdmin, byCaller(func(ctx facade.ContextWithUser, contactID string) error {
			return ArchiveContact(ctx, archiveRequest(contactID))
		})},
		"delete_contact": {memberAdmin, byCaller(func(ctx facade.ContextWithUser, contactID string) error {
			return DeleteContact(ctx, archiveRequest(contactID))
		})},
		"set_contacts_status archived": {memberAdmin, byCaller(setStatus(dbmodels.StatusArchived))},
		"set_contacts_status deleted":  {memberAdmin, byCaller(setStatus(dbmodels.StatusDeleted))},
		"update_contact excluded": {memberAdmin,
			byCaller(updateRoles([]string{const4contactus.SpaceMemberRoleExcluded}, nil))},
		"update_contact ex-member": {memberAdmin,
			byCaller(updateRoles([]string{const4contactus.SpaceMemberRoleExMember}, nil))},
		// A user admitted by an admin invite holds [admin] alone; removing it
		// leaves no space role.
		"update_contact no space role left": {[]string{roleAdmin, "student"},
			byCaller(updateRoles(nil, []string{roleAdmin}))},
	}
}

// seedTableTarget adds to a newRemoveMemberFixture space the contact
// tableContactID holding roles, bound to tableUserID as binding says, with
// tableUserID listed in space.userIDs and the module's userIDs, and the user
// record in the given state.
func seedTableTarget(t *testing.T, db dal.DB, binding tableBinding, userState tableUserState, roles []string) {
	t.Helper()
	contact := dal4contactus.NewContactEntry(testSpaceID, tableContactID)
	contact.Data.Type = briefs4contactus.ContactTypePerson
	contact.Data.Gender = dbmodels.GenderUnknown
	contact.Data.AgeGroup = dbmodels.AgeGroupAdult
	contact.Data.Names = &person.NameFields{FirstName: "Target"}
	contact.Data.Roles = slices.Clone(roles)
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.CreatedAt, contact.Data.CreatedBy = time.Now(), roleGateOwnerUserID
	contact.Data.CountryID = with.UnknownCountryID
	contact.Data.RotateAuthorityGenerations()
	brief := contact.Data.ContactBrief
	brief.Roles = slices.Clone(roles)
	if binding.onDocument {
		contact.Data.UserID, contact.Data.Joined = tableUserID, true
	}
	if binding.onBrief {
		brief.UserID, brief.Joined = tableUserID, true
	}
	require.NoError(t, contact.Data.Validate())

	records := []record.Record{contact.Record}
	if userState != tableUserMissing {
		user := dbo4userus.NewUserEntry(tableUserID)
		user.Data.Type = briefs4contactus.ContactTypePerson
		user.Data.Gender = dbmodels.GenderUnknown
		user.Data.AgeGroup = dbmodels.AgeGroupAdult
		user.Data.Names = &person.NameFields{FirstName: "Target"}
		user.Data.Status = dbmodels.StatusActive
		user.Data.CountryID = with.UnknownCountryID
		user.Data.Created = dbmodels.CreatedInfo{Client: dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"}}
		if userState == tableUserWithBrief {
			user.Data.Spaces = map[string]*dbo4userus.UserSpaceBrief{string(testSpaceID): {
				SpaceBrief:    dbo4spaceus.SpaceBrief{Type: coretypes.SpaceTypeGroup, Status: dbmodels.StatusActive},
				UserContactID: tableContactID,
				Roles:         userSpaceRolesOf(roles),
			}}
			user.Data.SpaceIDs = []string{string(testSpaceID)}
		}
		require.NoError(t, user.Data.Validate())
		records = append(records, user.Record)
	}
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		space := dbo4spaceus.NewSpaceEntry(testSpaceID)
		module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
		if err := tx.GetMulti(ctx, []record.Record{space.Record, module.Record}); err != nil {
			return err
		}
		if err := tx.InsertMulti(ctx, records); err != nil {
			return err
		}
		if err := tx.Update(ctx, space.Key, []update.Update{
			update.ByFieldName("userIDs", append(space.Data.UserIDs, tableUserID)),
		}); err != nil {
			return err
		}
		return tx.Update(ctx, module.Key, []update.Update{
			update.ByFieldName("userIDs", append(module.Data.UserIDs, tableUserID)),
			update.ByFieldPath(update.FieldPath{"contacts", tableContactID}, &brief),
		})
	}))
}

// readTableUser reads users/{tableUserID}; nil when it does not exist.
func readTableUser(t *testing.T, db dal.DB) *dbo4userus.UserEntry {
	t.Helper()
	user := dbo4userus.NewUserEntry(tableUserID)
	if err := db.Get(context.Background(), user.Record); err != nil {
		require.True(t, record.IsNotFound(err), "read user: %v", err)
		return nil
	}
	return &user
}

// requireNoAuthorityRole asserts roles hold no authority-conferring role.
func requireNoAuthorityRole(t *testing.T, roles []string, msgAndArgs ...any) {
	t.Helper()
	require.Equal(t, withoutAuthorityRoles(roles), roles, msgAndArgs...)
}

func TestEndMembership_EveryRouteLeavesTheSamePostState(t *testing.T) {
	for routeName, route := range tableRoutes() {
		for bindingName, binding := range tableBindings {
			for userStateName, userState := range tableUserStates {
				for callerName, callerUserID := range tableCallers {
					t.Run(routeName+"/"+bindingName+"/"+userStateName+"/"+callerName, func(t *testing.T) {
						_, db := newRemoveMemberFixture(t)
						seedTableTarget(t, db, binding, userState, route.roles)
						before := readRoleGateContact(t, db, tableContactID).Data.ContactBase
						userBefore := readTableUser(t, db)

						if callerUserID == roleGateMemberUserID {
							writes := new(int)
							ctx := facade.WithSneatDB(context.Background(), writeCountingDB{DB: db, writes: writes})
							err := route.run(ctx, callerUserID, tableContactID)
							require.ErrorIs(t, err, facade.ErrForbidden)
							require.Zero(t, *writes, "a refused membership end writes nothing")
							require.Contains(t, readSpaceUserIDs(t, db), tableUserID)
							return
						}

						ctx := withCheckingDB(t, db, true)
						require.NoError(t, route.run(ctx, callerUserID, tableContactID))

						after := readRoleGateContact(t, db, tableContactID).Data.ContactBase
						requireNoAuthorityRole(t, after.Roles, "the contact document keeps no authority")
						module := readContactsModule(t, db)
						if brief := module.Data.Contacts[tableContactID]; brief != nil {
							requireNoAuthorityRole(t, brief.Roles, "the brief keeps no authority")
						}
						require.NotContains(t, readSpaceUserIDs(t, db), tableUserID, "space.userIDs")
						require.NotContains(t, module.Data.UserIDs, tableUserID, "module userIDs")
						require.ElementsMatch(t, []string{roleGateOwnerUserID, roleGateMemberUserID}, readSpaceUserIDs(t, db))
						require.NotEqual(t, before.MembershipGeneration, after.MembershipGeneration, "the epoch rotates")

						userAfter := readTableUser(t, db)
						switch userState {
						case tableUserMissing:
							require.Nil(t, userAfter, "a missing user record is not created")
						case tableUserWithoutBrief:
							require.Equal(t, userBefore.Data.Spaces, userAfter.Data.Spaces, "a briefless user record is untouched")
						default:
							require.Nil(t, userAfter.Data.Spaces[string(testSpaceID)], "the user's space brief is gone")
							require.NotContains(t, userAfter.Data.SpaceIDs, string(testSpaceID))
							require.NoError(t, userAfter.Data.Validate())
						}
					})
				}
			}
		}
	}
}
