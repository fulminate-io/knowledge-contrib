// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/framework"
	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/walk"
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

// TestDescribe_TheDeclaredEnvironmentIsSorted: one unchanged collector renders
// one byte-identical declaration, so the installer table generated from it does
// not reorder itself between runs, though the names are read in consultation
// order. That each declared name carries its class is the framework gate's
// check, through TestDescribe_IsServable.
func TestDescribe_TheDeclaredEnvironmentIsSorted(t *testing.T) {
	declared := walk.Collector{}.Describe().Environment
	if len(declared) < 2 {
		t.Fatalf("the declaration carries %d environment rows; an order check over fewer than two "+
			"would pass vacuously", len(declared))
	}
	if !slices.IsSortedFunc(declared, func(a, b framework.EnvDeclaration) int {
		return strings.Compare(a.Name, b.Name)
	}) {
		t.Errorf("the declared environment must be sorted by name, so one unchanged collector renders "+
			"one byte-identical declaration: %v", declared)
	}
}
