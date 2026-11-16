package facade4contactus

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// This is a review tripwire, not a type-system proof. Pin individual writes,
// including field-path and whole-record persistence, with their local value
// producers. A listed function grants no exemption to another write. The
// checked-in inventory is source text so reviewers can inspect each producer;
// changing it requires the same review as changing the persistence itself.
type rolePersistenceSite struct {
	Function string   `json:"function"`
	Write    string   `json:"write"`
	Sources  []string `json:"sources,omitempty"`
}

func TestRolePersistence_MatchesReviewedSitesAndProducers(t *testing.T) {
	var got []rolePersistenceSite
	for _, pkg := range []string{"facade4contactus", "contactusext", "dal4contactus", "api4contactus"} {
		files, err := filepath.Glob(filepath.Join("..", pkg, "*.go"))
		require.NoError(t, err)
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, path, nil, 0)
			require.NoError(t, err)
			got = append(got, rolePersistenceSites(fset, file, pkg+"/"+filepath.Base(path))...)
		}
	}
	data, err := os.ReadFile("testdata/role-persistence.json")
	require.NoError(t, err)
	var want []rolePersistenceSite
	require.NoError(t, json.Unmarshal(data, &want))
	require.Equal(t, want, got, "unreviewed role write, persistence boundary, or value producer")
}

func rolePersistenceSites(fset *token.FileSet, file *ast.File, path string) (sites []rolePersistenceSite) {
	printNode := func(n ast.Node) string {
		var b bytes.Buffer
		if err := format.Node(&b, fset, n); err != nil {
			panic(err)
		}
		return b.String()
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		var writes []ast.Node
		var assignments []*ast.AssignStmt
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ValueSpec:
				if len(n.Values) > 0 {
					lhs := make([]ast.Expr, len(n.Names))
					for i, name := range n.Names {
						lhs[i] = name
					}
					assignments = append(assignments, &ast.AssignStmt{Lhs: lhs, Tok: token.DEFINE, Rhs: n.Values})
				}
			case *ast.RangeStmt:
				if n.Key != nil {
					lhs := []ast.Expr{n.Key}
					if n.Value != nil {
						lhs = append(lhs, n.Value)
					}
					assignments = append(assignments, &ast.AssignStmt{Lhs: lhs, Tok: n.Tok, Rhs: []ast.Expr{&ast.UnaryExpr{Op: token.RANGE, X: n.X}}})
				}
			case *ast.AssignStmt:
				assignments = append(assignments, n)
				for _, lhs := range n.Lhs {
					if roleContainer(lhs) {
						writes = append(writes, n)
						break
					}
				}
			case *ast.KeyValueExpr:
				if id, ok := n.Key.(*ast.Ident); ok && slices.Contains([]string{"Roles", "ContactBrief", "ContactBase", "Contacts", "Spaces", "after"}, id.Name) {
					writes = append(writes, n)
				}
			case *ast.CallExpr:
				name := ""
				switch fun := n.Fun.(type) {
				case *ast.SelectorExpr:
					name = fun.Sel.Name
				case *ast.Ident:
					name = fun.Name
				}
				// Include dynamic paths and whole-object operations even when
				// their arguments do not spell "roles". Include delegated role
				// producers and update builders as independently reviewed sites.
				if slices.Contains([]string{"ByFieldName", "ByFieldPath", "Insert", "InsertMulti", "Set", "SetMulti", "Update", "UpdateMulti", "AddContact", "AddSpace", "AddRole", "RemoveRole", "onto", "ontoUserBrief", "fresh", "CreatorRoles", "updateContactBriefField"}, name) {
					writes = append(writes, n)
				}
			}
			return true
		})
		for _, write := range writes {
			// Conservative local def-use closure: all assignments to any
			// identifier used by the write, across branches and nested
			// closures. This pins aliases as well as the final sink expression.
			names := nodeNames(write)
			selected := make(map[*ast.AssignStmt]bool)
			for changed := true; changed; {
				changed = false
				for _, assignment := range assignments {
					if selected[assignment] || assignment == write {
						continue
					}
					for _, lhs := range assignment.Lhs {
						if !names[rootName(lhs)] {
							continue
						}
						selected[assignment], changed = true, true
						for name := range nodeNames(assignment) {
							names[name] = true
						}
						break
					}
				}
			}
			site := rolePersistenceSite{Function: path + ":" + fn.Name.Name, Write: printNode(write)}
			for _, assignment := range assignments {
				if selected[assignment] {
					site.Sources = append(site.Sources, printNode(assignment))
				}
			}
			sites = append(sites, site)
		}
	}
	return sites
}

func roleContainer(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		return slices.Contains([]string{"Roles", "ContactBrief", "ContactBase", "Contacts", "Spaces", "Data", "after"}, e.Sel.Name)
	case *ast.IndexExpr:
		return roleContainer(e.X)
	case *ast.StarExpr:
		// A pointer assignment can overwrite the entire role-bearing object.
		return true
	}
	return false
}

func rootName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return rootName(e.X)
	case *ast.IndexExpr:
		return rootName(e.X)
	case *ast.StarExpr:
		return rootName(e.X)
	}
	return ""
}

func nodeNames(node ast.Node) map[string]bool {
	names := make(map[string]bool)
	ast.Inspect(node, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			names[id.Name] = true
		}
		return true
	})
	return names
}

func TestRolePersistenceInventoryRejectsMutationsWithinListedFunction(t *testing.T) {
	scan := func(body string) []rolePersistenceSite {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "x.go", "package p\nfunc listed() {"+body+"}", 0)
		require.NoError(t, err)
		return rolePersistenceSites(fset, file, "x.go")
	}
	const safe = `roles := grant.onto(briefCopy, brief.Roles); brief.Roles = roles; update.ByFieldPath(path, roles)`
	baseline := scan(safe)
	for name, mutated := range map[string]string{
		"raw copy in listed function": safe + `; brief.Roles = contact.Data.Roles`,
		"field path only":             safe + `; update.ByFieldPath([]string{"contacts", id, "roles"}, contact.Data.Roles)`,
		"whole contact brief":         safe + `; update.ByFieldPath([]string{"contacts", id}, contact.Data.ContactBrief)`,
		"whole user spaces":           safe + `; update.ByFieldName("spaces", user.Spaces)`,
		"whole record":                safe + `; tx.Set(ctx, contact.Record)`,
		"whole object assignment":     safe + `; *brief = contact.Data.ContactBrief`,
		"producer alias changed":      strings.Replace(safe, "grant.onto(briefCopy, brief.Roles)", "contact.Data.Roles", 1),
		"dynamic field path":          safe + `; update.ByFieldPath(pathFromRequest, rolesFromRequest)`,
		"same number of writes":       strings.Replace(safe, "brief.Roles = roles", "brief.Roles = contact.Data.Roles", 1),
	} {
		t.Run(name, func(t *testing.T) { require.NotEqual(t, baseline, scan(mutated)) })
	}
	for _, declaration := range []string{"var roles = grant.onto(briefCopy, brief.Roles)", "for _, roles := range safeCopies"} {
		body := declaration + "; brief.Roles = roles"
		if strings.HasPrefix(declaration, "for") {
			body = declaration + " { brief.Roles = roles }"
		}
		mutated := strings.ReplaceAll(strings.ReplaceAll(body, "grant.onto(briefCopy, brief.Roles)", "contact.Data.Roles"), "safeCopies", "rawCopies")
		require.NotEqual(t, scan(body), scan(mutated), "declarations and range aliases must retain producer provenance")
	}
}
