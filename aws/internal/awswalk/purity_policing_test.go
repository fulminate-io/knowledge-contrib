// SPDX-License-Identifier: Apache-2.0

//go:build policing

package awswalk

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// purity_policing_test.go — THE ONE THING THE COMPILER DOES NOT ENFORCE about
// this module's dependencies.
//
// THE COMPILER ALREADY REFUSES THE HALF THAT MATTERS MOST: an import of
// cmd/knowledge/internal or cmd/knowledge-server/internal from here fails to
// build, with "use of internal package ... not allowed", so no test is owed for
// it. What the compiler does NOT catch is a require on the ROOT module or on
// gen/, both of which are importable and would make this collector depend on the
// client's generated wire types rather than on the collectorclient module's own
// copy of the published proto's bindings.
//
// AND IT DOES NOT CATCH THE OTHER DIRECTION EITHER: `go mod tidy` DROPS a require
// nothing imports, so a refactor that stopped importing collectorclient would
// leave this module with no require on it at all — which builds fine inside the
// workspace and cannot be tidied outside it. So the assertion runs in BOTH
// directions, and neither half is satisfied by the other.

// modFilePath is this module's go.mod, two directories up from internal/awswalk.
// It resolves inside this module's root, so the go tool records the read and an
// edit to it re-runs this test.
const modFilePath = "../../go.mod"

func TestPurity_RequiresTheClientModuleAndNothingElseOfOurs(t *testing.T) {
	body, err := os.ReadFile(filepath.FromSlash(modFilePath))
	if err != nil {
		t.Fatalf("read %s: %v", modFilePath, err)
	}
	text := string(body)

	const clientModulePath = "github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	// DIRECTION ONE: the collectorclient require is present. Without it `go mod
	// tidy` has dropped the dependency this module is built on.
	if !strings.Contains(text, clientModulePath) {
		t.Errorf("%s carries no require on %s; `go mod tidy` drops a require nothing imports, so this module "+
			"would build inside the workspace and fail to resolve outside it", modFilePath, clientModulePath)
	}
	// AND ITS REPLACE, which is what makes the require resolve to the in-tree
	// module rather than to a published version that does not exist.
	if !strings.Contains(text, "replace "+clientModulePath+" => ../common/collectorclient") {
		t.Errorf("%s carries no `replace %s => ../common/collectorclient`; the bare require resolves to a version "+
			"that was never published", modFilePath, clientModulePath)
	}

	// DIRECTION TWO: nothing ELSE of ours. Each of these is importable — no
	// compiler refuses it — and each would make this collector depend on the
	// client's or the server's Go types.
	forbidden := map[string]string{
		"github.com/fulminate-io/knowledge/cmd/knowledge\n":      "the client module",
		"github.com/fulminate-io/knowledge/cmd/knowledge/server": "the server module",
	}
	for path, what := range forbidden {
		if strings.Contains(text, path) {
			t.Errorf("%s requires %s (%s); a collector reaches the client through the collector service and "+
				"requires nothing of ours but the collectorclient module", modFilePath, path, what)
		}
	}
	// THE ROOT MODULE takes its own check, because its path is a PREFIX of the
	// collectorclient module's and a naive substring test would report that
	// require as a root require on every run.
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "github.com/fulminate-io/knowledge" {
			t.Errorf("%s requires the ROOT module (%s); that is the client's generated wire contract, and this "+
				"collector takes its bindings from the collectorclient module", modFilePath, strings.TrimSpace(line))
		}
	}
}

// TestPurity_TheModuleResolvesOutsideTheWorkspace is the gate the go.work file
// hides.
//
// WHAT WENT WRONG WITHOUT IT. Inside the workspace, go.work resolves every
// import whether or not this module's own go.mod is honest about them, so
// `go build ./...` and `go test ./...` both passed while thirty-seven direct
// requirements sat in the `// indirect` block and the test build was missing a
// dependency outright: `GOWORK=off go test ./...` answered "go: updates to go.mod
// needed". The module was therefore not independently buildable, which is the one
// property a peer-consumer collector module is supposed to have — a consumer
// vendoring it has no go.work.
//
// IT ASSERTS THE FILE, NOT A SUBPROCESS. Running `go mod tidy` from a test would
// WRITE to the module under test, and running `go list -m` in a clean-module check
// costs a network resolve on a cold cache. The property that actually broke is
// visible in the file: a package this module IMPORTS must not be marked indirect.
func TestPurity_TheModuleResolvesOutsideTheWorkspace(t *testing.T) {
	body, err := os.ReadFile(filepath.FromSlash(modFilePath))
	if err != nil {
		t.Fatalf("read %s: %v", modFilePath, err)
	}

	direct := directImports(t)
	if len(direct) == 0 {
		t.Fatal("this package imports no external modules, which cannot be true of an AWS collector; the " +
			"import scan is broken and the assertion below would pass on nothing")
	}

	indirect := indirectRequires(string(body))
	var mismarked []string
	for _, imported := range direct {
		if indirect[imported] {
			mismarked = append(mismarked, imported)
		}
	}
	sort.Strings(mismarked)
	if len(mismarked) > 0 {
		t.Errorf("%d module(s) this package IMPORTS BY NAME are marked `// indirect` in %s:\n  %s\n\n"+
			"The marker is a statement about the dependency graph and it is false for these. Inside the "+
			"workspace nothing notices, because go.work resolves the imports regardless; outside it "+
			"`GOWORK=off go test ./...` refuses the module. Run `GOWORK=off go mod tidy` in the module root.",
			len(mismarked), modFilePath, strings.Join(mismarked, "\n  "))
	}
}

// directImports returns the external module paths this package imports, taking
// the aws-sdk-go-v2 convention that a service package IS its own module.
func directImports(t *testing.T) []string {
	t.Helper()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read the package directory: %v", err)
	}
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, e.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", e.Name(), err)
		}
		for _, spec := range file.Imports {
			path := strings.Trim(spec.Path.Value, `"`)
			if !strings.Contains(path, ".") {
				continue // a standard-library package has no dot in its first segment
			}
			// A /types OR /document SUB-PACKAGE belongs to its service's module,
			// so the require is on the parent path.
			for _, suffix := range []string{"/types", "/document"} {
				path = strings.TrimSuffix(path, suffix)
			}
			seen[path] = true
		}
	}
	out := make([]string, 0, len(seen))
	for path := range seen {
		out = append(out, path)
	}
	sort.Strings(out)
	return out
}

// indirectRequires returns the set of module paths go.mod marks `// indirect`.
func indirectRequires(text string) map[string]bool {
	out := map[string]bool{}
	for line := range strings.SplitSeq(text, "\n") {
		if !strings.Contains(line, "// indirect") {
			continue
		}
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 2 {
			out[strings.TrimPrefix(fields[0], "require ")] = true
		}
	}
	return out
}
