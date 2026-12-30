package integration_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Keep feature authorization on every protected registration, including aliases.
// Resource-specific checks are tested separately against the live database.
// Routes live in internal/router (one file per module); cmd/server only wires
// the container up.
func TestProtectedRoutePermissionCoverage(t *testing.T) {
	files, err := filepath.Glob("../../internal/router/*.go")
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		sources = append(sources, name)
	}
	if len(sources) < 10 {
		t.Fatalf("expected per-module router files, found %d", len(sources))
	}

	count := 0
	scanned := 0
	for _, name := range sources {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "api.") {
			continue
		}
		scanned++
		file, err := parser.ParseFile(token.NewFileSet(), name, raw, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			receiver, ok := selector.X.(*ast.Ident)
			if !ok || receiver.Name != "api" {
				return true
			}
			switch selector.Sel.Name {
			case "GET", "POST", "PUT", "PATCH", "DELETE":
			default:
				return true
			}
			count++
			literal, ok := call.Args[0].(*ast.BasicLit)
			if !ok {
				t.Errorf("%s: nonliteral API path requires review", name)
				return true
			}
			path, _ := strconv.Unquote(literal.Value)
			// /auth/* is self-service: it acts on the caller's own session,
			// MFA or password, so a feature permission would be wrong.
			if strings.HasPrefix(path, "/auth/") {
				return true
			}
			guarded := false
			for _, argument := range call.Args[1:] {
				middleware, ok := argument.(*ast.CallExpr)
				if !ok {
					continue
				}
				gate, ok := middleware.Fun.(*ast.SelectorExpr)
				if !ok {
					continue
				}
				if gate.Sel.Name == "RequirePermission" || gate.Sel.Name == "RequireAnyPermission" || gate.Sel.Name == "RequireRole" {
					guarded = true
				}
			}
			if !guarded {
				t.Errorf("%s: %s %s has no feature/role authorization", name, selector.Sel.Name, path)
			}
			return true
		})
	}
	if scanned < 10 {
		t.Fatalf("route scan inspected only %d router files", scanned)
	}
	if count < 200 {
		t.Fatalf("route scan unexpectedly covered only %d endpoints", count)
	}
	t.Logf("checked feature/role authorization on %d protected route registrations in %d files", count, scanned)
}
