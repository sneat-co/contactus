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

// callerResolvers are the functions of invariant 6 of user_binding.go: the
// one resolution of a caller's authority (callerAuthorityIn) and its two
// entry points. A brief they return is read only through authorityRoles,
// canManageMembership, callerIsSpaceMember and callerMembershipEnded.
var callerResolvers = map[string]bool{"callerContact": true, "callerAuthorityOverContact": true, "callerAuthorityIn": true}

// resolvingFromBriefs are the calls that resolve a user from the briefs
// themselves; outside user_binding.go they would be a second resolution.
var resolvingFromBriefs = map[string]bool{"contactIDsBoundToUser": true, "sortLeastAuthorityFirst": true, "GetContactBriefByUserID": true}

// rolesOfABrief are the selectors that read a brief's roles directly.
var rolesOfABrief = map[string]bool{"Roles": true, "RolesField": true, "HasRole": true, "IsSpaceMember": true}

// briefResolutionNotForAuthority are the files allowed to resolve a user from
// the briefs, and why each is not an authority decision of this repository.
var briefResolutionNotForAuthority = map[string]string{
	"contactusext/userus_contributor.go":  "sets the country of the user's own contact; decides no authority",
	"facade4contactus/membership_end.go":  "readBoundUsers lists the briefs of the TARGET user whose membership ends, to find a surviving one; no caller's authority",
	"contactusext/invitus_contributor.go": "the SpaceContactsSession method facade4invitus calls; invitus resolves its own callers (contactBriefByUserID), see the invitus gap issue",
}

// TestCallerAuthority_OneResolution pins invariant 6 of user_binding.go:
// there is exactly ONE way to obtain a caller's authority. It scans every
// non-test source file of facade4contactus and contactusext and fails when a
// file other than user_binding.go resolves a user from the briefs itself, or
// reads the roles of a brief returned by a caller resolver directly (as
// create_contact read the raw roles of an excluded admin, Fable review round
// 5, blocker 2).
func TestCallerAuthority_OneResolution(t *testing.T) {
	var problems []string
	for _, dir := range []string{".", "../contactusext"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		require.NoError(t, err)
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") || filepath.Base(path) == "user_binding.go" {
				continue
			}
			name := filepath.Join(filepath.Base(map[string]string{".": "facade4contactus", "../contactusext": "contactusext"}[dir]), filepath.Base(path))
			problems = append(problems, scanCallerAuthority(t, path, name)...)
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
	// Per function: the names bound from a caller resolver (the scan is
	// syntactic; a name shadowed inside the function counts too, which only
	// errs on the strict side).
	resolvedIn := func(fn *ast.FuncDecl) map[string]bool {
		names := map[string]bool{}
		ast.Inspect(fn, func(n ast.Node) bool {
			if assign, ok := n.(*ast.AssignStmt); ok && len(assign.Rhs) == 1 {
				if call, ok := assign.Rhs[0].(*ast.CallExpr); ok && callerResolvers[callee(call)] {
					for _, lhs := range assign.Lhs {
						if id, ok := lhs.(*ast.Ident); ok && id.Name != "_" {
							names[id.Name] = true
						}
					}
				}
			}
			return true
		})
		return names
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		resolved := resolvedIn(fn)
		ast.Inspect(fn, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if name := callee(n); resolvingFromBriefs[name] {
					if _, allowed := briefResolutionNotForAuthority[fileName]; !allowed {
						problems = append(problems, fset.Position(n.Pos()).String()+": "+name+" resolves a user from the briefs outside user_binding.go")
					}
				}
			case *ast.SelectorExpr:
				if id, ok := n.X.(*ast.Ident); ok && resolved[id.Name] && rolesOfABrief[n.Sel.Name] {
					problems = append(problems, fset.Position(n.Pos()).String()+": "+id.Name+"."+n.Sel.Name+" reads the roles of a caller's brief directly")
				}
			}
			return true
		})
	}
	return problems
}

// The scan itself: it finds both kinds of violation, and nothing in code
// that goes through the one resolution.
func TestCallerAuthority_OneResolution_ScanFindsViolations(t *testing.T) {
	scan := func(name, src string) []string {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, src, 0)
		require.NoError(t, err)
		return scanCallerAuthorityIn(fset, file, name)
	}
	require.Len(t, scan("facade4contactus/x.go", `package p
func f() {
	_, brief := callerContact(m, u)
	_ = brief.Roles
	_ = brief.IsSpaceMember()
	_ = contactIDsBoundToUser(m, u)
	_ = m.GetContactBriefByUserID(u)
}`), 4)
	require.Empty(t, scan("facade4contactus/y.go", `package p
func f() {
	brief, _ := callerAuthorityOverContact(p, c)
	_ = authorityRoles(brief)
	_ = canManageMembership(brief)
	other := m.Contacts[id]
	_ = other.Roles
	g()()
}`))
	require.Empty(t, scan("contactusext/userus_contributor.go", `package p
func f() { _, _ = m.GetContactBriefByUserID(u) }`))
}
