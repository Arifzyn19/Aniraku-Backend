package v1

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// TestServiceRoleClientStaysInNotifier pins the persistence boundary from
// Phase 03. supabaseRequest sends the caller's JWT, so RLS scopes every row;
// supabaseServiceRequest sends the service key and bypasses RLS entirely.
// Only the background notifier may use the privileged client. A handler that
// reached for it would silently read or write across users, which is the one
// mistake this package cannot catch at runtime.
func TestServiceRoleClientStaysInNotifier(t *testing.T) {
	const allowed = "notify.go"

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}

	calls := map[string]int{}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "supabaseServiceRequest" {
				return true
			}
			calls[name]++
			return true
		})
	}

	for name := range calls {
		if name != allowed {
			t.Errorf("%s calls supabaseServiceRequest; the service-role client bypasses RLS and is reserved for %s", name, allowed)
		}
	}
	// Guard against a vacuous pass after a rename or a move out of the package.
	if calls[allowed] == 0 {
		t.Fatalf("no supabaseServiceRequest call found in %s; update this test if the privileged path moved", allowed)
	}
}
