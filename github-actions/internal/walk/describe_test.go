// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/framework"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/walk"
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

// TestDescribe_DeclaresThePersonEdgesAndOnlyTheContractNodeType is R3, and both
// halves are written as LITERALS because both are contracts with the server
// rather than restatements of this module's own symbols.
//
// THE EDGE HALF. The server refuses an undeclared EDGE type by name on the first
// chunk, exactly as it refuses an undeclared node type, so a class emitted by the
// walk and missing from this list is every collect of this collector failing at
// ingest. Declaring one means growing the edge vocabulary; the declaration is
// read from it and needs no edit of its own, which is precisely why nothing
// would have noticed a class added to the walk and not to the vocabulary.
//
// THE NODE HALF IS AN ABSENCE, AND IT IS THE MORE IMPORTANT OF THE TWO. This
// collector emits ONE contract node type and puts the kind of thing each resource
// is in metadata. Declaring the kinds here published a vocabulary no node ever
// carries and the server's gate refused the first chunk of every collect; adding
// `user` to this list because a user is now a first-class thing in the graph
// would reproduce that defect exactly.
func TestDescribe_DeclaresThePersonEdgesAndOnlyTheContractNodeType(t *testing.T) {
	decl := walk.Collector{}.Describe()

	if want := []string{"cicd-resource"}; !slices.Equal(decl.NodeTypes, want) {
		t.Errorf(`the declaration names the node types %v, want exactly %v.
The kinds — user among them — ride the resource_type metadata key on every node, and a kind declared here is a type the server's gate refuses on ingest because no node carries it.`, decl.NodeTypes, want)
	}

	for _, want := range []string{"ATTRIBUTED_TO", "INITIATED_BY", "CREATED_BY"} {
		if !slices.Contains(decl.EdgeTypes, want) {
			t.Errorf("the declaration does not name the edge type %q; the walk emits it and the "+
				"server refuses an undeclared edge type by name. It declares %v",
				want, decl.EdgeTypes)
		}
	}
	// The known positive for the matcher: a class this collector does not emit is
	// absent, so an assertion that passed against any declaration would not pass
	// here.
	if slices.Contains(decl.EdgeTypes, "RUNS_IN") {
		t.Error("the declaration names RUNS_IN, which nothing this collector reads can produce")
	}
}
