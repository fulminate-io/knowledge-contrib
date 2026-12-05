// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/walk"
)

// declaration_emission_test.go — THE DECLARED VOCABULARY AND THE EMITTED ONE,
// DRIVEN IN ONE PROCESS.
//
// WHY IT DID NOT EXIST AND WHAT THAT COST. This module declared the RESOURCE-KIND
// list on the describe tool's `node_types` while every node its builder produces
// carries the ONE contract node type. Both halves had their own passing tests:
// the enumerations' parity rows check the kind floor against the walk's
// intermediate result, and the describe rows check that a declaration is served
// and is well formed. Neither ever put an EMITTED node beside the DECLARED
// vocabulary, so the contradiction was invisible until the server's
// undeclared-type gate refused the first chunk of every live collect and the
// module was non-functional end to end.
//
// THE SEAM IS THE WALK, not the builder: what the server compares against the
// registered declaration is the node type on the contract node the walk returns,
// so that is what this reads. Both sides are the shipped ones — the shipped
// Describe, and a whole walk over this package's recorded workspace.
//
// WHAT IT DELIBERATELY DOES NOT CLAIM. It does not assert that every declared
// EDGE type is emitted: this fixture is one small workspace and the whole-
// vocabulary corpus lives with the enumerations, whose parity rows already close
// that direction. What it closes is the direction the defect took — a declared
// set and an emitted set that are not the same set.

// walkTheRecordedWorkspace runs one whole walk over the recorded workspace.
func walkTheRecordedWorkspace(t *testing.T) collectorclient.Result {
	t.Helper()
	withCredentials(t)
	result, err := newFixture(t).collector().Walk(
		context.Background(), "acme", walk.Params{}, collectorclient.ForeignContext{})
	if err != nil {
		t.Fatalf("walking the recorded workspace: %v", err)
	}
	return result
}

// TestEveryEmittedTypeIsDeclaredAndEveryDeclaredNodeTypeIsEmitted walks the
// recorded workspace once and holds each vocabulary the walk emitted against the
// one Describe declares: node types in both directions, edge types emitted within
// declared.
func TestEveryEmittedTypeIsDeclaredAndEveryDeclaredNodeTypeIsEmitted(t *testing.T) {
	got := walkTheRecordedWorkspace(t)
	decl := walk.Collector{}.Describe()

	type emission struct{ where, typ string }
	var nodes, edges []emission
	for _, node := range got.Nodes {
		nodes = append(nodes, emission{where: fmt.Sprintf("the node %q", node.ID), typ: node.Type})
	}
	for _, edge := range got.Edges {
		edges = append(edges, emission{where: fmt.Sprintf("the edge %s -> %s", edge.FromID, edge.ToID), typ: edge.Type})
	}

	for _, row := range []struct {
		vocabulary           string
		declared             []string
		emitted              []emission
		everyDeclaredEmitted bool
		refusal              string
	}{
		{vocabulary: "node", declared: decl.NodeTypes, emitted: nodes, everyDeclaredEmitted: true,
			refusal: "\nThe server refuses an undeclared node type by name on the first chunk, so this is " +
				"every collect of this collector failing at ingest."},
		{vocabulary: "edge", declared: decl.EdgeTypes, emitted: edges},
	} {
		// THE KNOWN POSITIVE. Every assertion below passes vacuously over a walk
		// that emitted nothing, and a fixture that stopped answering would produce
		// exactly that, so the emitted set is required to be non-empty first.
		if len(row.emitted) == 0 {
			t.Errorf("the fixture walk emitted no %ss at all; the vocabulary assertions would hold "+
				"over an empty set and say nothing", row.vocabulary)
			continue
		}

		counts := map[string]int{}
		for _, e := range row.emitted {
			counts[e.typ]++
		}
		for _, e := range row.emitted {
			if !slices.Contains(row.declared, e.typ) {
				t.Errorf("the walk emitted %s with the %s type %q, which the describe declaration "+
					"does not name; it declares %v.%s", e.where, row.vocabulary, e.typ, row.declared, row.refusal)
				break
			}
		}
		if !row.everyDeclaredEmitted {
			continue
		}
		for _, want := range row.declared {
			if counts[want] == 0 {
				t.Errorf(`the describe declaration names the %s type %q, which this walk emits on no %s; the emitted types are %v.
A declared type nothing produces is a promise to a consumer that this collector does not keep.`,
					row.vocabulary, want, row.vocabulary, sortedKeys(counts))
			}
		}
	}
}

// sortedKeys renders an emitted-type histogram's keys in a fixed order so a
// failure reads the same twice.
func sortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
