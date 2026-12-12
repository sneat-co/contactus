package facade4contactus

// Focused tests of the space-membership fixes (spec/features/space-membership,
// formal/PILOT.md findings F3, F4, F9, F10, F11, F13, F14, M3 and the
// missing-document deleteContact case). They drive the facades on the
// membership harness's in-memory world (no oracle needed) and check the
// projected state; the differential suite checks the same paths against the
// Lean model.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
)

// runFixOps seeds fixture and runs ops in order, failing unless each op's
// class is the one paired with it; it returns the world for more checks.
func runFixOps(t *testing.T, fixture mState, steps ...acStep) *membershipWorld {
	t.Helper()
	w := seedMembershipDB(t, fixture)
	t.Cleanup(w.close)
	for i, s := range steps {
		g := w.runOp(s.op)
		want := s.want
		if want == "" { // a setup step must succeed
			want = classOK
		}
		require.Equal(t, want, g.class, "step %d %s: %s", i+1, s.op, g.err)
	}
	return w
}

func requireSpaceUser(t *testing.T, s mState, user string, want bool) {
	t.Helper()
	require.Equal(t, want, slices.Contains(s.SpaceUsers, user), "spaceUsers %v", s.SpaceUsers)
	require.Equal(t, want, slices.Contains(s.ModuleUsers, user), "moduleUsers %v", s.ModuleUsers)
	rec := s.UserRecords[user]
	_, listed := rec.Spaces[modelSpaceID]
	require.Equal(t, want, listed || slices.Contains(rec.SpaceIDs, modelSpaceID), "user record %+v", rec)
}

func requireConsistent(t *testing.T, s mState) {
	t.Helper()
	require.Empty(t, projectionViolations(s), "REQ projections-consistent")
}

// F13: a self-join never confers an authority-conferring role.
func TestMembershipFix_F13_SelfJoinAcquiresNoAuthority(t *testing.T) {
	t.Run("contact carries contributor", func(t *testing.T) {
		w := runFixOps(t, fx(),
			expect(mop("B", "createContact").withRoles("contributor").withID("cm"), classOK),
			expect(mop("D", "ensureMember").on("cm").withUser("D").by("self_join"), classForbidden))
		s := w.project()
		requireSpaceUser(t, s, "D", false)
		require.Nil(t, s.Briefs["cm"].UserID)
	})
	t.Run("the user's own record carries an authority role", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			r := s.UserRecords["D"]
			r.Spaces = map[string]mSpaceEntry{modelSpaceID: {ContactID: "cK", Roles: rolesOf("admin")}}
			r.SpaceIDs = []string{modelSpaceID}
			s.UserRecords["D"] = r
		}), expect(mop("D", "ensureMember").on("cK").withUser("D").by("self_join"), classForbidden))
		require.Nil(t, w.project().Briefs["cK"].UserID)
	})
	t.Run("an ordinary contact is joined", func(t *testing.T) {
		w := runFixOps(t, fx(), expect(mop("D", "ensureMember").on("cK").withUser("D").by("self_join"), classOK))
		s := w.project()
		requireSpaceUser(t, s, "D", true)
		requireConsistent(t, s)
	})
	t.Run("a Space user re-joining their own contact is exempt", func(t *testing.T) {
		runFixOps(t, fx(), expect(mop("A", "ensureMember").on("cA").withUser("A").by("self_join"), classOK))
	})
	t.Run("the authority check comes before the binding check (F13-order)", func(t *testing.T) {
		runFixOps(t, fx(), expect(mop("A2", "ensureMember").on("cE").withUser("A2").by("self_join"), classForbidden))
	})
}

// F10: a user whose old document still binds them is not bound again.
func TestMembershipFix_F10_DocumentBindingIsSeen(t *testing.T) {
	w := runFixOps(t, fx(),
		expect(mop("A2", "removeMember").on("cA"), classOK),
		expect(mop("A2", "ensureMember").on("cK").withUser("A").by("manager"), classBadRequest))
	s := w.project()
	requireSpaceUser(t, s, "A", false)
	require.Nil(t, s.Docs["cK"].UserID)
}

func TestMembershipFix_F10_BindingQueryFailure(t *testing.T) {
	params := newMembershipWorkerParams(membershipContactID)
	params.SpaceModuleEntry.Data.AddContact(membershipContactID, &briefs4contactus.ContactBrief{})
	req := membershipRequest(dto4contactus.SpaceMembershipByManager, "userB")
	err := ensureSpaceMemberTx(context.Background(), failingQueryTxForEnsure{}, params, req, membershipManagerID)
	require.ErrorIs(t, err, errBindingQuery)
}

var errBindingQuery = errors.New("binding query failed")

type failingQueryTxForEnsure struct{ mockTxForEnsure }

func (failingQueryTxForEnsure) ExecuteQueryToRecordsReader(context.Context, dal.Query) (dal.RecordsReader, error) {
	return nil, errBindingQuery
}

// F9: internal callers may still pre-bind the contact they create, never to a
// user another brief binds; the client routes refuse any binding (route tests).
func TestMembershipFix_F9_InternalCreateBinding(t *testing.T) {
	create := func(w *membershipWorld, caller, id, user string) error {
		p := newPerson(id, user, nil)
		req := dto4contactus.CreateContactRequest{SpaceRequest: w.spaceRequest(), Type: briefs4contactus.ContactTypePerson, Status: dbmodels.StatusActive, Person: &p}
		_, err := CreateContact(userCtx(w.ctx, caller), false, req)
		return err
	}
	t.Run("a user another brief binds is refused", func(t *testing.T) {
		w := runFixOps(t, fx())
		err := create(w, "A", "ndup", "C")
		require.Equal(t, classBadRequest, classifyMembershipError(err), "%v", err)
		_, created := w.project().Docs["ndup"]
		require.False(t, created)
	})
	t.Run("an unbound user may be pre-bound by an internal caller", func(t *testing.T) {
		w := runFixOps(t, fx())
		w.noteContact("nfree")
		require.NoError(t, create(w, "A", "nfree", "D"))
		require.Equal(t, "D", strOrEmpty(w.project().Docs["nfree"].UserID))
	})
	t.Run("a user another active document binds is refused", func(t *testing.T) {
		// remove member leaves cA's active document bound to A (finding F10).
		w := runFixOps(t, fx(), expect(mop("A2", "removeMember").on("cA"), classOK))
		err := create(w, "A2", "ndupdoc", "A")
		require.Equal(t, classBadRequest, classifyMembershipError(err), "%v", err)
		_, created := w.project().Docs["ndupdoc"]
		require.False(t, created)
	})
	t.Run("an archived document binds nobody", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			s.Docs["cOldD"] = mDoc{UserID: sp("D"), Roles: rolesOf("member"), Status: "archived"}
		}))
		w.noteContact("nfree2")
		require.NoError(t, create(w, "A", "nfree2", "D"))
	})
	t.Run("the client route refuses any binding", func(t *testing.T) {
		runFixOps(t, fx(), expect(mop("C", "createContact").withRoles().withUser("D").withID("nuser"), classBadRequest))
	})
}

// F3 and F11: a re-created brief takes the gates of writing its roles, and an
// archived document gets none.
func TestMembershipFix_F3F11_BriefRecreation(t *testing.T) {
	t.Run("status restore by a non-grantor", func(t *testing.T) {
		w := runFixOps(t, restoreFixture(),
			removeAByA2,
			expect(mop("C", "setStatus").status("active", "cA"), classForbidden))
		_, has := w.project().Briefs["cA"]
		require.False(t, has)
	})
	t.Run("status restore by a grantor", func(t *testing.T) {
		w := runFixOps(t, restoreFixture(),
			removeAByA2,
			expect(mop("A2", "setStatus").status("active", "cA"), classOK))
		require.Equal(t, "A", strOrEmpty(w.project().Briefs["cA"].UserID))
	})
	t.Run("contact edit by a non-grantor", func(t *testing.T) {
		w := runFixOps(t, restoreFixture(),
			removeAByA2,
			expect(setRolesOp("C", "cA", []string{"adult"}, nil), classForbidden),
			expect(mop("C", "editContact").on("cA"), classForbidden))
		_, has := w.project().Briefs["cA"]
		require.False(t, has)
	})
	t.Run("an archived document gets no brief", func(t *testing.T) {
		w := runFixOps(t, restoreFixture(),
			expect(setRolesOp("B", "cZ", []string{"adult"}, nil), classOK),
			expect(mop("C", "editContact").on("cZ"), classOK))
		s := w.project()
		_, has := s.Briefs["cZ"]
		require.False(t, has)
		require.Equal(t, rolesOf("adult", "member"), s.Docs["cZ"].Roles)
	})
}

// F4: ending a holder's contact by status or delete ends their access.
func TestMembershipFix_F4_EndingRevokesAccess(t *testing.T) {
	for _, op := range []mOp{mop("B", "deleteContact").on("cC"), mop("B", "setStatus").status("archived", "cC"), mop("C", "setStatus").status("deleted", "cC")} {
		t.Run(op.String(), func(t *testing.T) {
			w := seedMembershipDB(t, fxWith(withDefaultSpaceS))
			defer w.close()
			g := w.runOp(op)
			require.Equal(t, classOK, g.class, g.err)
			s := w.project()
			requireSpaceUser(t, s, "C", false)
			require.Nil(t, s.UserRecords["C"].DefaultSpace)
			_, has := s.Briefs["cC"]
			require.False(t, has)
			require.Equal(t, []mNotice{notice("cC", "C")}, g.notices)
			requireConsistent(t, s)
		})
	}
	t.Run("the last Space user cannot end their own access", func(t *testing.T) {
		lonely := mState{
			Space: modelSpaceID, SpaceUsers: []string{"A"}, ModuleUsers: []string{"A"},
			Briefs:      map[string]mBrief{"cA": {UserID: sp("A"), Roles: rolesOf("member", "owner")}},
			Docs:        map[string]mDoc{"cA": {UserID: sp("A"), Roles: rolesOf("member", "owner"), Status: "active"}},
			UserRecords: map[string]mUserRecord{"A": {SpaceIDs: []string{modelSpaceID}, Spaces: map[string]mSpaceEntry{modelSpaceID: {ContactID: "cA", Roles: rolesOf("member", "owner")}}}},
		}.normalized()
		runFixOps(t, lonely,
			expect(mop("A", "deleteContact").on("cA"), classBadRequest),
			expect(mop("A", "setStatus").status("archived", "cA"), classBadRequest))
	})
	t.Run("a brief binding a user who is neither a member nor a Space user ends nothing", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			s.Docs["cCust"] = mDoc{UserID: sp("D"), Roles: rolesOf("customer"), Status: "active"}
			s.Briefs["cCust"] = mBrief{UserID: sp("D"), Roles: rolesOf("customer")}
		}), expect(mop("C", "deleteContact").on("cCust"), classOK))
		_, has := w.project().Briefs["cCust"]
		require.False(t, has)
	})
	t.Run("a member brief of a non-Space user, with or without a record", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			s.Docs["cOut"] = mDoc{UserID: sp("D"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cOut"] = mBrief{UserID: sp("D"), Roles: rolesOf("member")}
			s.Docs["cGone"] = mDoc{UserID: sp("ZZgone"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cGone"] = mBrief{UserID: sp("ZZgone"), Roles: rolesOf("member")}
		}),
			expect(mop("B", "deleteContact").on("cOut"), classOK),
			expect(mop("B", "setStatus").status("archived", "cGone"), classOK))
		requireSpaceUser(t, w.project(), "C", true)
	})
}

// M3: once a contact lost member, its brief still binds a Space user: ending
// it is gated, and ends that user's access.
func TestMembershipFix_M3_ArchivedContactEnding(t *testing.T) {
	t.Run("an ordinary member is refused", func(t *testing.T) {
		w := runFixOps(t, fx(),
			expect(mop("A", "archiveContact").on("cA"), classOK),
			expect(mop("C", "deleteContact").on("cA"), classForbidden),
			expect(mop("C", "setStatus").status("archived", "cA"), classForbidden))
		requireSpaceUser(t, w.project(), "A", true)
	})
	t.Run("a manager ends the access", func(t *testing.T) {
		w := runFixOps(t, fx(),
			expect(mop("A", "archiveContact").on("cA"), classOK),
			expect(mop("B", "deleteContact").on("cA"), classOK))
		s := w.project()
		requireSpaceUser(t, s, "A", false)
		requireConsistent(t, s)
	})
	t.Run("a stale duplicate ends no access", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cDup"] = mBrief{Roles: rolesOf("member")}
		}), expect(mop("B", "deleteContact").on("cDup"), classOK))
		requireSpaceUser(t, w.project(), "C", true)
	})
}

// deleteContact refuses a missing document of its cascade up front.
func TestMembershipFix_DeleteMissingDocument(t *testing.T) {
	w := runFixOps(t, fxWith(func(s *mState) {
		s.Docs["cP"] = mDoc{Roles: rolesOf("member"), Status: "active", Children: []string{"cGhost"}}
		s.Briefs["cP"] = mBrief{Roles: rolesOf("member")}
	}),
		expect(mop("B", "deleteContact").on("cP"), classOther),
		expect(mop("B", "deleteContact").on("cNone"), classOther))
	require.Equal(t, "active", w.project().Docs["cP"].Status)
}

// F14: an unknown status is a BadRequest from the facade too.
func TestMembershipFix_F14_UnknownStatus(t *testing.T) {
	w := runFixOps(t, fx())
	err := SetContactsStatus(userCtx(w.ctx, "B"), dto4contactus.SetContactsStatusRequest{
		ContactsRequest: dto4contactus.ContactsRequest{SpaceRequest: w.spaceRequest(), ContactIDs: []string{"cC"}},
		Status:          "bogus",
	})
	require.Equal(t, classBadRequest, classifyMembershipError(err), "%v", err)
}

// A failed user-record write fails the ending writer.
func TestMembershipFix_RevokeWriteFailure(t *testing.T) {
	errWrite := errors.New("user record write failed")
	orig := txUpdate
	t.Cleanup(func() { txUpdate = orig })
	txUpdate = func(ctx context.Context, tx dal.ReadwriteTransaction, key *record.Key, data []update.Update, opts ...dal.Precondition) error {
		return errWrite
	}
	for _, op := range []mOp{mop("B", "deleteContact").on("cC"), mop("B", "setStatus").status("archived", "cC")} {
		t.Run(op.String(), func(t *testing.T) {
			w := seedMembershipDB(t, fx())
			defer w.close()
			g := w.runOp(op)
			require.Equal(t, classOther, g.class)
			require.Contains(t, g.err, errWrite.Error())
			requireSpaceUser(t, w.project(), "C", true)
		})
	}
}

// The sneat-go SSO sign-in flow (pkg/modules/sso/membership.go) creates the
// user's contact pre-bound to them (internal caller, userCanBeNonSpaceMember
// = true) and self-joins it, then self-joins it again at every later sign-in.
// The F9, F10 and F13 fixes keep that working: the contact confers no
// authority at the first join, and a re-join of the caller's own contact is
// exempt from the F13 check even once it carries an authority role.
//
// SSO creates the contact as the joining user. A user who is not yet a Space
// user is refused at check 0 (CreateSpaceItem's space access), before and
// after these fixes, so the test creates it as a Space user; how production
// admits a first-time SSO user's create is outside this repository.
func TestMembershipFix_SSOSignInFlowKeepsWorking(t *testing.T) {
	w := runFixOps(t, fx())
	w.noteContact("cSSO")
	p := newPerson("cSSO", "D", nil)
	req := dto4contactus.CreateContactRequest{SpaceRequest: w.spaceRequest(), ContactID: "cSSO", Type: briefs4contactus.ContactTypePerson, Status: dbmodels.StatusActive, Person: &p}
	_, err := CreateContact(userCtx(w.ctx, "D"), true, req)
	require.Equal(t, classUnauthorized, classifyMembershipError(err), "%v", err)
	_, err = CreateContact(userCtx(w.ctx, "A"), true, req)
	require.NoError(t, err)
	join := mop("D", "ensureMember").on("cSSO").withUser("D").by("self_join")
	for i := range 2 { // first sign-in, then a later one
		g := w.runOp(join)
		require.Equal(t, classOK, g.class, "sign-in %d: %s", i+1, g.err)
	}
	s := w.project()
	requireSpaceUser(t, s, "D", true)
	requireConsistent(t, s)

	g := w.runOp(setRolesOp("A", "cSSO", []string{"admin"}, nil))
	require.Equal(t, classOK, g.class, g.err)
	g = w.runOp(join)
	require.Equal(t, classOK, g.class, "a re-join of the caller's own contact is exempt: %s", g.err)
}

// Consequence of F10 (Open Question 6, removeUnbindsDocument = false): a
// removed user's old document still binds them, so binding them to a new
// contact is refused. The way back is the old contact: its brief is
// re-created (setStatus active, gated as F3 requires), then a manager binds
// the user again.
func TestMembershipFix_F10_RemovedUserReAdded(t *testing.T) {
	w := runFixOps(t, fx(),
		expect(mop("B", "removeMember").on("cC"), classOK),
		expect(mop("B", "ensureMember").on("cK").withUser("C").by("manager"), classBadRequest),
		expect(mop("B", "setStatus").status("active", "cC"), classOK),
		expect(mop("B", "ensureMember").on("cC").withUser("C").by("manager"), classOK))
	s := w.project()
	requireSpaceUser(t, s, "C", true)
	requireConsistent(t, s)
}

// Review r1 of PR #213, blocker: a role edit copies the document's whole role
// set onto the brief; on a drifted contact the effective change to the brief
// takes the grantor and no-self-elevation rules (setRoles check 7b).
func TestMembershipFix_R1_BriefRoleDelta(t *testing.T) {
	drifted := fxWith(func(s *mState) {
		s.Docs["cC"] = mDoc{UserID: sp("C"), Roles: rolesOf("admin", "member"), Status: "active"}
	})
	t.Run("the copy would add admin to the caller's own brief", func(t *testing.T) {
		w := runFixOps(t, drifted, expect(setRolesOp("C", "cC", []string{"adult"}, nil), classForbidden))
		s := w.project()
		require.Equal(t, rolesOf("member"), s.Briefs["cC"].Roles)
		require.Equal(t, rolesOf("admin", "member"), s.Docs["cC"].Roles)
	})
	t.Run("a grantor may apply it", func(t *testing.T) {
		w := runFixOps(t, drifted, expect(setRolesOp("B", "cC", []string{"adult"}, nil), classOK))
		require.Equal(t, rolesOf("admin", "adult", "member"), w.project().Briefs["cC"].Roles)
	})
	t.Run("the copy would strip owner", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			s.Docs["cA"] = mDoc{UserID: sp("A"), Roles: rolesOf("member", "creator", "contributor"), Status: "active"}
		}), expect(setRolesOp("C", "cA", []string{"adult"}, nil), classForbidden))
		require.Contains(t, w.project().Briefs["cA"].Roles, "owner")
	})
}

// Review r1, major 1: whether an ending revokes a user is decided by the
// briefs that survive it and the contact the user's record names.
func TestMembershipFix_R1_EndingOwnership(t *testing.T) {
	staleBound := fxWith(func(s *mState) {
		s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
		s.Briefs["cDup"] = mBrief{UserID: sp("C"), Roles: rolesOf("member")}
	})
	for _, op := range []mOp{mop("B", "deleteContact").on("cDup"), mop("C", "setStatus").status("archived", "cDup")} {
		t.Run("a stale duplicate with a bound brief: "+op.String(), func(t *testing.T) {
			w := seedMembershipDB(t, staleBound)
			defer w.close()
			g := w.runOp(op)
			require.Equal(t, classOK, g.class, g.err)
			s := w.project()
			requireSpaceUser(t, s, "C", true)
			require.Empty(t, g.notices, "C keeps their membership through cC")
			_, has := s.Briefs["cDup"]
			require.False(t, has)
			requireConsistent(t, s)
		})
	}
	t.Run("ending both the canonical contact and the duplicate revokes", func(t *testing.T) {
		w := seedMembershipDB(t, staleBound)
		defer w.close()
		g := w.runOp(mop("B", "setStatus").status("archived", "cC", "cDup"))
		require.Equal(t, classOK, g.class, g.err)
		requireSpaceUser(t, w.project(), "C", false)
	})
	t.Run("the named contact ends while a duplicate's brief survives", func(t *testing.T) {
		w := seedMembershipDB(t, staleBound)
		defer w.close()
		g := w.runOp(mop("B", "setStatus").status("archived", "cC"))
		require.Equal(t, classOK, g.class, g.err)
		s := w.project()
		requireSpaceUser(t, s, "C", false)
		require.Equal(t, []mNotice{notice("cC", "C")}, g.notices)
		requireConsistent(t, s)
	})
	t.Run("a document-only binding named by the user record", func(t *testing.T) {
		w := seedMembershipDB(t, fxWith(func(s *mState) { delete(s.Briefs, "cC") }))
		defer w.close()
		g := w.runOp(mop("E", "setStatus").status("archived", "cC"))
		require.Equal(t, classOK, g.class, g.err)
		s := w.project()
		requireSpaceUser(t, s, "C", false)
		require.Equal(t, []mNotice{notice("cC", "C")}, g.notices)
		requireConsistent(t, s)
	})
	t.Run("a document-only binding the user record does not name", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf(), Status: "active"}
		}), expect(mop("C", "setStatus").status("archived", "cDup"), classOK))
		requireSpaceUser(t, w.project(), "C", true)
	})
}

// Review r1, major 2: a re-join that establishes no binding stays idempotent,
// an archived or deleted stale document binds nobody, and every competing
// brief is checked.
func TestMembershipFix_R1_BindingCompetition(t *testing.T) {
	t.Run("SSO re-sign-in with a stale duplicate document", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			s.Docs["cDupC"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
		}),
			expect(mop("C", "ensureMember").on("cC").withUser("C").by("self_join"), classOK),
			expect(mop("C", "ensureMember").on("cC").withUser("C").by("self_join"), classOK))
		requireSpaceUser(t, w.project(), "C", true)
	})
	for _, status := range []string{"archived", "deleted"} {
		t.Run(status+" stale document", func(t *testing.T) {
			w := runFixOps(t, fxWith(func(s *mState) {
				s.Docs["cOldD"] = mDoc{UserID: sp("D"), Roles: rolesOf(), Status: status}
			}), expect(mop("B", "ensureMember").on("cK").withUser("D").by("manager"), classOK))
			requireSpaceUser(t, w.project(), "D", true)
		})
	}
	t.Run("an active stale document competes", func(t *testing.T) {
		runFixOps(t, fxWith(func(s *mState) {
			s.Docs["cOldD"] = mDoc{UserID: sp("D"), Roles: rolesOf(), Status: "active"}
		}), expect(mop("B", "ensureMember").on("cK").withUser("D").by("manager"), classBadRequest))
	})
	t.Run("a second brief binding the user competes", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			s.Briefs["cK"] = mBrief{UserID: sp("D"), Roles: rolesOf("member")}
			s.Briefs["cX"] = mBrief{UserID: sp("D"), Roles: rolesOf("member")}
			s.Docs["cX"] = mDoc{Roles: rolesOf("member"), Status: "active"}
		}),
			expect(mop("B", "ensureMember").on("cK").withUser("D").by("manager"), classBadRequest),
			expect(mop("B", "ensureMember").on("cX").withUser("D").by("manager"), classBadRequest))
		requireSpaceUser(t, w.project(), "D", false)
	})
}

// setStatus reads the listed contacts once, a repeated ID included, and
// refuses a missing listed document (Other).
func TestMembershipFix_SetStatusListedContacts(t *testing.T) {
	w := runFixOps(t, fx(),
		expect(mop("B", "setStatus").status("archived", "cK", "cK"), classOK),
		expect(mop("B", "setStatus").status("archived", "cNone"), classOther))
	require.Equal(t, "archived", w.project().Docs["cK"].Status)
}

// Review r1, major 3: a Firestore transaction retry must not reuse a brief an
// aborted attempt merged into the module object. retryingDB runs every
// read-write transaction twice: the first attempt's writes are dropped (an
// abort), and reads of the module record merge map entries into the existing
// object, as Firestore's decoder does.
func TestMembershipFix_R1_RetriedAttemptRecreatesBrief(t *testing.T) {
	w := runFixOps(t, restoreFixture(), removeAByA2)
	ctx := facade.WithSneatDB(w.ctx, retryingDB{DB: w.db})
	err := SetContactsStatus(userCtx(ctx, "A2"), dto4contactus.SetContactsStatusRequest{
		ContactsRequest: dto4contactus.ContactsRequest{SpaceRequest: w.spaceRequest(), ContactIDs: []string{"cA"}},
		Status:          dbmodels.StatusActive,
	})
	require.NoError(t, err)
	require.Equal(t, "A", strOrEmpty(w.project().Briefs["cA"].UserID), "the retried attempt must re-create the brief")
}

type retryingDB struct{ dal.DB }

func (db retryingDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_ = f(ctx, abortedTx{mergingTx{tx}})
		return f(ctx, mergingTx{tx})
	}, options...)
}

// mergingTx decodes the module record the way Firestore does: entries of a
// map the object already holds survive the read.
type mergingTx struct{ dal.ReadwriteTransaction }

func (tx mergingTx) GetMulti(ctx context.Context, records []record.Record) error {
	kept := map[*dbo4contactus.ContactusSpaceDbo]map[string]*briefs4contactus.ContactBrief{}
	for _, r := range records {
		if data, ok := r.Data().(*dbo4contactus.ContactusSpaceDbo); ok && len(data.Contacts) > 0 {
			kept[data] = maps.Clone(data.Contacts)
		}
	}
	if err := tx.ReadwriteTransaction.GetMulti(ctx, records); err != nil {
		return err
	}
	for data, contacts := range kept {
		for id, brief := range contacts {
			if _, ok := data.Contacts[id]; !ok {
				data.AddContact(id, brief)
			}
		}
	}
	return nil
}

// abortedTx drops every write: the attempt is aborted before commit.
type abortedTx struct{ mergingTx }

func (abortedTx) Set(context.Context, record.Record) error                         { return nil }
func (abortedTx) SetMulti(context.Context, []record.Record) error                  { return nil }
func (abortedTx) Insert(context.Context, record.Record, ...dal.InsertOption) error { return nil }
func (abortedTx) InsertMulti(context.Context, []record.Record, ...dal.InsertOption) error {
	return nil
}
func (abortedTx) Delete(context.Context, *record.Key) error        { return nil }
func (abortedTx) DeleteMulti(context.Context, []*record.Key) error { return nil }
func (abortedTx) Update(context.Context, *record.Key, []update.Update, ...dal.Precondition) error {
	return nil
}
func (abortedTx) UpdateRecord(context.Context, record.Record, []update.Update, ...dal.Precondition) error {
	return nil
}
func (abortedTx) UpdateMulti(context.Context, []*record.Key, []update.Update, ...dal.Precondition) error {
	return nil
}

// Review r1 follow-up: after an ending, the user may be bound to another
// contact; restoring the ended contact would re-create a second brief that
// binds them, so it is refused (one binding per user).
func TestMembershipFix_R1_RestoreAfterRebinding(t *testing.T) {
	for _, end := range []mOp{mop("B", "setStatus").status("archived", "cC"), mop("B", "deleteContact").on("cC")} {
		t.Run(end.String(), func(t *testing.T) {
			w := runFixOps(t, fx(),
				expect(end, classOK),
				expect(mop("B", "ensureMember").on("cK").withUser("C").by("manager"), classOK),
				expect(mop("B", "setStatus").status("active", "cC"), classBadRequest))
			s := w.project()
			_, has := s.Briefs["cC"]
			require.False(t, has)
			requireConsistent(t, s)
		})
	}
	t.Run("two restored contacts binding one user", func(t *testing.T) {
		w := runFixOps(t, fx(),
			expect(mop("B", "setStatus").status("archived", "cC"), classOK),
			expect(mop("B", "ensureMember").on("cK").withUser("C").by("manager"), classOK),
			expect(mop("B", "setStatus").status("archived", "cK"), classOK),
			expect(mop("B", "setStatus").status("active", "cC", "cK"), classBadRequest))
		requireConsistent(t, w.project())
	})
	t.Run("a contact edit does not re-create it either", func(t *testing.T) {
		w := runFixOps(t, fx(),
			expect(mop("B", "setStatus").status("archived", "cC"), classOK),
			expect(mop("B", "ensureMember").on("cK").withUser("C").by("manager"), classOK),
			expect(mop("B", "setStatus").status("active", "cC"), classBadRequest))
		// The document is archived, so an edit re-creates no brief.
		g := w.runOp(mop("B", "editContact").on("cC"))
		require.Equal(t, classOK, g.class, g.err)
		requireConsistent(t, w.project())
	})
}

// Review r1 follow-up: when C's record names no contact that binds C (no
// entry for the Space, or an entry naming a contact that binds nobody), the
// briefs decide: ending a duplicate revokes nobody while another brief still
// binds C, and ending the last brief that binds C revokes. The member-removal
// hook still notifies the duplicate's departure: without the record's
// evidence a brief alone never suppresses one (dal4contactus.departedUsers).
func TestMembershipFix_R1_EndingWithoutNamedContact(t *testing.T) {
	records := map[string]func(r *mUserRecord){
		"no entry for the Space": func(r *mUserRecord) { r.SpaceIDs, r.Spaces, r.DefaultSpace = nil, map[string]mSpaceEntry{}, nil },
		"an entry naming a contact that binds nobody": func(r *mUserRecord) {
			r.Spaces = map[string]mSpaceEntry{modelSpaceID: {ContactID: "cGone", Roles: rolesOf("member")}}
		},
	}
	for name, edit := range records {
		fixture := fxWith(func(s *mState) {
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cDup"] = mBrief{UserID: sp("C"), Roles: rolesOf("member")}
			r := s.UserRecords["C"]
			edit(&r)
			s.UserRecords["C"] = r
		})
		t.Run(name+": a duplicate", func(t *testing.T) {
			w := seedMembershipDB(t, fixture)
			defer w.close()
			g := w.runOp(mop("B", "deleteContact").on("cDup"))
			require.Equal(t, classOK, g.class, g.err)
			s := w.project()
			require.Contains(t, s.SpaceUsers, "C")
			require.Contains(t, s.ModuleUsers, "C")
			require.Equal(t, []mNotice{notice("cDup", "C")}, g.notices)
		})
		t.Run(name+": both", func(t *testing.T) {
			w := seedMembershipDB(t, fixture)
			defer w.close()
			g := w.runOp(mop("B", "setStatus").status("archived", "cC", "cDup"))
			require.Equal(t, classOK, g.class, g.err)
			s := w.project()
			require.NotContains(t, s.SpaceUsers, "C")
			require.NotContains(t, s.ModuleUsers, "C")
		})
	}
}

// Review r2: every binding a restore activates is checked (descendant
// documents included), and the contact a user's record names is confirmed by
// its active document when its brief is missing.
func TestMembershipFix_R2(t *testing.T) {
	t.Run("a reactivated descendant whose user was bound again", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			s.Docs["cP"] = mDoc{Roles: rolesOf("member"), Status: "active", Children: []string{"cC"}}
			s.Briefs["cP"] = mBrief{Roles: rolesOf("member")}
		}),
			expect(mop("B", "setStatus").status("archived", "cP"), classOK),
			expect(mop("B", "ensureMember").on("cK").withUser("C").by("manager"), classOK),
			expect(mop("B", "setStatus").status("active", "cP"), classBadRequest))
		s := w.project()
		require.Equal(t, "archived", s.Docs["cC"].Status)
		require.Empty(t, multiplyBound(s))
	})
	t.Run("the named contact's brief is missing", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			delete(s.Briefs, "cC")
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cDup"] = mBrief{UserID: sp("C"), Roles: rolesOf("member")}
		}), expect(mop("B", "deleteContact").on("cDup"), classOK))
		require.Contains(t, w.project().SpaceUsers, "C")
	})
	t.Run("a role edit on another brief bound to the caller is self-elevation", func(t *testing.T) {
		// Two legacy briefs bind C; cDup's document is unbound, so only its
		// brief shows it is C's. A first-match lookup of C's brief may return
		// cC; the target's own brief decides.
		for range 8 {
			w := runFixOps(t, fxWith(func(s *mState) {
				s.Docs["cDup"] = mDoc{Roles: rolesOf("member"), Status: "active"}
				s.Briefs["cDup"] = mBrief{UserID: sp("C"), Roles: rolesOf("member")}
				s.Briefs["cC"] = mBrief{UserID: sp("C"), Roles: rolesOf("member", "admin")}
				s.Docs["cC"] = mDoc{UserID: sp("C"), Roles: rolesOf("member", "admin"), Status: "active"}
			}))
			g := w.runOp(setRolesOp("C", "cDup", []string{"admin"}, nil))
			w.close()
			require.Equal(t, classForbidden, g.class, g.err)
		}
	})
}

// failingReadsDB injects read failures into each transaction: the userID
// query, or a GetMulti that reads the contact failGetMultiOf.
type failingReadsDB struct {
	dal.DB
	failQuery      bool
	failGetMultiOf string
}

func (d failingReadsDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, failingReadsTx{ReadwriteTransaction: tx, db: d})
	}, options...)
}

type failingReadsTx struct {
	dal.ReadwriteTransaction
	db failingReadsDB
}

func (tx failingReadsTx) GetMulti(ctx context.Context, records []record.Record) error {
	for _, r := range records {
		if tx.db.failGetMultiOf != "" && fmt.Sprint(r.Key().ID) == tx.db.failGetMultiOf {
			return errInjected
		}
	}
	return tx.ReadwriteTransaction.GetMulti(ctx, records)
}

func (tx failingReadsTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if tx.db.failQuery {
		return nil, errInjected
	}
	return tx.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, query)
}

// Review r2: the read errors of the new binding and ownership checks, and the
// edges of namedContact.
func TestMembershipFix_R2_Reads(t *testing.T) {
	failing := func(w *membershipWorld, db failingReadsDB) {
		db.DB = w.db
		w.ctx = facade.WithSneatDB(w.ctx, db)
	}
	t.Run("createContact: the userID query fails", func(t *testing.T) {
		w := runFixOps(t, fx())
		failing(w, failingReadsDB{failQuery: true})
		p := newPerson("nq", "D", nil)
		req := dto4contactus.CreateContactRequest{SpaceRequest: w.spaceRequest(), Type: briefs4contactus.ContactTypePerson, Status: dbmodels.StatusActive, Person: &p}
		_, err := CreateContact(userCtx(w.ctx, "A"), false, req)
		require.ErrorIs(t, err, errInjected)
	})
	t.Run("setStatus active: the userID query fails", func(t *testing.T) {
		w := runFixOps(t, fx(), expect(mop("B", "setStatus").status("archived", "cC"), classOK))
		failing(w, failingReadsDB{failQuery: true})
		g := w.runOp(mop("B", "setStatus").status("active", "cC"))
		require.Equal(t, classOther, g.class, g.err)
	})
	t.Run("ending: reading the named contact's document fails", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			delete(s.Briefs, "cC")
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cDup"] = mBrief{UserID: sp("C"), Roles: rolesOf("member")}
		}))
		failing(w, failingReadsDB{failGetMultiOf: "cC"})
		g := w.runOp(mop("B", "deleteContact").on("cDup"))
		require.Equal(t, classOther, g.class, g.err)
	})
	t.Run("ending: the named cascade contact does not bind the user", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			delete(s.Briefs, "cC")
			s.Docs["cC"] = mDoc{Roles: rolesOf("member"), Status: "active"}
			s.Docs["cDup"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cDup"] = mBrief{UserID: sp("C"), Roles: rolesOf("member")}
		}), expect(mop("B", "setStatus").status("archived", "cC", "cDup"), classOK))
		require.NotContains(t, w.project().SpaceUsers, "C")
	})
	t.Run("contact edit: a second brief for one user", func(t *testing.T) {
		runFixOps(t, fxWith(func(s *mState) {
			s.Docs["cDupC"] = mDoc{UserID: sp("C"), Roles: rolesOf("member"), Status: "active"}
		}), expect(mop("B", "editContact").on("cDupC"), classBadRequest))
	})
	t.Run("contact edit: a second binding against an active document", func(t *testing.T) {
		runFixOps(t, fxWith(func(s *mState) {
			s.Docs["cY"] = mDoc{UserID: sp("A"), Roles: rolesOf("member"), Status: "active"}
		}), removeAByA2, expect(mop("B", "editContact").on("cY"), classBadRequest))
	})
	t.Run("contact edit: the userID query fails", func(t *testing.T) {
		w := runFixOps(t, fxWith(func(s *mState) {
			s.Docs["cY"] = mDoc{UserID: sp("D"), Roles: rolesOf("member"), Status: "active"}
		}))
		failing(w, failingReadsDB{failQuery: true})
		g := w.runOp(mop("B", "editContact").on("cY"))
		require.Equal(t, classOther, g.class, g.err)
	})
}

// Review r2, major 2: ensureMember skips the competition check only for a
// Space user's re-join, so a contact pre-bound for a newcomer is checked.
func TestMembershipFix_R2_PreBoundNewcomer(t *testing.T) {
	preBound := func(competing bool) mState {
		return fxWith(func(s *mState) {
			s.Docs["cPre"] = mDoc{UserID: sp("D"), Roles: rolesOf("member"), Status: "active"}
			s.Briefs["cPre"] = mBrief{UserID: sp("D"), Roles: rolesOf("member")}
			if competing {
				s.Docs["cOldD"] = mDoc{UserID: sp("D"), Roles: rolesOf("member"), Status: "active"}
			}
		})
	}
	t.Run("a competing active document", func(t *testing.T) {
		runFixOps(t, preBound(true), expect(mop("B", "ensureMember").on("cPre").withUser("D").by("manager"), classBadRequest))
	})
	t.Run("no competitor", func(t *testing.T) {
		w := runFixOps(t, preBound(false), expect(mop("B", "ensureMember").on("cPre").withUser("D").by("manager"), classOK))
		require.Contains(t, w.project().SpaceUsers, "D")
	})
}
