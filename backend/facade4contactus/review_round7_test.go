package facade4contactus

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/require"
)

// Fable review ROUND 6 (round-7 fixes). The four proofs that failed at
// bad76d11, kept as they were written, plus the structural tests of round 7:
// one role-write primitive (S1) and one caller-authority type (S2).

func ensureMember(contactID, userID string, authorisation dto4contactus.SpaceMembershipAuthorisation) func(ctx facade.ContextWithUser) error {
	return func(ctx facade.ContextWithUser) error {
		return EnsureSpaceMember(ctx, dto4contactus.EnsureSpaceMemberRequest{
			ContactRequest: dto4contactus.ContactRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ContactID: contactID},
			RequestID:      "r7", UserID: userID, Authorisation: authorisation,
		})
	}
}

func selfJoin(contactID, userID string) func(ctx facade.ContextWithUser) error {
	return ensureMember(contactID, userID, dto4contactus.SpaceMembershipBySelfJoin)
}

// seedOutsideUser inserts a user record with no brief of the test space: a
// user who is not a member.
func seedOutsideUser(t *testing.T, db dal.DB, userID string) {
	t.Helper()
	seedUserRecord(t, db, userID, "x")
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, readUserRecord(t, db, userID).Key, []update.Update{
			update.ByFieldName("spaces", map[string]any{}), update.ByFieldName("spaceIDs", []string{}),
			update.ByFieldName("defaultSpaceRef", "")})
	}))
}

// setUserBriefRoles overwrites userID's brief roles of the test space.
func setUserBriefRoles(t *testing.T, db dal.DB, userID string, roles ...string) {
	t.Helper()
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, readUserRecord(t, db, userID).Key, []update.Update{
			update.ByFieldPath(update.FieldPath{"spaces", string(testSpaceID), "roles"}, roles)})
	}))
}

func resolvedUserOf(t *testing.T, db dal.DB, contactID string) string {
	t.Helper()
	userID, err := ContactUserResolver{}.ResolveContactUserID(context.Background(), db, testSpaceID, contactID)
	require.NoError(t, err)
	return userID
}

// Blocker 1: the plain member self-joins their OWN contact, whose document
// alone holds admin (what sneat-go's SSO EnsureMember does on every sign-in,
// and sportius's join for a user who already has a contact). The request
// names only member; the user record gains no admin.
func TestReview7_SelfJoinCopiesNoDocumentOnlyAdminOntoTheUserRecord(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, []string{"dr"}, driftedContact{id: "drc", docUser: "dr", briefUser: "dr",
		roles: memberAnd(roleAdmin), briefRoles: memberAnd()})
	seedUserRecord(t, db, "dr", "drc")
	require.NoError(t, review6Run(t, db, "dr", selfJoin("drc", "dr")))
	require.NotContains(t, userBriefRolesOf(t, db, "dr"), roleAdmin,
		"a role the request did not name moved from the document onto the user record (invariant 7)")
}

// Major 2: a CONTRIBUTOR (a manager, not elevated) may neither write admin
// nor invite onto a contact holding an authority role; binding a user onto an
// unbound owner contact through ensure_space_member is refused the same way.
func TestReview7_ContributorCannotBindAUserOntoAnUnboundOwnerContact(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, []string{"contrib"},
		driftedContact{id: "contribc", docUser: "contrib", briefUser: "contrib",
			roles: memberAnd(const4contactus.SpaceMemberRoleContributor)},
		driftedContact{id: attackCoHost, roles: memberOwner()})
	seedUserRecord(t, db, "contrib", "contribc")
	seedOutsideUser(t, db, "accomplice")
	require.ErrorIs(t, review6Run(t, db, "contrib", authorizeInvite(attackCoHost)), facade.ErrForbidden,
		"seed: the invite route onto the owner contact is closed to a contributor")
	require.Error(t, review6Run(t, db, "contrib", setRoles("contribc", []string{roleAdmin}, nil)), "seed: no self-elevation")

	err := review6Run(t, db, "contrib", ensureMember(attackCoHost, "accomplice", dto4contactus.SpaceMembershipByManager))
	require.ErrorIs(t, err, facade.ErrForbidden)
	require.NotContains(t, userBriefRolesOf(t, db, "accomplice"), const4contactus.SpaceMemberRoleOwner,
		"a contributor made a user an owner")
	require.NotContains(t, readSpaceUserIDs(t, db), "accomplice")
}

// Major 3, sequence A: a bound customer ([customer], never in space.userIDs:
// the state facade4invitus leaves after a customer invite is claimed). The
// owner adds a product role: no ex-member, and calendarius still resolves the
// customer.
func TestReview7_ProductRoleOnABoundCustomerDoesNotMarkItExMember(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, nil, driftedContact{id: "custc", docUser: "cust", briefUser: "cust",
		roles: []string{const4contactus.SpaceMemberRoleCustomer}})
	require.Equal(t, "cust", resolvedUserOf(t, db, "custc"), "seed: calendarius resolves the customer")
	require.NoError(t, review6Run(t, db, roleGateOwnerUserID, setRoles("custc", []string{"vip"}, nil)))
	require.NotContains(t, readRoleGateContact(t, db, "custc").Data.Roles, const4contactus.SpaceMemberRoleExMember,
		"a customer who never was a member is recorded as an ex-member")
	require.Equal(t, "cust", resolvedUserOf(t, db, "custc"), "the customer is still the user of their contact")
}

// Major 3, sequence B: a listed user bound to a contact holding only product
// roles (schoolus group:<id>) writes a product role on their own contact: "the
// user's own to write" (invariant 1), not Space membership.
func TestReview7_OwnProductRoleOnAProductOnlyContactDoesNotMarkItExMember(t *testing.T) {
	_, db := newRemoveMemberFixture(t)
	seedDrifted(t, db, []string{"pupil"}, driftedContact{id: "pupilc", docUser: "pupil", briefUser: "pupil",
		roles: []string{"group:7a"}})
	require.NoError(t, review6Run(t, db, "pupil", setRoles("pupilc", []string{"group:7b"}, nil)))
	require.NotContains(t, readRoleGateContact(t, db, "pupilc").Data.Roles, const4contactus.SpaceMemberRoleExMember)
	require.Contains(t, readSpaceUserIDs(t, db), "pupil", "a product-role write is not Space membership (invariant 1)")
}

// reviewerBypasses are the eight violations of invariant 6 the round-6
// reviewer proved the name-based scan missed, verbatim but for the
// parameters that give their free names a type. Each must now be refused by
// the compiler (the caller-authority type, S2) or reported by the tripwire
// scan (TestCallerAuthority_ScanTripwire).
var reviewerBypasses = []struct {
	name, file, src string
	compiles        bool
}{
	{name: "alias", file: "facade4contactus/new_route.go",
		src: `func bypassAlias(m *dbo4contactus.ContactusSpaceDbo, u string) { _, brief := callerContact(m, u); b := brief; _ = b.Roles; _ = b.IsSpaceMember() }`},
	{name: "helper", file: "facade4contactus/new_route.go",
		src: `func bypassHelper(m *dbo4contactus.ContactusSpaceDbo, u string) { _, brief := callerContact(m, u); bypassHelperG(brief) }
func bypassHelperG(b *briefs4contactus.ContactBrief) bool { return slices.Contains(b.Roles, "owner") }`},
	{name: "the map, by the id the resolver returned", file: "facade4contactus/new_route.go",
		src: `func bypassMapByID(m *dbo4contactus.ContactusSpaceDbo, u string) { id, _ := callerContact(m, u); _ = m.Contacts[id].Roles }`},
	{name: "the map, by the id the resolver returned (round-7 API)", file: "facade4contactus/new_route.go", compiles: true,
		src: `func bypassMapByContactID(m *dbo4contactus.ContactusSpaceDbo, u string) { id := callerContact(m, u).ContactID(); _ = m.Contacts[id].Roles }`},
	{name: "own loop over the briefs (as IsCurrentSpaceOwner did)", file: "facade4contactus/new_route.go", compiles: true,
		src: `func bypassOwnLoop(m *dbo4contactus.ContactusSpaceDbo, u string) { for _, c := range m.Contacts { if c.UserID == u && slices.Contains(c.Roles, "admin") { return } } }`},
	{name: "var declaration instead of assignment", file: "facade4contactus/new_route.go",
		src: `func bypassVar(m *dbo4contactus.ContactusSpaceDbo, u string) { var _, brief = callerContact(m, u); _ = brief.Roles }`},
	{name: "struct field", file: "facade4contactus/new_route.go",
		src: `func bypassStructField(p *dal4contactus.ContactusSpaceWorkerParams, c dal4contactus.ContactEntry) { var s struct{ brief *briefs4contactus.ContactBrief }; s.brief, _ = callerAuthorityOverContact(p, c); _ = s.brief.Roles }`},
	{name: "the session method the scan allows, from a new contactusext caller", file: "contactusext/invitus_contributor.go", compiles: true,
		src: `func bypassSession(s interface{ GetContactBriefByUserID(string) (string, *briefs4contactus.ContactBrief) }, u string) { _, b := s.GetContactBriefByUserID(u); _ = b.Roles }`},
	{name: "create_contact at a627a6f9, minimally rewritten", file: "facade4contactus/new_route.go", compiles: true,
		// As written it assigned 0 to b (so did not compile); the shape it
		// meant: the caller's brief looked up by an id held in a variable.
		src: `func bypassCreateContact(params *dal4contactus.ContactusSpaceWorkerParams, idOfCaller string) { b := params.SpaceModuleEntry.Data.GetContactBriefByContactID(idOfCaller); _ = b.IsSpaceMember() }`},
	// Round 7: what the type itself refuses.
	{name: "an unexported field of the caller's authority", file: "facade4contactus/new_route.go",
		src: `func bypassField(m *dbo4contactus.ContactusSpaceDbo, u string) { _ = callerContact(m, u).roles }`},
	{name: "a caller's authority forged from roles", file: "facade4contactus/new_route.go",
		src: `func bypassForge() { _ = authority4contactus.Caller{roles: []string{"owner"}} }`},
	{name: "a gate fed raw roles", file: "facade4contactus/new_route.go",
		src: `func bypassGate() { _ = authorizeOwnerGrant([]string{"owner"}, false) }`},
	{name: "the caller's brief out of the resolution", file: "facade4contactus/new_route.go",
		src: `func bypassBrief(m *dbo4contactus.ContactusSpaceDbo, u string) { var b *briefs4contactus.ContactBrief = callerContact(m, u); _ = b }`},
}

// The reviewer's eight snippets, each refused by the compiler or reported by
// the tripwire. The compile check builds this package with all of them added
// (go build -overlay) and requires a compile error inside each one that
// should not compile, and a clean build of the ones that do.
func TestReview7_ProvenBypassesDoNotCompileOrTripTheScan(t *testing.T) {
	const header = `package facade4contactus

import (
	"slices"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/facade4contactus/internal/authority4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
)

var _ = slices.Contains([]string{}, "")
var _ dal4contactus.ContactEntry
var _ dbo4contactus.ContactusSpaceDbo
var _ authority4contactus.Caller
var _ briefs4contactus.ContactBrief
`
	src := header
	lines := strings.Count(header, "\n") + 1
	firstLine := make([]int, len(reviewerBypasses))
	for i, b := range reviewerBypasses {
		firstLine[i] = lines
		src += b.src + "\n"
		lines += strings.Count(b.src, "\n") + 1
	}
	dir := t.TempDir()
	bypass := filepath.Join(dir, "bypass.go")
	require.NoError(t, os.WriteFile(bypass, []byte(src), 0o600))
	target, err := filepath.Abs("zz_review7_bypass.go")
	require.NoError(t, err)
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {target: bypass}})
	require.NoError(t, err)
	overlayPath := filepath.Join(dir, "overlay.json")
	require.NoError(t, os.WriteFile(overlayPath, overlay, 0o600))
	cmd := exec.Command("go", "build", "-overlay="+overlayPath, "-gcflags=-e", "-o", os.DevNull, ".")
	output, err := cmd.CombinedOutput()
	require.Error(t, err, "the bypasses compiled:\n%s", output)
	errorLines := map[int]string{}
	for _, m := range regexp.MustCompile(regexp.QuoteMeta(bypass)+`:(\d+):\d+: (.*)`).FindAllStringSubmatch(string(output), -1) {
		line, _ := strconv.Atoi(m[1])
		errorLines[line] = m[2]
	}
	for i, b := range reviewerBypasses {
		last := firstLine[i] + strings.Count(b.src, "\n")
		var errs []string
		for line := firstLine[i]; line <= last; line++ {
			if msg, ok := errorLines[line]; ok {
				errs = append(errs, msg)
			}
		}
		if b.compiles {
			require.Empty(t, errs, "%s compiles; the tripwire must report it", b.name)
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, b.file, "package p\n"+b.src, 0)
			require.NoError(t, err)
			require.NotEmpty(t, scanCallerAuthorityIn(fset, file, b.file), "the tripwire does not report %s", b.name)
		} else {
			require.NotEmpty(t, errs, "%s compiled:\n%s", b.name, output)
			for _, msg := range errs {
				require.NotContains(t, msg, "undefined: m", b.name)
			}
		}
	}
}

// Every assignment of a roles copy in the source goes through the one
// role-write primitive (S1). The test lists every site -- an assignment to a
// Roles field, a Roles field in a composite literal, AddRole or RemoveRole --
// with its justification, and fails on a site not listed.
func TestRoleWrites_EverySiteGoesThroughThePrimitive(t *testing.T) {
	sites := map[string]string{
		"contactusext/spaceus_contributor.go:BuildSpaceCreationRecords":             "creatorBrief.Roles = CreatorRoles(...): the brief, a new copy (fresh)",
		"contactusext/spaceus_contributor.go:newMemberContactEntryFromContactBrief": "member.Data.Roles = CreatorRoles(...): the document, a new copy (fresh)",
		"facade4contactus/create_contact.go:CreateContactTx":                        "contactDbo.Roles = roleWrite{...}.fresh: both new copies",
		"facade4contactus/create_member.go:CreateMember":                            "adds member to the GRANT of the create_contact request, not to a copy; create_contact writes both copies with fresh",
		"facade4contactus/ensure_space_member.go:ensureSpaceMemberTx":               "UserSpaceBrief{Roles: userRoles}: ontoUserBrief (existing) or fresh (new)",
		"facade4contactus/ensure_space_member.go:updateContactMembershipRoles":      "document and brief: grant.onto",
		"facade4contactus/membership_end.go:endMemberships":                         "document and brief: revokeAuthority.onto",
		"facade4contactus/membership_end.go:repointUserSpaceBrief":                  "the user brief repointed at a surviving contact: confersMembership's fresh",
		"facade4contactus/remove_member.go:removeSpaceMemberTx":                     "the document: roleWrite{revoke: member}.onto",
		"facade4contactus/set_contact_status.go:restoredBrief":                      "the restored brief, a new copy: fresh",
		"facade4contactus/update_contact_roles.go:updateContactRoles":               "document and brief: the request's roleWrite.onto (and ex-member, onto)",
		"facade4contactus/update_contact_roles.go:writeContactRolesChange":          "each user brief: the request's ontoUserBrief, computed in updateContactRoles",
	}
	found := map[string]bool{}
	for _, pkg := range []string{"facade4contactus", "contactusext", "dal4contactus", "api4contactus"} {
		files, err := filepath.Glob(filepath.Join("..", pkg, "*.go"))
		require.NoError(t, err)
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			for _, fn := range roleWriteSites(t, path) {
				key := pkg + "/" + filepath.Base(path) + ":" + fn
				_, listed := sites[key]
				require.True(t, listed, "%s writes roles outside the list: route it through roleWrite and list it", key)
				found[key] = true
			}
		}
	}
	for key := range sites {
		require.True(t, found[key], "%s is listed but writes no roles any more", key)
	}
}

// roleWriteSites returns the functions of the file at path that assign a
// Roles field, set one in a composite literal, or call AddRole or RemoveRole.
func roleWriteSites(t *testing.T, path string) (functions []string) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	require.NoError(t, err)
	return roleWriteSitesIn(file)
}

func TestRoleWriteSites_FindsEveryShape(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "x.go", `package p
var x = 1
func a() { b.Roles = r }
func c() { b.RolesField.Roles, d = r, 1 }
func e() { _ = T{Roles: r} }
func f() { b.AddRole("x") }
func g() { b.RemoveRole("x"); h() }
func i() { _ = T{Name: n}; v = b.Roles; _ = []int{1} }
`, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"a", "c", "e", "f", "g"}, roleWriteSitesIn(file))
}

func roleWriteSitesIn(file *ast.File) (functions []string) {
	isRoles := func(expr ast.Expr) bool {
		sel, ok := expr.(*ast.SelectorExpr)
		return ok && sel.Sel.Name == "Roles"
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		writes := false
		ast.Inspect(fn, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				writes = writes || slices.ContainsFunc(n.Lhs, isRoles)
			case *ast.KeyValueExpr:
				if key, ok := n.Key.(*ast.Ident); ok && key.Name == "Roles" {
					writes = true
				}
			case *ast.CallExpr:
				if sel, ok := n.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "AddRole" || sel.Sel.Name == "RemoveRole") {
					writes = true
				}
			}
			return true
		})
		if writes {
			functions = append(functions, fn.Name.Name)
		}
	}
	return functions
}
