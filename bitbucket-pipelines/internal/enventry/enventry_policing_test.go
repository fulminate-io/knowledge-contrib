// SPDX-License-Identifier: Apache-2.0

//go:build policing

package enventry_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/enventry"
)

// enventry_policing_test.go — the declaration IS the closure, asserted by censusing the
// module's own source.
//
// A NAME THE COLLECTOR READS AND THE ENTRY OMITS IS A NAME THE CHILD DOES NOT
// HAVE. A stdio collector receives exactly the environment its config entry
// declares — the daemon copies nothing and adds nothing — and the install
// table is built from this declaration. So a name read but not declared is a
// variable an operator sets and the collector never sees, and a name declared
// but not read is a row in an install table that buys nothing.

// TestTheNamesReadAndTheNamesDeclaredAreTheSameSet is the census, over the
// module's own source.
//
// IT READS THE ARGUMENT OF EVERY ENVIRONMENT LOOKUP, so a name introduced
// somewhere else in the module — a new tuning knob, a proxy variable, a home
// directory — is a red here rather than a variable the install table never
// carries.
func TestTheNamesReadAndTheNamesDeclaredAreTheSameSet(t *testing.T) {
	read, unresolved := namesReadByTheModule(t)
	for _, site := range unresolved {
		t.Errorf("%s: an environment lookup takes an argument this census cannot resolve; a name "+
			"it cannot read is a name it cannot assert is declared", site)
	}

	// THE KNOWN POSITIVE. Without it, a census that resolved no constants would
	// find nothing read and pass while the module read three names.
	if len(read) == 0 {
		t.Fatal("the census found no environment lookup in the module at all; it is not reading " +
			"the source")
	}

	declared := map[string]bool{}
	for _, name := range enventry.Names() {
		declared[name] = true
	}
	for name := range read {
		if !declared[name] {
			t.Errorf("the module reads %q and this package does not declare it, so the install "+
				"table will not carry it and the child will not have it", name)
		}
	}
	for name := range declared {
		if !read[name] {
			t.Errorf("this package declares %q and no code in the module reads it", name)
		}
	}
}

// namesReadByTheModule is every environment variable name the module looks up,
// resolved through this package's own constants, and the file:line of every
// lookup whose argument it could not resolve, for the Test to fail on.
//
// THE LOOKUPS NAME CONSTANTS RATHER THAN LITERALS, which is the point of the
// declaration, so the census resolves a selector expression against this
// package's exported names rather than reading a string out of the call.
func namesReadByTheModule(t *testing.T) (names map[string]bool, unresolved []string) {
	t.Helper()
	constants := map[string]string{
		"UsernameVariable":     enventry.UsernameVariable,
		"AppPasswordVariable":  enventry.AppPasswordVariable,
		"HistoryDepthVariable": enventry.HistoryDepthVariable,
	}
	lookup := regexp.MustCompile(`^(Getenv|LookupEnv)$`)

	out := map[string]bool{}
	for _, path := range moduleGoFiles(t) {
		// TEST FILES ARE EXCLUDED. A test sets and reads names deliberately —
		// including names it plants to prove a refusal — and counting those would
		// make this census assert about the suite rather than about the collector.
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parsing %s: %v", path, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !lookup.MatchString(fn.Sel.Name) {
				return true
			}
			if len(call.Args) != 1 {
				return true
			}
			name, ok := resolveName(call.Args[0], constants)
			if !ok {
				unresolved = append(unresolved, fmt.Sprintf("%s:%d",
					relativeToModule(t, path), fset.Position(call.Args[0].Pos()).Line))
			}
			out[name] = true
			return true
		})
	}
	delete(out, "")
	return out, unresolved
}

// resolveName turns one lookup argument into the name it reads, and reports
// false on an argument this census cannot resolve so the caller fails loudly
// rather than skipping it.
func resolveName(arg ast.Expr, constants map[string]string) (string, bool) {
	switch expr := arg.(type) {
	case *ast.SelectorExpr:
		if value, known := constants[expr.Sel.Name]; known {
			return value, true
		}
	case *ast.BasicLit:
		if expr.Kind == token.STRING {
			value, err := strconv.Unquote(expr.Value)
			if err == nil {
				// A LITERAL IS ITSELF A FINDING and the census returns it rather
				// than ignoring it: the declaration exists so no site spells a name
				// itself, and the assertion above will name it.
				return value, true
			}
		}
	}
	return "", false
}

// moduleGoFiles is every Go file in the module, found by walking up to the
// go.mod this package belongs to.
func moduleGoFiles(t *testing.T) []string {
	t.Helper()
	root := moduleRoot(t)
	var files []string
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(path, ".go") {
			files = append(files, path)
		}
		return nil
	}); err != nil {
		t.Fatalf("walking the module: %v", err)
	}
	return files
}

// moduleRoot walks up from this package to the directory carrying go.mod.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("locating this package: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above this package; the census has no module to read")
		}
		dir = parent
	}
}

func relativeToModule(t *testing.T, path string) string {
	t.Helper()
	relative, err := filepath.Rel(moduleRoot(t), path)
	if err != nil {
		return path
	}
	return relative
}
