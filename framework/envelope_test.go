// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"strings"
	"testing"
)

// envelope_test.go — the envelope's own rows: the refusals of the encoder and
// the handler, and the edge pass-through. Every one runs on BOTH transports,
// because a refusal that fires on one and not the other is exactly the silent
// drop the matrix exists to catch.

// TestEachRefusalIsAToolErrorNamingItsCondition is rows 14, 18 and 19, the
// incomplete-with-no-reason refusal and the empty collect id: on both transports
// each call is a tool error, carries no envelope, and its text carries every
// string in wantIn. The rows are served under a non-default tool name, so a
// wantIn naming the tool is satisfied only by the name and never by the word
// "collector". walkNeverRuns rows also require the in-process walk to have run
// zero times.
func TestEachRefusalIsAToolErrorNamingItsCondition(t *testing.T) {
	const tool = "collect_logs"
	inst7 := map[string]any{"id": "inst-7"}
	for _, tc := range []struct {
		name          string
		mode          fixtureMode
		args          map[string]any
		wantIn        []string
		walkNeverRuns bool
	}{
		{name: "walk-error", mode: fixtureWalkError, args: inst7, wantIn: []string{tool + " collector:", "upstream 503"}},
		{name: "empty-node-type", mode: fixtureEmptyNodeType, args: inst7, wantIn: []string{"node[1]", `"n2"`}},
		{name: "zero-completeness", mode: fixtureZeroCompleteness, args: inst7, wantIn: []string{"zero Completeness", `"` + tool + `"`}},
		{name: "incomplete-no-reason", mode: fixtureIncompleteNoReason, args: inst7, wantIn: []string{"no reason"}},
		{name: "empty-collect-id", mode: fixtureConforming, args: map[string]any{"id": ""},
			wantIn: []string{"collect id is empty"}, walkNeverRuns: true},
	} {
		for _, transport := range []string{overStdio, overHTTP} {
			t.Run(tc.name+"/"+transport, func(t *testing.T) {
				p := dial(t, transport, tc.mode, tool)
				res, err := p.call(t, tc.args)
				if err != nil {
					t.Fatalf("the refusal became a protocol error rather than a tool error: %v", err)
				}
				if !res.IsError {
					t.Fatalf("the call was ACCEPTED: %s", mustJSON(t, envelopeOf(t, res)))
				}
				if res.StructuredContent != nil {
					t.Errorf("a refused call carried an envelope: %v", res.StructuredContent)
				}
				text := resultText(res)
				for _, want := range tc.wantIn {
					if !strings.Contains(text, want) {
						t.Errorf("the refusal does not carry %q: %s", want, text)
					}
				}
				if tc.walkNeverRuns && p.fixture != nil && p.fixture.callCount() != 0 {
					t.Errorf("the walk ran %d times on a refused call", p.fixture.callCount())
				}
			})
		}
	}
}

// TestDanglingEdgePassesThrough is row 15: an edge naming an endpoint this
// result does not carry is emitted AS GIVEN. The framework adds no endpoint
// check, because endpoint resolution belongs to the write path and every
// built-in collector emits cross-graph edges the same way.
func TestDanglingEdgePassesThrough(t *testing.T) {
	for _, transport := range []string{overStdio, overHTTP} {
		t.Run(transport, func(t *testing.T) {
			p := dial(t, transport, fixtureDanglingEdge, "")
			res, err := p.call(t, map[string]any{"id": "inst-7"})
			if err != nil {
				t.Fatalf("a dangling edge failed the collect: %v", err)
			}
			if res.IsError {
				t.Fatalf("a dangling edge was REFUSED: %s", resultText(res))
			}
			doc := envelopeOf(t, res)
			if err := checkArray(doc, "nodes", 1); err != nil {
				t.Fatal(err)
			}
			if err := checkArray(doc, "edges", 1); err != nil {
				t.Fatal(err)
			}
			edges, _ := doc["edges"].([]any)
			edge, ok := edges[0].(map[string]any)
			if !ok {
				t.Fatalf("the edge is %T, not an object", edges[0])
			}
			if edge["to_id"] != "absent" {
				t.Errorf("the edge's endpoint was rewritten to %v, want it passed through as \"absent\"", edge["to_id"])
			}
		})
	}
}
