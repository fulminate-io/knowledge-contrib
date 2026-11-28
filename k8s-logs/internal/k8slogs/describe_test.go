// SPDX-License-Identifier: Apache-2.0

package k8slogs

import (
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/framework"
)

// describe_test.go — THIS MODULE'S DECLARATION, checked against the module's own
// symbols rather than against a literal copy of it.
//
// A ROW THAT RETYPED THE DECLARATION WOULD PROVE NOTHING. The declaration is
// built from these symbols, so asserting it equals them again would be the same
// expression on both sides. What the rows below check is what two DIFFERENT
// symbols say about each other: the environment names this collector enumerates
// against the dispositions recorded for them, and the declaration as a whole
// against the framework gate that refuses a malformed one.

// TestDescribe_IsServable is the gate the collector's own main hits first: the
// framework refuses to build a server for a declaration that is incomplete, so a
// declaration that would fail an operator's install fails here instead. The
// framework's gate refuses an empty or duplicated type name; it refuses only a
// nil node vocabulary, so a non-empty one is asserted here, and so is a sorted
// environment, so one unchanged collector renders one byte-identical
// declaration.
func TestDescribe_IsServable(t *testing.T) {
	if _, err := framework.NewServer[Params](&Collector{}); err != nil {
		t.Fatalf("this collector's declaration must be servable: %v", err)
	}
	decl := (&Collector{}).Describe()
	if len(decl.NodeTypes) == 0 {
		t.Fatal("a collector that declares no node type refuses every node it emits at ingest")
	}
	if !slices.IsSortedFunc(decl.Environment, func(a, b framework.EnvDeclaration) int {
		return strings.Compare(a.Name, b.Name)
	}) {
		t.Error("the declared environment must be sorted, so one unchanged collector renders one byte-identical declaration")
	}
}

// TestDescribe_EveryEnumeratedEnvNameHasADisposition is the cross-check between
// two different symbols: the names this collector's own environment function
// enumerates, and the map that says what an installer must do with each.
//
// A NAME ADDED TO ONE AND NOT THE OTHER IS THE FAILURE THIS CATCHES, and it is
// the same failure the environment census catches across the repository — held
// here too, so a module author sees it in their own test run rather than in a
// CI leg over someone else's script.
func TestDescribe_EveryEnumeratedEnvNameHasADisposition(t *testing.T) {
	enumerated := envNamesForTest(t)
	if len(enumerated) == 0 {
		t.Fatal("this collector enumerates no environment names at all; the census below would pass vacuously")
	}
	for _, name := range enumerated {
		if _, ok := EnvDispositions[name]; !ok {
			t.Errorf("this collector reads %q and nothing says what an installer must do with it — "+
				"add a disposition row beside the name", name)
		}
	}
}

// envNamesForTest is the module's own environment enumeration for the platform
// an installer targets, out of cluster — the shape whose names an installed
// entry carries.
func envNamesForTest(t *testing.T) []string {
	t.Helper()
	names, err := EnvNames("linux", false)
	if err != nil {
		t.Fatalf("enumerating the declared environment: %v", err)
	}
	return names
}
