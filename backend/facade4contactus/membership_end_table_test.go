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
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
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
	// removesBrief: the route removes the contact's brief (it ends the
	// membership by status, or is remove_space_member); update_contact keeps
	// it, so the one-binding rule still sees the user.
	removesBrief bool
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
		}), true},
		"archive_contact": {memberAdmin, byCaller(func(ctx facade.ContextWithUser, contactID string) error {
			return ArchiveContact(ctx, archiveRequest(contactID))
		}), true},
		"delete_contact": {memberAdmin, byCaller(func(ctx facade.ContextWithUser, contactID string) error {
			return DeleteContact(ctx, archiveRequest(contactID))
		}), true},
		"set_contacts_status archived": {memberAdmin, byCaller(setStatus(dbmodels.StatusArchived)), true},
		"set_contacts_status deleted":  {memberAdmin, byCaller(setStatus(dbmodels.StatusDeleted)), true},
		"update_contact excluded": {memberAdmin,
			byCaller(updateRoles([]string{const4contactus.SpaceMemberRoleExcluded}, nil)), false},
		"update_contact ex-member": {memberAdmin,
			byCaller(updateRoles([]string{const4contactus.SpaceMemberRoleExMember}, nil)), false},
		// A user admitted by an admin invite holds [admin] alone; removing it
		// leaves no space role.
		"update_contact no space role left": {[]string{roleAdmin, "student"},
			byCaller(updateRoles(nil, []string{roleAdmin})), false},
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
	for _, role := range []string{"owner", "admin", "creator", "contributor"} {
		require.NotContains(t, roles, role, msgAndArgs...)
	}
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
						if brief := module.Data.Contacts[tableContactID]; route.removesBrief {
							require.Nil(t, brief, "the route removes the brief")
						} else {
							require.NotNil(t, brief, "the route keeps the brief")
							requireNoAuthorityRole(t, brief.Roles, "the brief keeps no authority")
						}
						require.NotContains(t, readSpaceUserIDs(t, db), tableUserID, "space.userIDs")
						require.NotContains(t, module.Data.UserIDs, tableUserID, "module userIDs")
						require.ElementsMatch(t, []string{roleGateOwnerUserID, roleGateMemberUserID}, readSpaceUserIDs(t, db))
						require.NotEqual(t, before.MembershipGeneration, after.MembershipGeneration, "the membership epoch rotates")
						require.NotEqual(t, before.BindingGeneration, after.BindingGeneration, "the binding epoch rotates")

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

// The invariants of user_binding.go, row by row, with the attacks of the
// round-5 review (Carbon B1-B4, M6; DeepSeek minor 1) as written. Each row
// seeds a newRemoveMemberFixture space (an owner, a plain member, an unbound
// contact), runs one call as one caller, and checks the outcome. A refused
// row must write nothing.

const (
	attackContributor, attackContributorContact = "contribuser", "contribc"
	attackCoHost                                = "cohostc"
)

type attackRow struct {
	name   string
	seed   func(t *testing.T, db dal.DB)
	caller string
	act    func(ctx facade.ContextWithUser) error
	// refused: the call must fail with facade.ErrForbidden and write nothing.
	refused bool
	check   func(t *testing.T, db dal.DB)
}

func memberOwner() []string {
	return []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner}
}

func memberAnd(roles ...string) []string {
	return append([]string{const4contactus.SpaceMemberRoleMember}, roles...)
}

// seedContributor adds a membership manager who is not elevated
// (contributor: canManageMembership, not HasElevatedSpaceMemberRole).
func seedContributor(t *testing.T, db dal.DB) {
	seedDrifted(t, db, []string{attackContributor}, driftedContact{id: attackContributorContact,
		docUser: attackContributor, briefUser: attackContributor, roles: memberAnd(const4contactus.SpaceMemberRoleContributor)})
}

// endAsOwner runs a membership-ending route as the space owner; it must
// succeed (the setup of a resurrection attack).
func endAsOwner(t *testing.T, db dal.DB, end func(ctx facade.ContextWithUser) error) {
	t.Helper()
	require.NoError(t, end(userCtx(facade.WithSneatDB(context.Background(), db), roleGateOwnerUserID)))
}

func renameContact(contactID string) func(ctx facade.ContextWithUser) error {
	return func(ctx facade.ContextWithUser) error {
		_, _, _, err := UpdateContact(ctx, dto4contactus.UpdateContactRequest{
			ContactRequest: dto4contactus.ContactRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ContactID: contactID},
			Names:          &person.NameFields{FirstName: "Renamed"},
		})
		return err
	}
}

func setRoles(contactID string, add, remove []string) func(ctx facade.ContextWithUser) error {
	return func(ctx facade.ContextWithUser) error {
		_, _, _, err := UpdateContact(ctx, setRolesRequest(contactID, add, remove))
		return err
	}
}

func setStatus(contactID, status string) func(ctx facade.ContextWithUser) error {
	return func(ctx facade.ContextWithUser) error {
		return SetContactsStatus(ctx, statusRequest(contactID, status))
	}
}

func removeMember(contactID string) func(ctx facade.ContextWithUser) error {
	return func(ctx facade.ContextWithUser) error { return RemoveSpaceMember(ctx, removeMemberRequest(contactID)) }
}

func archiveContact(contactID string) func(ctx facade.ContextWithUser) error {
	return func(ctx facade.ContextWithUser) error { return ArchiveContact(ctx, archiveRequest(contactID)) }
}

func deleteContact(contactID string) func(ctx facade.ContextWithUser) error {
	return func(ctx facade.ContextWithUser) error { return DeleteContact(ctx, archiveRequest(contactID)) }
}

func authorizeInvite(contactID string) func(ctx facade.ContextWithUser) error {
	return func(ctx facade.ContextWithUser) error {
		return dal4contactus.RunContactWorker(ctx, dto4contactus.ContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ContactID: contactID,
		}, func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams) error {
			if err := params.GetRecords(ctx, tx); err != nil {
				return err
			}
			return AuthorizeInviteToContact(params)
		})
	}
}

// requireNoAuthorityAnywhere: the contact holds no authority role on its
// document, nor on its brief when it has one.
func requireNoAuthorityAnywhere(contactID string) func(t *testing.T, db dal.DB) {
	return func(t *testing.T, db dal.DB) {
		requireNoAuthorityRole(t, readRoleGateContact(t, db, contactID).Data.Roles, "document of %s", contactID)
		if brief := readContactsModule(t, db).Data.Contacts[contactID]; brief != nil {
			requireNoAuthorityRole(t, brief.Roles, "brief of %s", contactID)
		}
	}
}

func requireListed(userID string, listed bool) func(t *testing.T, db dal.DB) {
	return func(t *testing.T, db dal.DB) {
		if listed {
			require.Contains(t, readSpaceUserIDs(t, db), userID)
			require.Contains(t, readContactusModuleUserIDs(t, db), userID)
		} else {
			require.NotContains(t, readSpaceUserIDs(t, db), userID)
			require.NotContains(t, readContactusModuleUserIDs(t, db), userID)
		}
	}
}

func checks(fs ...func(t *testing.T, db dal.DB)) func(t *testing.T, db dal.DB) {
	return func(t *testing.T, db dal.DB) {
		for _, f := range fs {
			f(t, db)
		}
	}
}

func attackRows() []attackRow {
	seedCoHost := func(t *testing.T, db dal.DB) {
		// An owner prepared an unbound contact for a prospective co-owner.
		seedDrifted(t, db, nil, driftedContact{id: attackCoHost, roles: memberOwner()})
	}
	var rows []attackRow
	// B1: ending an UNBOUND contact holding owner left owner on it, and a
	// plain member reactivated it, owner brief and all.
	for endName, end := range map[string]func(string) func(facade.ContextWithUser) error{
		"delete_contact":               deleteContact,
		"archive_contact":              archiveContact,
		"set_contacts_status deleted":  func(id string) func(facade.ContextWithUser) error { return setStatus(id, dbmodels.StatusDeleted) },
		"set_contacts_status archived": func(id string) func(facade.ContextWithUser) error { return setStatus(id, dbmodels.StatusArchived) },
	} {
		rows = append(rows, attackRow{
			name: "B1 " + endName + " of an unbound owner contact, then a plain member reactivates it",
			seed: func(t *testing.T, db dal.DB) {
				seedCoHost(t, db)
				endAsOwner(t, db, end(attackCoHost))
				requireNoAuthorityAnywhere(attackCoHost)(t, db)
			},
			caller: roleGateMemberUserID, act: setStatus(attackCoHost, dbmodels.StatusActive), refused: true,
			check: checks(requireNoAuthorityAnywhere(attackCoHost), func(t *testing.T, db dal.DB) {
				require.False(t, readModuleBrief(t, db, attackCoHost), "no brief comes back")
			}),
		})
	}
	rows = append(rows,
		attackRow{
			name: "B1 remove_space_member of an unbound owner contact, then a plain member rebuilds its brief",
			seed: func(t *testing.T, db dal.DB) {
				seedCoHost(t, db)
				endAsOwner(t, db, removeMember(attackCoHost))
				requireNoAuthorityAnywhere(attackCoHost)(t, db)
			},
			caller: roleGateMemberUserID, act: renameContact(attackCoHost), refused: true,
			check: func(t *testing.T, db dal.DB) { require.False(t, readModuleBrief(t, db, attackCoHost)) },
		},
		attackRow{
			name: "B1 a contributor reactivates a deleted (pre-PR) admin contact",
			seed: func(t *testing.T, db dal.DB) {
				seedContributor(t, db)
				seedDrifted(t, db, nil, driftedContact{id: "exadminc", docUser: "exadmin", roles: memberAnd(roleAdmin),
					status: dbmodels.StatusDeleted, noBrief: true})
			},
			caller: attackContributor, act: setStatus("exadminc", dbmodels.StatusActive), refused: true,
			check: func(t *testing.T, db dal.DB) { require.False(t, readModuleBrief(t, db, "exadminc")) },
		},
		attackRow{
			name: "B1 a contributor rebuilds the brief of a removed (pre-PR) admin contact",
			seed: func(t *testing.T, db dal.DB) {
				seedContributor(t, db)
				seedDrifted(t, db, nil, driftedContact{id: "exadminc", docUser: "exadmin", roles: []string{roleAdmin}, noBrief: true})
			},
			caller: attackContributor, act: renameContact("exadminc"), refused: true,
			check: func(t *testing.T, db dal.DB) { require.False(t, readModuleBrief(t, db, "exadminc")) },
		},
		attackRow{
			name:   "B1 the owner may reactivate what the owner ended",
			seed:   func(t *testing.T, db dal.DB) { seedCoHost(t, db); endAsOwner(t, db, deleteContact(attackCoHost)) },
			caller: roleGateOwnerUserID, act: setStatus(attackCoHost, dbmodels.StatusActive),
			check: func(t *testing.T, db dal.DB) { require.True(t, readModuleBrief(t, db, attackCoHost)) },
		},
		// B2.1: a plain member reversed a manager's exclusion of an unbound
		// contact.
		attackRow{
			name: "B2.1 a plain member removes excluded from an unbound contact",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: "exc", roles: memberAnd(const4contactus.SpaceMemberRoleExcluded)})
			},
			caller: roleGateMemberUserID, act: setRoles("exc", nil, []string{const4contactus.SpaceMemberRoleExcluded}), refused: true,
		},
		attackRow{
			name: "B2.1 a plain member removes ex-member from an unbound contact",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: "exc", roles: memberAnd(const4contactus.SpaceMemberRoleExMember)})
			},
			caller: roleGateMemberUserID, act: setRoles("exc", nil, []string{const4contactus.SpaceMemberRoleExMember}), refused: true,
		},
		attackRow{
			name: "B2.1 a manager removes excluded from an unbound contact",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: "exc", roles: memberAnd(const4contactus.SpaceMemberRoleExcluded)})
			},
			caller: roleGateOwnerUserID, act: setRoles("exc", nil, []string{const4contactus.SpaceMemberRoleExcluded}),
			check: func(t *testing.T, db dal.DB) {
				require.NotContains(t, readRoleGateContact(t, db, "exc").Data.Roles, const4contactus.SpaceMemberRoleExcluded)
			},
		},
		// B2.2: the evicted user, still listed (old data or a system space),
		// reverses their own eviction.
		attackRow{
			name: "B2.2 an excluded user removes excluded from their own contact",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"selfex"}, driftedContact{id: "selfexc", docUser: "selfex", briefUser: "selfex",
					roles: memberAnd(const4contactus.SpaceMemberRoleExcluded)})
			},
			caller: "selfex", act: setRoles("selfexc", nil, []string{const4contactus.SpaceMemberRoleExcluded}), refused: true,
		},
		attackRow{
			name: "B2.2 an ex-member removes ex-member from their own contact",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"selfex"}, driftedContact{id: "selfexc", docUser: "selfex", briefUser: "selfex",
					roles: memberAnd(const4contactus.SpaceMemberRoleExMember)})
			},
			caller: "selfex", act: setRoles("selfexc", nil, []string{const4contactus.SpaceMemberRoleExMember}), refused: true,
		},
		attackRow{
			name: "B2.2 an excluded admin (pre-PR) removes another member",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"exadm"}, driftedContact{id: "exadmc", docUser: "exadm", briefUser: "exadm",
					roles: memberAnd(roleAdmin, const4contactus.SpaceMemberRoleExcluded)})
			},
			caller: "exadm", act: removeMember(roleGateMemberContactID), refused: true,
			check: requireListed(roleGateMemberUserID, true),
		},
		// B2.3: a spectator promotes themselves.
		attackRow{
			name: "B2.3 a spectator adds member to their own contact",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"spect"}, driftedContact{id: "spectc", docUser: "spect", briefUser: "spect",
					roles: []string{const4contactus.SpaceMemberRoleSpectator}})
			},
			caller: "spect", act: setRoles("spectc", []string{const4contactus.SpaceMemberRoleMember}, nil), refused: true,
		},
		attackRow{
			name: "B2.3 a spectator adds adult to their own contact",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"spect"}, driftedContact{id: "spectc", docUser: "spect", briefUser: "spect",
					roles: []string{const4contactus.SpaceMemberRoleSpectator}})
			},
			caller: "spect", act: setRoles("spectc", []string{const4contactus.SpaceMemberRoleAdult}, nil), refused: true,
		},
		attackRow{
			name: "B2.3 a product role is not Space membership: a user still writes it onto their own contact",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"spect"}, driftedContact{id: "spectc", docUser: "spect", briefUser: "spect",
					roles: []string{const4contactus.SpaceMemberRoleSpectator}})
			},
			caller: "spect", act: setRoles("spectc", []string{"group:7a"}, nil),
			check: func(t *testing.T, db dal.DB) {
				require.Contains(t, readRoleGateContact(t, db, "spectc").Data.Roles, "group:7a")
			},
		},
		attackRow{
			name: "B2.3 a user may still end their own membership (adds excluded)",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"spect"}, driftedContact{id: "spectc", docUser: "spect", briefUser: "spect",
					roles: []string{const4contactus.SpaceMemberRoleSpectator}})
			},
			caller: "spect", act: setRoles("spectc", []string{const4contactus.SpaceMemberRoleExcluded}, nil),
			check: requireListed("spect", false),
		},
	)
	// B3.1: a split binding (document = splitdoc, a plain member; brief =
	// splitbrief, holding owner) let splitdoc end splitbrief's membership.
	seedSplit := func(t *testing.T, db dal.DB) {
		seedDrifted(t, db, []string{"splitdoc", "splitbrief"}, driftedContact{id: "splitc", docUser: "splitdoc", briefUser: "splitbrief",
			roles: memberOwner()})
	}
	for name, act := range map[string]func(ctx facade.ContextWithUser) error{
		"remove_space_member":         removeMember("splitc"),
		"archive_contact":             archiveContact("splitc"),
		"delete_contact":              deleteContact("splitc"),
		"set_contacts_status deleted": setStatus("splitc", dbmodels.StatusDeleted),
		"update_contact excluded":     setRoles("splitc", []string{const4contactus.SpaceMemberRoleExcluded}, nil),
	} {
		rows = append(rows, attackRow{
			name: "B3.1 the document's user of a split binding runs " + name, seed: seedSplit,
			caller: "splitdoc", act: act, refused: true,
			check: checks(requireListed("splitbrief", true), func(t *testing.T, db dal.DB) {
				require.Contains(t, readRoleGateContact(t, db, "splitc").Data.Roles, const4contactus.SpaceMemberRoleOwner)
			}),
		})
	}
	rows = append(rows,
		attackRow{
			name: "B3.2 a manager ending a split binding revokes both users", seed: seedSplit,
			caller: roleGateOwnerUserID, act: removeMember("splitc"),
			check: checks(requireListed("splitdoc", false), requireListed("splitbrief", false)),
		},
		// B4: invites onto a contact that is not active (a leftover brief).
		attackRow{
			name: "B4 a plain member invites onto an archived contact with a leftover brief",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: "leftc", roles: memberAnd(), status: dbmodels.StatusArchived})
			},
			caller: roleGateMemberUserID, act: authorizeInvite("leftc"), refused: true,
		},
		attackRow{
			name: "B4 a manager invites onto a deleted contact with a leftover brief",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: "leftc", roles: memberAnd(), status: dbmodels.StatusDeleted})
			},
			caller: roleGateOwnerUserID, act: authorizeInvite("leftc"), refused: true,
		},
		attackRow{
			name: "B3 a plain member invites onto a split contact naming them on one copy",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: "splitinv", docUser: roleGateMemberUserID, briefUser: "someoneelse", roles: memberAnd()})
			},
			caller: roleGateMemberUserID, act: authorizeInvite("splitinv"), refused: true,
		},
		// M6.1: the user's other contact holds excluded on its brief only.
		attackRow{
			name: "M6.1 the other contact holds excluded on its brief only: the user loses access",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"m61"},
					driftedContact{id: "m61end", docUser: "m61", briefUser: "m61", roles: memberAnd()},
					driftedContact{id: "m61other", docUser: "m61", briefUser: "m61", roles: memberAnd(),
						briefRoles: memberAnd(const4contactus.SpaceMemberRoleExcluded)})
			},
			caller: roleGateOwnerUserID, act: removeMember("m61end"), check: requireListed("m61", false),
		},
		// M6.2: the live contact is bound by its document only; its brief
		// names nobody, so no brief-based gate sees it as the user's.
		attackRow{
			name: "M6.2 the other contact is bound by its document only: the user loses access",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"m62"},
					driftedContact{id: "m62stale", docUser: "m62", briefUser: "m62", roles: memberAnd()},
					driftedContact{id: "m62live", docUser: "m62", roles: memberOwner()})
			},
			caller: roleGateOwnerUserID, act: removeMember("m62stale"), check: requireListed("m62", false),
		},
		// The gap under decision (a) (Fable review round 5): the user's own
		// brief of the space points at the live document-only contact, so
		// the membership was never the stale duplicate's; ending the
		// duplicate keeps the user and their user brief.
		attackRow{
			name: "M6.2 the user brief points at the document-only live contact: the user keeps access and their user brief",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"m62"},
					driftedContact{id: "m62stale", docUser: "m62", briefUser: "m62", roles: memberAnd()},
					driftedContact{id: "m62live", docUser: "m62", roles: memberOwner()})
				seedUserRecord(t, db, "m62", "m62live")
			},
			caller: roleGateOwnerUserID, act: removeMember("m62stale"),
			check: checks(requireListed("m62", true), func(t *testing.T, db dal.DB) {
				brief := readUserRecord(t, db, "m62").Data.GetUserSpaceInfoByID(testSpaceID)
				require.NotNil(t, brief, "the user brief stays")
				require.Equal(t, "m62live", brief.UserContactID)
				require.Equal(t, []string{const4contactus.SpaceMemberRoleMember}, brief.Roles)
			}),
		},
		// M6.3: the user keeps access through c2, so their user brief, which
		// pointed at c1, now points at c2.
		attackRow{
			name: "M6.3 ending the contact the user brief points at repoints it to the surviving one",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"m63"},
					driftedContact{id: "m63a", docUser: "m63", briefUser: "m63", roles: memberAnd()},
					driftedContact{id: "m63b", docUser: "m63", briefUser: "m63", roles: memberAnd()})
				seedUserRecord(t, db, "m63", "m63a")
			},
			caller: roleGateOwnerUserID, act: removeMember("m63a"),
			check: checks(requireListed("m63", true), func(t *testing.T, db dal.DB) {
				user := readUserRecord(t, db, "m63")
				brief := user.Data.GetUserSpaceInfoByID(testSpaceID)
				require.NotNil(t, brief, "the user keeps their brief of the space")
				require.Equal(t, "m63b", brief.UserContactID)
				require.Equal(t, []string{const4contactus.SpaceMemberRoleMember}, brief.Roles)
				require.Contains(t, user.Data.SpaceIDs, string(testSpaceID))
				require.NoError(t, user.Data.Validate())
			}),
		},
		// DeepSeek minor 1: the other contact holds its space role on the
		// brief only.
		attackRow{
			name: "DS1 the other contact holds its space role on the brief only: the user keeps access",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"d1"},
					driftedContact{id: "d1end", docUser: "d1", briefUser: "d1", roles: memberAnd()},
					driftedContact{id: "d1other", docUser: "d1", briefUser: "d1", roles: []string{"student"}, briefRoles: memberAnd()})
			},
			caller: roleGateOwnerUserID, act: removeMember("d1end"), check: requireListed("d1", true),
		},
	)
	return append(append(rows, driftAttackRows()...), round7AttackRows()...)
}

// driftAttackRows (Fable review round 5, blocker 1 and minor 3): the copies
// of a contact's roles differ (BRIEF_ROLES_DRIFT, old data), bound and
// unbound. A role the request did not name never moves between copies, and a
// change is classified by what every copy holds.
func driftAttackRows() []attackRow {
	excluded, product := const4contactus.SpaceMemberRoleExcluded, []string{"group:7a"}
	briefExcluded := func(user string) func(t *testing.T, db dal.DB) {
		return func(t *testing.T, db dal.DB) {
			var listed []string
			if user != "" {
				listed = []string{user}
			}
			seedDrifted(t, db, listed, driftedContact{id: "driftc", docUser: user, briefUser: user,
				roles: memberAnd(roleAdmin), briefRoles: memberAnd(roleAdmin, excluded)})
			if user != "" {
				seedUserRecord(t, db, user, "driftc")
			}
		}
	}
	documentAdmin := func(user string) func(t *testing.T, db dal.DB) {
		return func(t *testing.T, db dal.DB) {
			var listed []string
			if user != "" {
				listed = []string{user}
			}
			seedDrifted(t, db, listed, driftedContact{id: "driftc", docUser: user, briefUser: user,
				roles: memberAnd(roleAdmin), briefRoles: memberAnd()})
			if user != "" {
				seedUserRecord(t, db, user, "driftc")
			}
		}
	}
	briefKeepsExcluded := func(t *testing.T, db dal.DB) {
		require.Contains(t, readContactsModule(t, db).Data.Contacts["driftc"].Roles, excluded, "the brief keeps excluded")
		requireNoAuthorityAnywhere("driftc")(t, db)
	}
	briefGainsNoAdmin := func(user string) func(t *testing.T, db dal.DB) {
		return func(t *testing.T, db dal.DB) {
			require.NotContains(t, readContactsModule(t, db).Data.Contacts["driftc"].Roles, roleAdmin, "the brief gains no admin")
			require.Contains(t, readContactsModule(t, db).Data.Contacts["driftc"].Roles, "group:7a")
			if user != "" {
				require.Equal(t, []string{const4contactus.SpaceMemberRoleMember}, readUserRecord(t, db, user).Data.GetUserSpaceInfoByID(testSpaceID).Roles,
					"the user brief gains no admin")
			}
		}
	}
	return []attackRow{
		{
			name: "R6 brief-only excluded, bound: the evicted user adds a product role; excluded stays and the end takes effect",
			seed: briefExcluded("drift"), caller: "drift", act: setRoles("driftc", product, nil),
			check: checks(briefKeepsExcluded, requireListed("drift", false)),
		},
		{
			name: "R6 brief-only excluded, bound: the evicted user removes excluded (the brief copy)",
			seed: briefExcluded("drift"), caller: "drift", act: setRoles("driftc", nil, []string{excluded}), refused: true,
		},
		{
			name: "R6 brief-only excluded, unbound: a plain member adds a product role; excluded stays",
			seed: briefExcluded(""), caller: roleGateMemberUserID, act: setRoles("driftc", product, nil), refused: true,
			check: func(t *testing.T, db dal.DB) {
				require.Contains(t, readContactsModule(t, db).Data.Contacts["driftc"].Roles, excluded)
			},
		},
		{
			name: "R6 brief-only excluded, unbound: the owner adds a product role; excluded stays, admin stripped",
			seed: briefExcluded(""), caller: roleGateOwnerUserID, act: setRoles("driftc", product, nil),
			check: briefKeepsExcluded,
		},
		{
			name: "R6 brief-only excluded, unbound: a plain member removes excluded (the brief copy)",
			seed: briefExcluded(""), caller: roleGateMemberUserID, act: setRoles("driftc", nil, []string{excluded}), refused: true,
		},
		{
			name: "R6 document-only admin, bound: the user adds a product role; neither the brief nor the user brief gains admin",
			seed: documentAdmin("drift"), caller: "drift", act: setRoles("driftc", product, nil),
			check: checks(briefGainsNoAdmin("drift"), requireListed("drift", true)),
		},
		{
			name: "R6 document-only admin, unbound: a plain member adds a product role; the brief gains no admin",
			seed: documentAdmin(""), caller: roleGateMemberUserID, act: setRoles("driftc", product, nil),
			check: briefGainsNoAdmin(""),
		},
		{
			name: "R6 document-only spectator, bound: adding it is raising for the brief that lacks it",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"drift"}, driftedContact{id: "driftc", docUser: "drift", briefUser: "drift",
					roles: memberAnd(const4contactus.SpaceMemberRoleSpectator), briefRoles: memberAnd()})
				seedUserRecord(t, db, "drift", "driftc")
			},
			caller: "drift", act: setRoles("driftc", []string{const4contactus.SpaceMemberRoleSpectator}, nil), refused: true,
		},
		{
			name: "R6 user-brief drift: adding a role both contact copies hold is raising for the user brief that lacks it",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"drift"}, driftedContact{id: "driftc", docUser: "drift", briefUser: "drift",
					roles: memberAnd(const4contactus.SpaceMemberRoleAdult)})
				seedUserRecord(t, db, "drift", "driftc")
			},
			caller: "drift", act: setRoles("driftc", []string{const4contactus.SpaceMemberRoleAdult}, nil), refused: true,
			check: func(t *testing.T, db dal.DB) {
				require.Equal(t, []string{const4contactus.SpaceMemberRoleMember}, readUserRecord(t, db, "drift").Data.GetUserSpaceInfoByID(testSpaceID).Roles)
			},
		},
		// Minor 3: ending an UNBOUND contact through update_contact strips its
		// authority roles too, and so needs a membership manager.
		{
			name: "R6 the owner adds excluded to an unbound owner contact: owner leaves both copies",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: attackCoHost, roles: memberOwner()})
			},
			caller: roleGateOwnerUserID, act: setRoles(attackCoHost, []string{excluded}, nil),
			check: requireNoAuthorityAnywhere(attackCoHost),
		},
		{
			name: "R6 the owner adds ex-member to an unbound admin contact: admin leaves both copies",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: attackCoHost, roles: memberAnd(roleAdmin)})
			},
			caller: roleGateOwnerUserID, act: setRoles(attackCoHost, []string{const4contactus.SpaceMemberRoleExMember}, nil),
			check: requireNoAuthorityAnywhere(attackCoHost),
		},
		{
			name: "R6 the owner removes the last space role of an unbound contact holding contributor: contributor leaves",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: attackCoHost, roles: []string{const4contactus.SpaceMemberRoleSpectator, "student"},
					briefRoles: []string{const4contactus.SpaceMemberRoleSpectator, const4contactus.SpaceMemberRoleContributor}})
			},
			caller: roleGateOwnerUserID, act: setRoles(attackCoHost, nil, []string{const4contactus.SpaceMemberRoleSpectator}),
			check: requireNoAuthorityAnywhere(attackCoHost),
		},
		// Blocker 2, defence in depth: an invite onto a contact holding an
		// authority-conferring role needs an elevated caller.
		{
			name: "R6 a plain member invites onto an unbound owner contact",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: attackCoHost, roles: memberOwner()})
			},
			caller: roleGateMemberUserID, act: authorizeInvite(attackCoHost), refused: true,
		},
		{
			name: "R6 a contributor invites onto an unbound contact holding contributor on its brief only",
			seed: func(t *testing.T, db dal.DB) {
				seedContributor(t, db)
				seedDrifted(t, db, nil, driftedContact{id: attackCoHost, roles: memberAnd(),
					briefRoles: memberAnd(const4contactus.SpaceMemberRoleContributor)})
			},
			caller: attackContributor, act: authorizeInvite(attackCoHost), refused: true,
		},
		{
			name: "R6 the owner invites onto an unbound owner contact",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: attackCoHost, roles: memberOwner()})
			},
			caller: roleGateOwnerUserID, act: authorizeInvite(attackCoHost),
		},
		{
			name: "R6 the owner removes a role the user brief never held: the user brief is left as it is",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"drift"}, driftedContact{id: "driftc", docUser: "drift", briefUser: "drift",
					roles: memberAnd(const4contactus.SpaceMemberRoleSpectator)})
				seedUserRecord(t, db, "drift", "driftc")
			},
			caller: roleGateOwnerUserID, act: setRoles("driftc", nil, []string{const4contactus.SpaceMemberRoleSpectator}),
			check: func(t *testing.T, db dal.DB) {
				require.Equal(t, memberAnd(), readRoleGateContact(t, db, "driftc").Data.Roles)
				require.Equal(t, memberAnd(), readUserRecord(t, db, "drift").Data.GetUserSpaceInfoByID(testSpaceID).Roles)
			},
		},
		{
			name: "R6 a plain member adds excluded to an unbound owner contact",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: attackCoHost, roles: memberOwner()})
			},
			caller: roleGateMemberUserID, act: setRoles(attackCoHost, []string{excluded}, nil), refused: true,
			check: func(t *testing.T, db dal.DB) {
				require.Contains(t, readRoleGateContact(t, db, attackCoHost).Data.Roles, const4contactus.SpaceMemberRoleOwner)
			},
		},
	}
}

func TestMembershipInvariants_AttackRows(t *testing.T) {
	for _, row := range attackRows() {
		t.Run(row.name, func(t *testing.T) {
			_, db := newRemoveMemberFixture(t)
			if row.seed != nil {
				row.seed(t, db)
			}
			if row.refused {
				writes := new(int)
				ctx := facade.WithSneatDB(context.Background(), writeCountingDB{DB: db, writes: writes})
				err := row.act(userCtx(ctx, row.caller))
				require.ErrorIs(t, err, facade.ErrForbidden)
				require.Zero(t, *writes, "a refused call writes nothing")
			} else {
				require.NoError(t, row.act(userCtx(withCheckingDB(t, db, true), row.caller)))
			}
			if row.check != nil {
				row.check(t, db)
			}
		})
	}
}
