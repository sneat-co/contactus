package facade4contactus

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Invariant 6 of user_binding.go is enforced by the COMPILER: a caller's
// authority is an authority4contactus.Caller, whose fields are unexported and
// which holds no brief, and every gate takes one
// (TestReview7_ProvenBypassesDoNotCompile). What the compiler cannot see is a
// second resolution written from scratch against the module record -- a loop
// over the briefs matching a user id, or the roles of a brief looked up by an
// id held in a variable. This scan is a TRIPWIRE for those shapes only: it is
// syntactic and per function, and it does not prove the invariant.

// resolvingFromBriefs are the calls that resolve a user from the briefs.
var resolvingFromBriefs = map[string]bool{"contactIDsBoundToUser": true, "ContactIDsBoundToUser": true, "GetContactBriefByUserID": true}

// rolesOfABrief are the selectors that read a brief's roles.
var rolesOfABrief = map[string]bool{"Roles": true, "RolesField": true, "HasRole": true, "IsSpaceMember": true}

// briefResolutionNotForAuthority are the FUNCTIONS (file:function) allowed
// to resolve a user from the briefs, and why each is not a second resolution
// of a caller's authority.
var briefResolutionNotForAuthority = map[string]string{
	"dal4contactus/caller_bindings.go:ValidateCallerBindings":             "loads all candidate documents to validate binding consistency; never derives roles or grants authority",
	"contactusext/userus_contributor.go:CollectUserContactCountryUpdates": "sets the country of the user's own contact; decides no authority",
	"contactusext/invitus_contributor.go:GetContactBriefByUserID":         "the SpaceContactsSession method facade4invitus calls; invitus resolves its own callers (contactBriefByUserID), see the invitus gap issue",
	"facade4contactus/membership_end.go:readBoundUsers":                   "lists the briefs of the TARGET user whose membership ends, to find a surviving one; no caller's authority",
	"facade4contactus/user_binding.go:refuseSecondUserBinding":            "the one-binding rule: any brief bound to the user counts; no authority",
	"facade4contactus/user_binding.go:contactIDsBoundToUser":              "the wrapper of authority4contactus.ContactIDsBoundToUser",
	"facade4contactus/current_owner_contact.go:IsCurrentSpaceOwner":       "counts the briefs bound to the user (exactly one); the authority is read from callerContact",
	"dal4contactus/authority_events.go:readCurrentMemberAuthority":        "proves the reciprocal membership of the TARGET contact by its id parameter, member on every copy; decides no caller's authority",
}

// TestCallerAuthority_ScanTripwire scans every non-test source file of the
// module's packages but the internal authority package.
func TestCallerAuthority_ScanTripwire(t *testing.T) {
	var problems []string
	for _, pkg := range []string{"facade4contactus", "contactusext", "dal4contactus", "api4contactus", "dbo4contactus", "dto4contactus"} {
		files, err := filepath.Glob(filepath.Join("..", pkg, "*.go"))
		require.NoError(t, err)
		require.NotEmpty(t, files, pkg)
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			problems = append(problems, scanCallerAuthority(t, path, pkg+"/"+filepath.Base(path))...)
		}
	}
	require.Empty(t, problems, "invariant 6 of user_binding.go: one resolution of a caller's authority")
}

func scanCallerAuthority(t *testing.T, path, name string) (problems []string) {
	t.Helper()
	source, err := os.ReadFile(path)
	require.NoError(t, err)
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, source, 0)
	require.NoError(t, err)
	return scanCallerAuthorityIn(fset, file, name)
}

func scanCallerAuthorityIn(fset *token.FileSet, file *ast.File, fileName string) (problems []string) {
	callee := func(call *ast.CallExpr) string {
		switch fun := call.Fun.(type) {
		case *ast.Ident:
			return fun.Name
		case *ast.SelectorExpr:
			return fun.Sel.Name
		}
		return ""
	}
	// byHeldID: a brief looked up by an id held in a variable -- X.Contacts[id]
	// or GetContactBriefByContactID(id) -- rather than by a target's own id
	// (contact.ID, request.ContactID).
	byHeldID := func(expr ast.Expr) bool {
		switch e := expr.(type) {
		case *ast.IndexExpr:
			sel, ok := e.X.(*ast.SelectorExpr)
			_, isIdent := e.Index.(*ast.Ident)
			return ok && sel.Sel.Name == "Contacts" && isIdent
		case *ast.CallExpr:
			if callee(e) == "GetContactBriefByContactID" && len(e.Args) == 1 {
				_, isIdent := e.Args[0].(*ast.Ident)
				return isIdent
			}
		}
		return false
	}
	report := func(n ast.Node, what string) {
		problems = append(problems, fset.Position(n.Pos()).String()+": "+what)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		_, allowed := briefResolutionNotForAuthority[fileName+":"+fn.Name.Name]
		// Names bound to a brief looked up by a held id (conservatively:
		// every name of an assignment or declaration one of whose values is).
		held := map[string]bool{}
		bind := func(names []ast.Expr, values []ast.Expr) {
			for _, value := range values {
				if byHeldID(value) {
					for _, name := range names {
						if id, ok := name.(*ast.Ident); ok && id.Name != "_" {
							held[id.Name] = true
						}
					}
				}
			}
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				bind(n.Lhs, n.Rhs)
			case *ast.ValueSpec:
				names := make([]ast.Expr, len(n.Names))
				for i, name := range n.Names {
					names[i] = name
				}
				bind(names, n.Values)
			}
			return true
		})
		ast.Inspect(fn, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if name := callee(n); resolvingFromBriefs[name] && !allowed {
					report(n, name+" resolves a user from the briefs")
				}
			case *ast.RangeStmt:
				if sel, ok := n.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "Contacts" && !allowed {
					ast.Inspect(n.Body, func(m ast.Node) bool {
						if s, ok := m.(*ast.SelectorExpr); ok && (s.Sel.Name == "UserID" || s.Sel.Name == "GetUserID") {
							report(m, "a loop over the briefs matches a user: a second resolution")
							return false
						}
						return true
					})
				}
			case *ast.SelectorExpr:
				if !rolesOfABrief[n.Sel.Name] {
					break
				}
				if allowed {
					break
				}
				if id, ok := n.X.(*ast.Ident); ok && held[id.Name] {
					report(n, id.Name+"."+n.Sel.Name+" reads the roles of a brief looked up by a held id")
				} else if byHeldID(n.X) {
					report(n, n.Sel.Name+" read on a brief looked up by a held id")
				}
			}
			return true
		})
	}
	return problems
}

// The tripwire itself: what it reports, and what it lets through.
func TestCallerAuthority_ScanTripwire_FindsItsShapes(t *testing.T) {
	scan := func(name, src string) []string {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, src, 0)
		require.NoError(t, err)
		return scanCallerAuthorityIn(fset, file, name)
	}
	require.Len(t, scan("facade4contactus/x.go", `package p
func f() {
	_ = contactIDsBoundToUser(m, u)
	_ = m.GetContactBriefByUserID(u)
	for _, c := range m.Contacts { _ = c.GetUserID() }
	_ = m.Contacts[id].HasRole("owner")
	var b = m.GetContactBriefByContactID(id)
	_ = b.RolesField
}`), 5)
	require.Empty(t, scan("facade4contactus/y.go", `package p
var x = 1
func f() {
	_ = callerAuthorityOverContact(p, c).Roles()
	_ = m.GetContactBriefByContactID(contact.ID).Roles
	brief := m.Contacts[request.ContactID]
	_ = brief.Roles
	for id := range m.Contacts { _ = id }
	g()()
}`))
	require.Empty(t, scan("contactusext/userus_contributor.go", `package p
func CollectUserContactCountryUpdates() { _, _ = m.GetContactBriefByUserID(u) }`))
	require.NotEmpty(t, scan("contactusext/userus_contributor.go", `package p
func another() { _, _ = m.GetContactBriefByUserID(u) }`), "the allow-list is per function, not per file")
}
