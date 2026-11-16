package facade4contactus

import (
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
)

// round7AttackRows (Fable review round 6, rows of TestMembershipInvariants_AttackRows):
//   - a drift row for EVERY route that writes roles -- self-join, manager
//     ensure, create, reactivate, brief rebuild -- in which the copies of a
//     contact's roles differ, and no role moves from one copy to another;
//   - never-member rows: a bound customer, a product-only contact, an outside
//     co-host (bound, active, briefed, no Space role, not listed), which no
//     product-role or customer write marks ex-member; a manager may remove
//     ex-member alone from such a co-host;
//   - the ending of an unbound authority contact needs a manager on every
//     route (minor 5).
func round7AttackRows() []attackRow {
	product, customer, exMember := []string{"group:7a"}, const4contactus.SpaceMemberRoleCustomer, const4contactus.SpaceMemberRoleExMember
	documentAdmin := func(listed bool) func(t *testing.T, db dal.DB) {
		return func(t *testing.T, db dal.DB) {
			var users []string
			if listed {
				users = []string{"drift"}
			}
			seedDrifted(t, db, users, driftedContact{id: "driftc", docUser: "drift", briefUser: "drift",
				roles: memberAnd(roleAdmin), briefRoles: memberAnd()})
			if listed {
				seedUserRecord(t, db, "drift", "driftc")
			} else {
				seedOutsideUser(t, db, "drift")
			}
		}
	}
	userBriefIs := func(userID string, roles ...string) func(t *testing.T, db dal.DB) {
		return func(t *testing.T, db dal.DB) {
			require.Equal(t, roles, userBriefRolesOf(t, db, userID), "the user brief of %s", userID)
		}
	}
	briefIs := func(contactID string, roles ...string) func(t *testing.T, db dal.DB) {
		return func(t *testing.T, db dal.DB) {
			requireRoles(t, roles, readContactsModule(t, db).Data.Contacts[contactID].Roles, "the brief of %s", contactID)
		}
	}
	documentIs := func(contactID string, roles ...string) func(t *testing.T, db dal.DB) {
		return func(t *testing.T, db dal.DB) {
			requireRoles(t, roles, readRoleGateContact(t, db, contactID).Data.Roles, "the document of %s", contactID)
		}
	}
	resolves := func(contactID, userID string) func(t *testing.T, db dal.DB) {
		return func(t *testing.T, db dal.DB) { require.Equal(t, userID, resolvedUserOf(t, db, contactID)) }
	}
	// An outside co-host: bound to a user who is not a member, active,
	// briefed, holding roles (none by default), not listed.
	coHost := func(roles ...string) func(t *testing.T, db dal.DB) {
		return func(t *testing.T, db dal.DB) {
			seedDrifted(t, db, nil, driftedContact{id: "outc", docUser: "outsider", briefUser: "outsider", roles: roles})
			seedOutsideUser(t, db, "outsider")
		}
	}
	unboundOwner := func(t *testing.T, db dal.DB) {
		seedDrifted(t, db, nil, driftedContact{id: attackCoHost, roles: memberOwner()})
		seedOutsideUser(t, db, "accomplice")
	}
	createWithRoles := func(roles ...string) func(ctx facade.ContextWithUser) error {
		return func(ctx facade.ContextWithUser) error {
			request := createContactRequestWithRoles(roles...)
			request.ContactID = "createdc"
			_, err := CreateContact(ctx, false, request)
			return err
		}
	}
	return []attackRow{
		// Self-join (blocker 1).
		{
			name: "R7 self-join, document-only admin: the user brief gains no admin",
			seed: documentAdmin(true), caller: "drift", act: selfJoin("driftc", "drift"),
			check: checks(userBriefIs("drift", const4contactus.SpaceMemberRoleMember), briefIs("driftc", const4contactus.SpaceMemberRoleMember)),
		},
		{
			name: "R7 self-join, a user not yet in the space onto their document-only-admin contact: the new user brief stands on both copies",
			seed: documentAdmin(false), caller: "drift", act: selfJoin("driftc", "drift"),
			check: checks(userBriefIs("drift", const4contactus.SpaceMemberRoleMember), requireListed("drift", true)),
		},
		{
			name: "R7 self-join, a stale admin on the user brief only: it is dropped",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"drift"}, driftedContact{id: "driftc", docUser: "drift", briefUser: "drift", roles: memberAnd()})
				seedUserRecord(t, db, "drift", "driftc")
				setUserBriefRoles(t, db, "drift", const4contactus.SpaceMemberRoleMember, roleAdmin)
			},
			caller: "drift", act: selfJoin("driftc", "drift"), check: userBriefIs("drift", const4contactus.SpaceMemberRoleMember),
		},
		{
			name: "R7 self-join onto an unbound contact holding owner is refused (major 2)",
			seed: unboundOwner, caller: "accomplice", act: selfJoin(attackCoHost, "accomplice"), refused: true,
			check: requireListed("accomplice", false),
		},
		// Manager ensure (major 2).
		{
			name:   "R7 manager ensure by a contributor binding a user onto an unbound owner contact is refused",
			seed:   func(t *testing.T, db dal.DB) { seedContributor(t, db); unboundOwner(t, db) },
			caller: attackContributor, act: ensureMember(attackCoHost, "accomplice", dto4contactus.SpaceMembershipByManager), refused: true,
			check: requireListed("accomplice", false),
		},
		{
			name: "R7 manager ensure by the owner binding a user onto an unbound owner contact: the owner's decision",
			seed: unboundOwner, caller: roleGateOwnerUserID,
			act:   ensureMember(attackCoHost, "accomplice", dto4contactus.SpaceMembershipByManager),
			check: checks(userBriefIs("accomplice", memberOwner()...), requireListed("accomplice", true)),
		},
		{
			name: "R7 manager ensure of a bound document-only-admin contact: the user brief gains no admin",
			seed: documentAdmin(true), caller: roleGateOwnerUserID, act: ensureMember("driftc", "", dto4contactus.SpaceMembershipByManager),
			check: checks(userBriefIs("drift", const4contactus.SpaceMemberRoleMember), briefIs("driftc", const4contactus.SpaceMemberRoleMember)),
		},
		// create_contact / create_member: both new copies from the request.
		{
			name:   "R7 create_contact: the document and the brief carry exactly the granted roles",
			caller: roleGateOwnerUserID, act: createWithRoles(append(memberAnd(), product...)...),
			check: checks(documentIs("createdc", append(memberAnd(), product...)...), briefIs("createdc", append(memberAnd(), product...)...)),
		},
		// Reactivation and the brief rebuild: a new brief carries no
		// authority role its document alone holds.
		{
			name: "R7 set_contacts_status active, document-only admin of an archived contact: the restored brief has no admin",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: "driftc", roles: memberAnd(roleAdmin), status: dbmodels.StatusArchived, noBrief: true})
			},
			caller: roleGateOwnerUserID, act: setStatus("driftc", dbmodels.StatusActive),
			check: briefIs("driftc", const4contactus.SpaceMemberRoleMember),
		},
		{
			name: "R7 set_contacts_status active of a document-only admin by a contributor is refused (an elevated reversal)",
			seed: func(t *testing.T, db dal.DB) {
				seedContributor(t, db)
				seedDrifted(t, db, nil, driftedContact{id: "driftc", roles: memberAnd(roleAdmin), status: dbmodels.StatusArchived, noBrief: true})
			},
			caller: attackContributor, act: setStatus("driftc", dbmodels.StatusActive), refused: true,
		},
		{
			name: "R7 brief rebuild on a rename, document-only admin: the rebuilt brief has no admin",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: "driftc", roles: memberAnd(roleAdmin), noBrief: true})
			},
			caller: roleGateOwnerUserID, act: renameContact("driftc"),
			check: briefIs("driftc", const4contactus.SpaceMemberRoleMember),
		},
		{
			name: "R7 brief rebuild with a granted admin: the rebuilt brief carries the grant",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: "driftc", roles: memberAnd(), noBrief: true})
			},
			caller: roleGateOwnerUserID, act: setRoles("driftc", []string{roleAdmin}, nil),
			check: checks(briefIs("driftc", memberAnd(roleAdmin)...), documentIs("driftc", memberAnd(roleAdmin)...)),
		},
		// Never-member contacts (major 3).
		{
			name: "R7 bound customer, the owner adds a product role: no ex-member, still resolved",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: "custc", docUser: "cust", briefUser: "cust", roles: []string{customer}})
			},
			caller: roleGateOwnerUserID, act: setRoles("custc", []string{"vip"}, nil),
			check: checks(documentIs("custc", customer, "vip"), briefIs("custc", customer, "vip"), resolves("custc", "cust")),
		},
		{
			name: "R7 bound customer, the owner removes customer: role-free, no ex-member, still resolved",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: "custc", docUser: "cust", briefUser: "cust", roles: []string{customer}})
			},
			caller: roleGateOwnerUserID, act: setRoles("custc", nil, []string{customer}),
			check: checks(documentIs("custc"), resolves("custc", "cust")),
		},
		{
			name: "R7 product-only contact, listed: its user adds a product role; still listed, no ex-member",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"pupil"}, driftedContact{id: "pupilc", docUser: "pupil", briefUser: "pupil", roles: product})
			},
			caller: "pupil", act: setRoles("pupilc", []string{"group:7b"}, nil),
			check: checks(documentIs("pupilc", "group:7a", "group:7b"), requireListed("pupil", true)),
		},
		{
			name: "R7 outside co-host (bound, no Space role, not listed): the owner adds a product role; untouched otherwise",
			seed: coHost(), caller: roleGateOwnerUserID, act: setRoles("outc", product, nil),
			check: checks(documentIs("outc", product...), briefIs("outc", product...), resolves("outc", "outsider"), requireListed("outsider", false)),
		},
		{
			name: "R7 outside co-host: the owner adds customer; no ex-member",
			seed: coHost(), caller: roleGateOwnerUserID, act: setRoles("outc", []string{customer}, nil),
			check: checks(documentIs("outc", customer), resolves("outc", "outsider")),
		},
		{
			name:   "R7 outside co-host marked ex-member: a manager removes ex-member alone; bound, role-free, not a member",
			seed:   func(t *testing.T, db dal.DB) { seedContributor(t, db); coHost(exMember)(t, db) },
			caller: attackContributor, act: setRoles("outc", nil, []string{exMember}),
			check: checks(documentIs("outc"), briefIs("outc"), resolves("outc", "outsider"), requireListed("outsider", false),
				func(t *testing.T, db dal.DB) {
					require.Nil(t, userBriefRolesOf(t, db, "outsider"), "no user brief granted")
				}),
		},
		{
			name: "R7 outside co-host marked ex-member: a plain member may not remove ex-member",
			seed: coHost(exMember), caller: roleGateMemberUserID, act: setRoles("outc", nil, []string{exMember}), refused: true,
		},
		{
			name: "R7 outside co-host marked ex-member and holding owner: removing ex-member needs an elevated manager",
			seed: func(t *testing.T, db dal.DB) {
				seedContributor(t, db)
				coHost(exMember, const4contactus.SpaceMemberRoleOwner)(t, db)
			},
			caller: attackContributor,
			act:    setRoles("outc", nil, []string{exMember}), refused: true,
		},
		{
			name: "R7 a spectator removed of their only Space role: still a transition, ex-member and unlisted",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, []string{"leaver"}, driftedContact{id: "leaverc", docUser: "leaver", briefUser: "leaver",
					roles: append([]string{const4contactus.SpaceMemberRoleSpectator}, product...)})
				seedUserRecord(t, db, "leaver", "leaverc")
				setUserBriefRoles(t, db, "leaver", const4contactus.SpaceMemberRoleSpectator)
			},
			caller: roleGateOwnerUserID, act: setRoles("leaverc", nil, []string{const4contactus.SpaceMemberRoleSpectator}),
			check: checks(documentIs("leaverc", "group:7a", exMember), requireListed("leaver", false)),
		},
		// Ending an unbound authority contact (minor 5), every route alike.
		{
			name: "R7 delete_contact of an unbound owner contact by a plain member is refused",
			seed: unboundOwner, caller: roleGateMemberUserID, act: deleteContact(attackCoHost), refused: true,
		},
		{
			name: "R7 set_contacts_status archived of an unbound owner contact by a plain member is refused",
			seed: unboundOwner, caller: roleGateMemberUserID, act: setStatus(attackCoHost, dbmodels.StatusArchived), refused: true,
		},
		{
			name:   "R7 delete_contact of an unbound owner contact by a contributor strips owner",
			seed:   func(t *testing.T, db dal.DB) { seedContributor(t, db); unboundOwner(t, db) },
			caller: attackContributor, act: deleteContact(attackCoHost), check: requireNoAuthorityAnywhere(attackCoHost),
		},
		{
			name: "R7 a plain member deletes an unbound contact without authority",
			seed: func(t *testing.T, db dal.DB) {
				seedDrifted(t, db, nil, driftedContact{id: "plainc", roles: memberAnd()})
			},
			caller: roleGateMemberUserID, act: deleteContact("plainc"),
		},
	}
}

// requireRoles: actual holds exactly want, in order; nil and empty alike.
func requireRoles(t *testing.T, want, actual []string, msgAndArgs ...any) {
	t.Helper()
	if len(want) == 0 {
		require.Empty(t, actual, msgAndArgs...)
		return
	}
	require.Equal(t, want, actual, msgAndArgs...)
}
