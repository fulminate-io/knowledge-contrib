// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/correlation"
)

// roundtrip_test.go — THE CLOUD CONTEXT END TO END, over the wire, through a
// spawned child running the shipped collector.
//
// WHY THIS TEST EXISTS IN THIS SHAPE. It replaces a pending pin that asserted
// two properties of THIS MODULE — that its own params sub-schema declared no
// context property, and that its constructor carried no context — and was
// therefore blind to where the contract actually grew: the block is an ENVELOPE
// property beside `id` and `params`, delivered as a Walk ARGUMENT. A pin over a
// module's own surface cannot see a change to the framework's, wherever the
// framework chooses to put it. The remedy is not a better pin: the dependency
// has landed, so the thing to assert is the behavior itself.
//
// WHAT IS REAL HERE. The framework's own serving path decodes the envelope, the
// shipped Walk receives the block as its argument, the production resolver
// matches it against the walk's own stream labels, and the production emitter
// builds the proxy and its edge. The only substitution is the CloudWatch client,
// which serves recorded pages.

// callForEnvelope makes one collect call and returns its decoded envelope,
// failing the test on a refusal.
func callForEnvelope(t *testing.T, p *stdioProvider, args map[string]any) map[string]any {
	t.Helper()
	res, err := p.call(t, args)
	if err != nil {
		t.Fatalf("the collect failed at the transport: %v", err)
	}
	if res.IsError {
		t.Fatalf("the collect was refused: %s", refusalText(res, nil))
	}
	envelope, ok := res.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("the result carries no envelope: %v", res.StructuredContent)
	}
	if envelope["walk_complete"] != true {
		t.Fatalf("the walk asserted %v over an exhausted recording", envelope["walk_complete"])
	}
	return envelope
}

// rows reads one array of objects out of the envelope.
func rows(envelope map[string]any, key string) []map[string]any {
	raw, _ := envelope[key].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, r := range raw {
		if row, ok := r.(map[string]any); ok {
			out = append(out, row)
		}
	}
	return out
}

func hasNode(envelope map[string]any, id, nodeType string) bool {
	for _, n := range rows(envelope, "nodes") {
		if n["id"] == id && n["type"] == nodeType {
			return true
		}
	}
	return false
}

func hasType(envelope map[string]any, nodeType string) bool {
	for _, n := range rows(envelope, "nodes") {
		if n["type"] == nodeType {
			return true
		}
	}
	return false
}

func hasEdge(envelope map[string]any, from, to, edgeType string) bool {
	for _, e := range rows(envelope, "edges") {
		if e["from_id"] == from && e["to_id"] == to && e["type"] == edgeType {
			return true
		}
	}
	return false
}

func hasEdgeType(envelope map[string]any, edgeType string) bool {
	for _, e := range rows(envelope, "edges") {
		if e["type"] == edgeType {
			return true
		}
	}
	return false
}

// nodeSummary and edgeSummary render what a failure actually saw.
func nodeSummary(envelope map[string]any) string {
	return jsonRender(rows(envelope, "nodes"))
}

func edgeSummary(envelope map[string]any) string {
	return jsonRender(rows(envelope, "edges"))
}

// TestTheShippedCollectorCarriesProxiesAndCorrelationsOverTheWire drives the
// shipped collector end to end over stdio against recorded pages. A declared
// cloud block produces a proxy node and its EMITTED_BY edge in the envelope, with
// the control that makes that green a statement about the block, and a confirmed
// correlation rides the envelope as CORRELATES_WITH through the production
// route, with the two controls that make its green mean something.
func TestTheShippedCollectorCarriesProxiesAndCorrelationsOverTheWire(t *testing.T) {
	t.Run("DeclaredCloudBlockProducesAProxy", func(t *testing.T) {
		const (
			account  = "acct-1"
			resource = "arn:aws:ecs:us-east-1:111122223333:service/prod/api-server"
			wantEdge = "log-label:service=api-server"
		)
		wantProxy := proxyIDPrefix + account + ":" + resource

		params := map[string]any{"log_groups": []any{"/ecs/prod/api-server"}}

		t.Run("with a declared block, the proxy and its edge ride the envelope", func(t *testing.T) {
			child := dialStdioProvider(t, modeRoundTrip)
			envelope := callForEnvelope(t, child, map[string]any{
				"id":     "instance-1",
				"params": params,
				"context": map[string]any{
					"cloud": []any{map[string]any{
						"graph_name": account,
						"nodes": []any{map[string]any{
							"id":          resource,
							"symbol_name": "api-server",
							"metadata":    map[string]any{"resource_type": "ecs:service"},
						}},
						"edges": []any{},
					}},
				},
			})

			if !hasNode(envelope, wantProxy, nodeProxy) {
				t.Errorf("the result carries no proxy %q; nodes: %s", wantProxy, nodeSummary(envelope))
			}
			if !hasEdge(envelope, wantEdge, wantProxy, edgeEmittedBy) {
				t.Errorf("the result carries no %s edge from %q to %q; edges: %s",
					edgeEmittedBy, wantEdge, wantProxy, edgeSummary(envelope))
			}
			// The rest of the graph is unchanged by the block, which is what makes
			// the proxy an addition rather than a different walk.
			if !hasType(envelope, nodeLogTemplate) || !hasType(envelope, nodeLogStream) {
				t.Errorf("the result lost its log nodes: %s", nodeSummary(envelope))
			}
		})

		t.Run("with NO declared block, neither is emitted and the walk is otherwise identical", func(t *testing.T) {
			child := dialStdioProvider(t, modeRoundTrip)
			envelope := callForEnvelope(t, child, map[string]any{"id": "instance-1", "params": params})

			if hasType(envelope, nodeProxy) {
				t.Errorf("a collect with no declared block emitted a proxy: %s", nodeSummary(envelope))
			}
			for _, edgeType := range []string{edgeEmittedBy, edgeCorrelatesWith} {
				if hasEdgeType(envelope, edgeType) {
					t.Errorf("a collect with no declared block emitted a %s edge: %s", edgeType, edgeSummary(envelope))
				}
			}
			if !hasType(envelope, nodeLogTemplate) || !hasType(envelope, nodeLogStream) {
				t.Errorf("the unblocked walk produced no log nodes: %s", nodeSummary(envelope))
			}
		})

		t.Run("a declared resource that matches no label resolves nothing", func(t *testing.T) {
			child := dialStdioProvider(t, modeRoundTrip)
			envelope := callForEnvelope(t, child, map[string]any{
				"id":     "instance-1",
				"params": params,
				"context": map[string]any{
					"cloud": []any{map[string]any{
						"graph_name": account,
						"nodes": []any{map[string]any{
							"id":          "arn:aws:ecs:us-east-1:111122223333:service/prod/other",
							"symbol_name": "some-other-service",
							"metadata":    map[string]any{"resource_type": "ecs:service"},
						}},
						"edges": []any{},
					}},
				},
			})
			if hasType(envelope, nodeProxy) {
				t.Errorf("a block whose resource matches no stream label emitted a proxy: %s", nodeSummary(envelope))
			}
		})
	})

	t.Run("ConfirmedCorrelationRidesTheEnvelope", func(t *testing.T) {
		params := map[string]any{"log_groups": []any{correlationGroupA, correlationGroupB}}

		t.Run("declared nodes AND the edge between them produce a confirmed edge", func(t *testing.T) {
			child := dialStdioProvider(t, modeCorrelate)
			envelope := callForEnvelope(t, child, map[string]any{
				"id": "instance-1", "params": params, "context": correlationBlock(true),
			})

			edges := correlationEdgesOf(envelope)
			if len(edges) == 0 {
				t.Fatalf("no %s edge; edges: %s", correlation.EdgeCorrelatesWith, edgeSummary(envelope))
			}
			e := edges[0]
			if e["method"] != correlation.CorrelationMethod {
				t.Errorf("method %v, want %q", e["method"], correlation.CorrelationMethod)
			}
			// THE EVIDENCE NAMES BOTH SERVICES AND BOTH RESOURCES, which is what
			// ties the edge to the same resolutions the EMITTED_BY edges point at.
			evidence, _ := e["evidence"].(string)
			for _, want := range []string{correlationServiceA, correlationServiceB, "score="} {
				if !strings.Contains(evidence, want) {
					t.Errorf("the evidence %q does not name %q", evidence, want)
				}
			}
			if score, ok := e["confidence"].(float64); !ok || score <= 0 {
				t.Errorf("confidence %v, want the co-occurrence score", e["confidence"])
			}
			// The two templates it joins are different, and each is a real node of
			// this graph rather than an id from nowhere.
			if e["from_id"] == e["to_id"] {
				t.Error("the edge joins a template to itself")
			}
			for _, endpoint := range []string{"from_id", "to_id"} {
				id, _ := e[endpoint].(string)
				if !hasNode(envelope, id, nodeLogTemplate) {
					t.Errorf("the edge's %s %q is not a log-template node of this graph", endpoint, id)
				}
			}
		})

		// THE DECLARED EDGE RUNS THE OTHER WAY, and the pair must still confirm.
		// Connection is symmetric even where a declared edge is not, and the
		// direction the detector happens to ask in is not the operator's to
		// predict.
		t.Run("the declared edge declared in the REVERSE direction still confirms", func(t *testing.T) {
			child := dialStdioProvider(t, modeCorrelate)
			envelope := callForEnvelope(t, child, map[string]any{
				"id": "instance-1", "params": params, "context": correlationBlockDirected(true, true),
			})
			if edges := correlationEdgesOf(envelope); len(edges) == 0 {
				t.Errorf("a dependency declared from %s to %s confirmed nothing, though the same edge declared "+
					"the other way does; edges: %s", correlationServiceB, correlationServiceA, edgeSummary(envelope))
			}
		})

		// CONTROL ONE, and it is the arm that makes the edge a claim about the
		// operator's cloud graph rather than about two services logging at once.
		// The same events and the same declared NODES, with the edge between them
		// removed: the pair is still detected and stays unconfirmed, so nothing is
		// emitted.
		t.Run("the same events with NO declared edge emit nothing", func(t *testing.T) {
			child := dialStdioProvider(t, modeCorrelate)
			envelope := callForEnvelope(t, child, map[string]any{
				"id": "instance-1", "params": params, "context": correlationBlock(false),
			})
			if edges := correlationEdgesOf(envelope); len(edges) != 0 {
				t.Errorf("an unconfirmed pair produced %d %s edge(s): %s",
					len(edges), correlation.EdgeCorrelatesWith, edgeSummary(envelope))
			}
			// The proxies still appear, so the block WAS read and the zero above is
			// the missing dependency rather than a block that never arrived.
			if !hasType(envelope, nodeProxy) {
				t.Errorf("the declared nodes produced no proxy, so this control proves nothing: %s",
					nodeSummary(envelope))
			}
		})

		// CONTROL TWO: no block at all. Neither the proxies nor the correlation.
		t.Run("no declared block emits neither proxies nor correlations", func(t *testing.T) {
			child := dialStdioProvider(t, modeCorrelate)
			envelope := callForEnvelope(t, child, map[string]any{"id": "instance-1", "params": params})
			if edges := correlationEdgesOf(envelope); len(edges) != 0 {
				t.Errorf("a collect with no block produced %d correlation edge(s)", len(edges))
			}
			if hasType(envelope, nodeProxy) {
				t.Errorf("a collect with no block produced a proxy: %s", nodeSummary(envelope))
			}
			if !hasType(envelope, nodeLogTemplate) {
				t.Errorf("the walk produced no log nodes at all: %s", nodeSummary(envelope))
			}
		})
	})
}
