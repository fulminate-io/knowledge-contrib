// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"slices"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/enventry"
	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/walk"
	"github.com/fulminate-io/knowledge-contrib/framework"
)

// describe_test.go — THIS MODULE'S DECLARATION, checked against the module's own
// symbols rather than against a literal copy of it.
//
// A ROW THAT RETYPED THE DECLARATION WOULD PROVE NOTHING. The declaration is
// built from these symbols, so asserting it equals them again would be the same
// expression on both sides. What the rows below check is what two DIFFERENT
// symbols say about each other, and what the framework gate says about the whole.

// TestDescribe_IsServable is the gate this collector's own main hits first: the
// framework refuses to build a server for an incomplete declaration, so a
// declaration that would fail an operator's install fails here instead.
func TestDescribe_IsServable(t *testing.T) {
	if _, err := framework.NewServer[walk.Params](walk.Collector{}); err != nil {
		t.Fatalf("this collector's declaration must be servable: %v", err)
	}
}

// TestDescribe_EveryEnvironmentNameCarriesItsClass checks how describe.go builds
// the environment rows from the names this collector reads and the map that says
// what an installer must do with each: one row per name, each row carrying a
// non-empty class equal to the map's, and the rows sorted. A name the map does
// not class reads as an empty class on the row, and the non-empty check is what
// fails on it.
func TestDescribe_EveryEnvironmentNameCarriesItsClass(t *testing.T) {
	declared := walk.Collector{}.Describe().Environment
	names := enventry.Names()
	if len(names) == 0 {
		t.Fatal("this collector enumerates no environment names at all; the row below would pass vacuously")
	}
	if len(declared) != len(names) {
		t.Fatalf("the declaration carries %d environment rows and this collector reads %d names", len(declared), len(names))
	}
	classes := enventry.Classes()
	for _, row := range declared {
		if !slices.Contains(names, row.Name) {
			t.Errorf("the declaration names %q, which this collector's own environment source does not read", row.Name)
			continue
		}
		if row.Class == "" {
			t.Errorf("the declaration gives %q no class; this collector's own table does not class it", row.Name)
			continue
		}
		if want := string(classes[row.Name]); row.Class != want {
			t.Errorf("the declaration gives %q the class %q; this collector's own table says %q", row.Name, row.Class, want)
		}
	}
	if !slices.IsSortedFunc(declared, func(a, b framework.EnvDeclaration) int {
		switch {
		case a.Name < b.Name:
			return -1
		case a.Name > b.Name:
			return 1
		default:
			return 0
		}
	}) {
		t.Error("the declared environment must be sorted, so one unchanged collector renders one byte-identical declaration")
	}
}
