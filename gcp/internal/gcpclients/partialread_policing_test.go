// SPDX-License-Identifier: Apache-2.0

//go:build policing

package gcpclients

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOnlySignallessListsDrainWithoutASignal is the census that pairs the table
// above to the code. It parses the production listers and counts every `drain`
// call whose second argument is the literal nil.
//
// THE COUNT IS AN EQUALITY, NOT A CEILING. It was a ceiling against the size of
// the allowlist, which is a different and much weaker number: eighteen lists are
// recorded as signalless and only ten drain calls pass nil, because eight of
// those lists are paged by callback or drained through a helper rather than
// through `drain` at all. A ceiling of eighteen therefore tolerated eight NEW
// signalless drains before it said anything.
const signallessDrainCalls = 10

func TestOnlySignallessListsDrainWithoutASignal(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("locating the package: %v", err)
	}

	var (
		withSignal int
		withoutOne int
	)
	for _, name := range []string{"compute_listers.go", "service_listers.go", "rest_listers.go"} {
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, name), nil, 0)
		if err != nil {
			t.Fatalf("parsing %s: %v", name, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			ident, ok := call.Fun.(*ast.Ident)
			if !ok || ident.Name != "drain" || len(call.Args) != 2 {
				return true
			}
			if arg, ok := call.Args[1].(*ast.Ident); ok && arg.Name == "nil" {
				withoutOne++
			} else {
				withSignal++
			}
			return true
		})
	}

	// THE KNOWN POSITIVE. Without it a parse that matched nothing would pass
	// both assertions silently.
	if withSignal == 0 {
		t.Fatal("the census found no drain call carrying a signal at all; it is not reading the " +
			"listers, and the assertion below would check nothing")
	}

	if withoutOne != signallessDrainCalls {
		t.Errorf("%d drain calls pass no page signal, and %d are accounted for. A drain added "+
			"without a signal is a partial-read channel the axis lost silently; a drain that "+
			"gained one is a row this constant must be re-derived for.",
			withoutOne, signallessDrainCalls)
	}
	for name, reason := range signallessLists {
		if strings.TrimSpace(reason) == "" {
			t.Errorf("%q is recorded as signalless with no reason", name)
		}
	}
}
