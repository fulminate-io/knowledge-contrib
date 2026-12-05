// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
	"github.com/fulminate-io/knowledge-contrib/common/correlation"
)

// roundtrip_test.go — THE CLOUD CONTEXT END TO END: the program, run as a
// child process against a collector service, over the shipped collector.
//
// WHAT IS REAL HERE. The collector client module registers the collector,
// begins the collection and hands the walk the context the service answered;
// the shipped Walk resolves it against the walk's own stream labels, the
// production emitter builds the proxy and its edge, and the rows are sent to
// the service. The only substitution is the CloudWatch client, which serves
// recorded pages.

// roundTripGraphName is the graph name every run here collects into.
const roundTripGraphName = "prod-us-east-1"

// registeredFamilies are the context families this collector's registration
// asks for.
var registeredFamilies = []string{"aws", "k8s"}

// collected runs the program in mode with params against a service holding ctx,
// which answers at BeginCollect what the registration declared of it, and
// returns the one finished, complete collection of cloudwatch/roundTripGraphName
// it sent. The registration must ask for exactly registeredFamilies.
func collected(t *testing.T, mode, params string, ctx map[string]*knowledgev1.CollectorContextFamily) collectortest.Collection {
	t.Helper()
	svc := collectortest.NewService(t)
	svc.Context = ctx
	got := runProgram(t, serviceEnv(mode, svc), "--graph-name", roundTripGraphName, "--params", params)
	if got.code != 0 {
		t.Fatalf("the program exited %d\nstdout: %s\nstderr: %s", got.code, got.stdout, got.stderr)
	}
	regs := svc.Registrations()
	if len(regs) != 1 {
		t.Fatalf("the program made %d Register calls, want 1", len(regs))
	}
	if families := slices.Sorted(maps.Keys(regs[0].GetSettings().GetContext())); !slices.Equal(families, registeredFamilies) {
		t.Errorf("the registration asks for the context families %v, want %v", families, registeredFamilies)
	}
	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || !cols[0].Complete ||
		cols[0].GraphType != "cloudwatch" || cols[0].GraphName != roundTripGraphName {
		t.Fatalf("collections = %+v, want one finished, complete collection of cloudwatch/%s; stderr: %s",
			cols, roundTripGraphName, got.stderr)
	}
	return cols[0]
}

// awsContext is a context answer holding one aws-family graph named account.
func awsContext(account string, nodes []*knowledgev1.CollectorContextNode, edges []*knowledgev1.CollectorContextEdge) map[string]*knowledgev1.CollectorContextFamily {
	return map[string]*knowledgev1.CollectorContextFamily{familyAWS: {Graphs: []*knowledgev1.CollectorContextGraph{{
		GraphName: account, Nodes: nodes, Edges: edges,
	}}}}
}

// contextNode is one cloud resource of the node type the aws and k8s
// collectors emit, as the client holds it.
func contextNode(id, symbolName, resourceType string) *knowledgev1.CollectorContextNode {
	return &knowledgev1.CollectorContextNode{
		Id: id, Type: awsNodeTypeCloudResource, SymbolName: symbolName,
		Metadata: map[string]string{metaResourceType: resourceType},
	}
}

func hasNode(c collectortest.Collection, id, nodeType string) bool {
	for _, n := range c.Nodes {
		if n.GetId() == id && n.GetType() == nodeType {
			return true
		}
	}
	return false
}

func hasType(c collectortest.Collection, nodeType string) bool {
	for _, n := range c.Nodes {
		if n.GetType() == nodeType {
			return true
		}
	}
	return false
}

func hasEdge(c collectortest.Collection, from, to, edgeType string) bool {
	for _, e := range c.Edges {
		if e.GetFromId() == from && e.GetToId() == to && e.GetType() == edgeType {
			return true
		}
	}
	return false
}

func hasEdgeType(c collectortest.Collection, edgeType string) bool {
	for _, e := range c.Edges {
		if e.GetType() == edgeType {
			return true
		}
	}
	return false
}

// nodeSummary and edgeSummary render what a failure actually saw.
func nodeSummary(c collectortest.Collection) string {
	out := make([]string, 0, len(c.Nodes))
	for _, n := range c.Nodes {
		out = append(out, n.GetType()+" "+n.GetId())
	}
	return strings.Join(out, "; ")
}

func edgeSummary(c collectortest.Collection) string {
	out := make([]string, 0, len(c.Edges))
	for _, e := range c.Edges {
		out = append(out, fmt.Sprintf("%s %s->%s", e.GetType(), e.GetFromId(), e.GetToId()))
	}
	return strings.Join(out, "; ")
}

// roundTripParams names the one log group the round-trip pages carry.
const roundTripParams = `{"log_groups": ["/ecs/prod/api-server"]}`

// The resource the round-trip context declares, and the proxy and EMITTED_BY
// edge it resolves to.
const (
	roundTripAccount  = "acct-1"
	roundTripResource = "arn:aws:ecs:us-east-1:111122223333:service/prod/api-server"
	roundTripLabel    = "log-label:service=api-server"
)

// TestTheProgramSendsItsWalkToTheService runs the program over the shipped
// collector against a service holding the ECS service the recorded log group's
// label names: the registration asks for the aws and k8s families, the program
// exits 0, and the one finished, complete collection of
// cloudwatch/prod-us-east-1 carries the log nodes, the proxy for that resource
// and the EMITTED_BY edge from the label to it.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	wantProxy := proxyIDPrefix + roundTripAccount + ":" + roundTripResource
	c := collected(t, modeRoundTrip, roundTripParams, awsContext(roundTripAccount,
		[]*knowledgev1.CollectorContextNode{contextNode(roundTripResource, "api-server", "ecs:service")}, nil))

	if !hasNode(c, wantProxy, nodeProxy) {
		t.Errorf("the collection carries no proxy %q; nodes: %s", wantProxy, nodeSummary(c))
	}
	if !hasEdge(c, roundTripLabel, wantProxy, edgeEmittedBy) {
		t.Errorf("the collection carries no %s edge from %q to %q; edges: %s",
			edgeEmittedBy, roundTripLabel, wantProxy, edgeSummary(c))
	}
	if !hasType(c, nodeLogTemplate) || !hasType(c, nodeLogStream) || !hasType(c, nodeLogChunk) {
		t.Errorf("the collection lost its log nodes: %s", nodeSummary(c))
	}
}

// TestTheContextChangesOnlyTheCloudLinkedRows: with no context the program
// emits no proxy, EMITTED_BY or CORRELATES_WITH and the log graph proper is
// unchanged, and a declared resource that matches no label resolves nothing.
func TestTheContextChangesOnlyTheCloudLinkedRows(t *testing.T) {
	t.Run("with no context, neither is emitted and the walk is otherwise identical", func(t *testing.T) {
		c := collected(t, modeRoundTrip, roundTripParams, nil)
		if hasType(c, nodeProxy) {
			t.Errorf("a collection with no context emitted a proxy: %s", nodeSummary(c))
		}
		for _, edgeType := range []string{edgeEmittedBy, edgeCorrelatesWith} {
			if hasEdgeType(c, edgeType) {
				t.Errorf("a collection with no context emitted a %s edge: %s", edgeType, edgeSummary(c))
			}
		}
		if !hasType(c, nodeLogTemplate) || !hasType(c, nodeLogStream) {
			t.Errorf("the walk with no context produced no log nodes: %s", nodeSummary(c))
		}
	})

	t.Run("a declared resource that matches no label resolves nothing", func(t *testing.T) {
		c := collected(t, modeRoundTrip, roundTripParams, awsContext(roundTripAccount,
			[]*knowledgev1.CollectorContextNode{contextNode(
				"arn:aws:ecs:us-east-1:111122223333:service/prod/other", "some-other-service", "ecs:service")}, nil))
		if hasType(c, nodeProxy) {
			t.Errorf("a context whose resource matches no stream label emitted a proxy: %s", nodeSummary(c))
		}
	})
}

// TestAConfirmedCorrelationReachesTheService runs the program over pages with
// error bursts in two services. Declared nodes and the edge between them
// produce a CORRELATES_WITH edge in either direction of the declared edge; the
// same nodes with no edge, and no context at all, produce none.
func TestAConfirmedCorrelationReachesTheService(t *testing.T) {
	params := fmt.Sprintf(`{"log_groups": [%q, %q]}`, correlationGroupA, correlationGroupB)

	t.Run("declared nodes AND the edge between them produce a confirmed edge", func(t *testing.T) {
		c := collected(t, modeCorrelate, params, correlationBlock(true))
		edges := correlationEdgesOf(c)
		if len(edges) == 0 {
			t.Fatalf("no %s edge; edges: %s", correlation.EdgeCorrelatesWith, edgeSummary(c))
		}
		e := edges[0]
		if e.GetMethod() != correlation.CorrelationMethod {
			t.Errorf("method %q, want %q", e.GetMethod(), correlation.CorrelationMethod)
		}
		// THE EVIDENCE NAMES BOTH SERVICES AND BOTH RESOURCES, which is what
		// ties the edge to the same resolutions the EMITTED_BY edges point at.
		for _, want := range []string{correlationServiceA, correlationServiceB, "score="} {
			if !strings.Contains(e.GetEvidence(), want) {
				t.Errorf("the evidence %q does not name %q", e.GetEvidence(), want)
			}
		}
		if e.GetConfidence() <= 0 {
			t.Errorf("confidence %v, want the co-occurrence score", e.GetConfidence())
		}
		if e.GetFromId() == e.GetToId() {
			t.Error("the edge joins a template to itself")
		}
		for _, id := range []string{e.GetFromId(), e.GetToId()} {
			if !hasNode(c, id, nodeLogTemplate) {
				t.Errorf("the edge's endpoint %q is not a log-template node of this graph", id)
			}
		}
	})

	t.Run("the declared edge declared in the REVERSE direction still confirms", func(t *testing.T) {
		c := collected(t, modeCorrelate, params, correlationBlockDirected(true, true))
		if len(correlationEdgesOf(c)) == 0 {
			t.Errorf("a dependency declared from %s to %s confirmed nothing, though the same edge declared "+
				"the other way does; edges: %s", correlationServiceB, correlationServiceA, edgeSummary(c))
		}
	})

	t.Run("the same events with NO declared edge emit nothing", func(t *testing.T) {
		c := collected(t, modeCorrelate, params, correlationBlock(false))
		if edges := correlationEdgesOf(c); len(edges) != 0 {
			t.Errorf("an unconfirmed pair produced %d %s edge(s): %s",
				len(edges), correlation.EdgeCorrelatesWith, edgeSummary(c))
		}
		// The proxies still appear, so the context WAS read and the zero above is
		// the missing dependency rather than a context that never arrived.
		if !hasType(c, nodeProxy) {
			t.Errorf("the declared nodes produced no proxy, so this control proves nothing: %s", nodeSummary(c))
		}
	})

	t.Run("no context emits neither proxies nor correlations", func(t *testing.T) {
		c := collected(t, modeCorrelate, params, nil)
		if edges := correlationEdgesOf(c); len(edges) != 0 {
			t.Errorf("a collection with no context produced %d correlation edge(s)", len(edges))
		}
		if hasType(c, nodeProxy) {
			t.Errorf("a collection with no context produced a proxy: %s", nodeSummary(c))
		}
		if !hasType(c, nodeLogTemplate) {
			t.Errorf("the walk produced no log nodes at all: %s", nodeSummary(c))
		}
	})
}
