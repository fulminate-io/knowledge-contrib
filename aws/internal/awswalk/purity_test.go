// SPDX-License-Identifier: Apache-2.0

package awswalk

import (
	"encoding/json"
	"strings"
	"testing"
)

// purity_test.go — the result size bound the client imposes on this collector.

// TestPurity_TheResultFitsTheClientsSizeBound covers the one hard limit this
// collector can breach.
//
// The client refuses a provider result over 64 MiB with an error naming the byte
// count, never a truncated parse — so an account large enough to exceed it fails
// the collect rather than landing partially, which is the correct failure. What
// this test pins is the LEVER: how much per-resource detail rides in a node's
// content is what decides how close a real account gets, and a change that
// started carrying a large blob per resource would move it a long way with
// nothing else noticing.
func TestPurity_TheResultFitsTheClientsSizeBound(t *testing.T) {
	res := fixtureResult(t)
	encoded, err := json.Marshal(map[string]any{
		"nodes":         res.Nodes,
		"edges":         res.Edges,
		"walk_complete": res.Complete.IsComplete(),
	})
	if err != nil {
		t.Fatalf("encode the result: %v", err)
	}

	// PER-RESOURCE, not in total: the fixture is one of everything, so its total
	// says nothing about a real account. What scales is the bytes each resource
	// costs, and the bound below is generous enough that only a genuine change of
	// shape — a whole API response marshaled into content — reaches it.
	perNode := len(encoded) / max(len(res.Nodes), 1)
	const perNodeBudget = 4096
	if perNode > perNodeBudget {
		t.Errorf("the result costs %d bytes per node, above the %d-byte budget. The client refuses a result "+
			"over 64 MiB outright, so per-resource detail is the lever that decides how large an account this "+
			"collector can carry: at this size the ceiling is about %d resources.",
			perNode, perNodeBudget, (64<<20)/perNode)
	}

	// A NODE CARRIES NO SECRET, asserted rather than assumed: this collector calls
	// no operation that returns a secret value, and this is what would notice if
	// one were added.
	for _, n := range res.Nodes {
		for _, forbidden := range []string{"SecretString", "AWS_SECRET_ACCESS_KEY", "-----BEGIN"} {
			if strings.Contains(n.Content, forbidden) || strings.Contains(n.Summary, forbidden) {
				t.Errorf("node %s carries %q; a collected node is searched, summarized and synchronized",
					n.ID, forbidden)
			}
		}
	}
}
