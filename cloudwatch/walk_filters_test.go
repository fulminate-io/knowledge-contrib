// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

// walk_filters_test.go — the two filters this collector applies itself, and the
// determinism the carry-forward rides. The completeness assertion and the error
// arms are in walk_test.go.

// TestTextAndSeverityFiltersAreAppliedHere covers the two filters CloudWatch
// cannot apply: the text filter matches the NORMALIZED message, and the
// severity floor exists because CloudWatch cannot order levels.
func TestTextAndSeverityFiltersAreAppliedHere(t *testing.T) {
	events := []recordedEvent{
		ev("1", 1772366774000, `{"level":"error","message":"upstream refused"}`),
		ev("2", 1772366775000, `{"level":"info","message":"upstream answered"}`),
		ev("3", 1772366776000, `{"level":"error","message":"disk nearly full"}`),
	}
	groups := []recordedGroup{{LogGroup: "/g", Pages: []recordedPage{{Events: events}}}}

	t.Run("the text filter matches the unwrapped message", func(t *testing.T) {
		params := Params{LogGroups: []string{"/g"}, TextFilter: "upstream"}
		result, err := collectorWithFake(newFakeClientFor(t, groups)).Walk(context.Background(), "id", params, collectorclient.ForeignContext{})
		if err != nil {
			t.Fatalf("walk: %v", err)
		}
		if got := countChunkEntries(result); got != 2 {
			t.Errorf("the text filter kept %d entries, want 2", got)
		}
	})
	t.Run("the severity floor keeps only entries at or above it", func(t *testing.T) {
		params := Params{LogGroups: []string{"/g"}, SeverityMin: SeverityWarn}
		result, err := collectorWithFake(newFakeClientFor(t, groups)).Walk(context.Background(), "id", params, collectorclient.ForeignContext{})
		if err != nil {
			t.Fatalf("walk: %v", err)
		}
		if got := countChunkEntries(result); got != 2 {
			t.Errorf("the severity floor kept %d entries, want the 2 ERROR ones", got)
		}
	})
}

// countChunkEntries sums the entry counts across a result's chunk nodes.
func countChunkEntries(result collectorclient.Result) int {
	total := 0
	for _, n := range result.Nodes {
		if n.Type != nodeLogChunk {
			continue
		}
		total += strings.Count(n.Content, "\n")
	}
	return total
}

// TestTwoRunsUnderDifferentCollectIDsProduceIdenticalIDs is the determinism arm
// the carry-forward rides: two walks of one fixture, back to back, under two
// collect ids that name two graph instances, emit the same node ids and symbol
// names, so nothing derived from the collect id reaches a node. A wall clock
// reaching an id (a missing timestamp defaulted to time.Now, a window floored
// relative to the run) is caught by TestEventWithNoTimestampIsRefused and
// TestWindowIsAlignedToTheUTCEpoch.
func TestTwoRunsUnderDifferentCollectIDsProduceIdenticalIDs(t *testing.T) {
	f := loadFixture(t)

	first, err := collectorWithFake(newFakeClient(t, f)).Walk(context.Background(), "run-1", f.params(), collectorclient.ForeignContext{})
	if err != nil {
		t.Fatalf("first walk: %v", err)
	}
	// A second walk under a DIFFERENT collect id, which names a different
	// graph instance: nothing derived from it may reach a node id.
	second, err := collectorWithFake(newFakeClient(t, f)).Walk(context.Background(), "run-2", f.params(), collectorclient.ForeignContext{})
	if err != nil {
		t.Fatalf("second walk: %v", err)
	}

	if len(first.Nodes) != len(second.Nodes) {
		t.Fatalf("the two runs produced %d and %d nodes", len(first.Nodes), len(second.Nodes))
	}
	if len(first.Nodes) == 0 {
		t.Fatal("the fixture produced no nodes; this test would pass vacuously")
	}
	for i := range first.Nodes {
		if first.Nodes[i].ID != second.Nodes[i].ID {
			t.Errorf("node %d: id %q then %q", i, first.Nodes[i].ID, second.Nodes[i].ID)
		}
		if first.Nodes[i].SymbolName != second.Nodes[i].SymbolName {
			t.Errorf("node %q: symbol name %q then %q", first.Nodes[i].ID,
				first.Nodes[i].SymbolName, second.Nodes[i].SymbolName)
		}
	}
}
