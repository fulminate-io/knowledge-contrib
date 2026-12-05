// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
	"github.com/fulminate-io/knowledge-contrib/common/correlation"
)

// pending_test.go — THE ARRIVAL of the cloud context, end to end: the program,
// run as a child process against a collector service, over a walk of the
// recorded entries.
//
// THE DIVISION OF PROOF. The EMISSION is proven in proxy_test.go and
// parity_test.go from resolutions the module holds — the id convention, the
// deduplicated node beside the undeduplicated edge, the three-decimal evidence
// string, and the whole batch compared against the client's own materializer.
// What none of those can show is that a context answered at BeginCollect
// ARRIVES at the walk and turns into those resolutions, and that the rows reach
// the service. That is this file.

// pendingGraphName is the graph name every run here collects into.
const pendingGraphName = "fulminate-services"

// registeredFamilies are the context families this collector's registration
// asks for.
var registeredFamilies = []string{"aws", "azure", "k8s"}

// collected runs the program over the recorded entries against a service
// holding ctx, which answers at BeginCollect what the registration declared of
// it, and returns the one finished, complete collection of
// stackdriver/pendingGraphName it sent. The registration must ask for exactly
// registeredFamilies.
func collected(t *testing.T, ctx map[string]*knowledgev1.CollectorContextFamily) collectortest.Collection {
	t.Helper()
	svc := collectortest.NewService(t)
	svc.Context = ctx
	got := runProgram(t, serviceEnv(modeRecorded, svc), "--graph-name", pendingGraphName, "--params", `{"project": "p"}`)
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
		cols[0].GraphType != "stackdriver" || cols[0].GraphName != pendingGraphName {
		t.Fatalf("collections = %+v, want one finished, complete collection of stackdriver/%s; stderr: %s",
			cols, pendingGraphName, got.stderr)
	}
	return cols[0]
}

// apiWorkerContext is a context holding one aws-family graph, acct, whose
// cloud-resource nodes name the api and worker services the recorded entries
// carry; withEdge declares the dependency between them.
func apiWorkerContext(withEdge bool) map[string]*knowledgev1.CollectorContextFamily {
	g := &knowledgev1.CollectorContextGraph{
		GraphName: "acct",
		Nodes: []*knowledgev1.CollectorContextNode{
			{Id: "res-api", Type: awsNodeTypeCloudResource, SymbolName: "api"},
			{Id: "res-worker", Type: awsNodeTypeCloudResource, SymbolName: "worker"},
		},
	}
	if withEdge {
		g.Edges = []*knowledgev1.CollectorContextEdge{{FromId: "res-api", ToId: "res-worker"}}
	}
	return map[string]*knowledgev1.CollectorContextFamily{familyAWS: {Graphs: []*knowledgev1.CollectorContextGraph{g}}}
}

func nodesOfType(c collectortest.Collection, nodeType string) []*knowledgev1.CollectorNode {
	var out []*knowledgev1.CollectorNode
	for _, n := range c.Nodes {
		if n.GetType() == nodeType {
			out = append(out, n)
		}
	}
	return out
}

func edgesOfType(c collectortest.Collection, edgeType string) []*knowledgev1.CollectorEdge {
	var out []*knowledgev1.CollectorEdge
	for _, e := range c.Edges {
		if e.GetType() == edgeType {
			out = append(out, e)
		}
	}
	return out
}

func hasNode(c collectortest.Collection, id string) bool {
	for _, n := range c.Nodes {
		if n.GetId() == id {
			return true
		}
	}
	return false
}

// typeCounts renders what a collection held, for a failure message.
func typeCounts(c collectortest.Collection) string {
	counts := map[string]int{}
	for _, n := range c.Nodes {
		counts["node "+n.GetType()]++
	}
	for _, e := range c.Edges {
		counts["edge "+e.GetType()]++
	}
	return fmt.Sprint(counts)
}

// TestTheProgramSendsItsWalkToTheService runs the program over the recorded
// entries, which carry service=api and service=worker, against a service
// holding both as cloud resources with a dependency between them: the
// registration asks for the aws, azure and k8s families, the program exits 0,
// and the one finished, complete collection carries one proxy per
// resource, one EMITTED_BY edge per resolution, and the one CORRELATES_WITH
// edge the dependency confirms. Every edge is in-graph: its proxy is an
// own-graph node emitted in the same collection, so setting TargetGraph would
// have the client materialize a second, different proxy in the linkage graph.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	c := collected(t, apiWorkerContext(true))

	proxies := nodesOfType(c, nodeTypeProxy)
	if len(proxies) != 2 {
		t.Fatalf("%d proxy nodes, want one per declared resource the labels resolved to: %s", len(proxies), typeCounts(c))
	}
	wantIDs := map[string]bool{"proxy:cloud:acct:res-api": true, "proxy:cloud:acct:res-worker": true}
	for _, p := range proxies {
		if !wantIDs[p.GetId()] {
			t.Errorf("unexpected proxy id %q", p.GetId())
		}
		if p.GetMetadata()["account"] != "acct" || p.GetMetadata()["foreign_graph"] != "cloud" {
			t.Errorf("proxy %s carries %v", p.GetId(), p.GetMetadata())
		}
	}

	emitted := edgesOfType(c, edgeTypeEmittedBy)
	if len(emitted) != 2 {
		t.Fatalf("%d EMITTED_BY edges, want one per resolution: %s", len(emitted), typeCounts(c))
	}
	for _, e := range emitted {
		if !hasNode(c, e.GetFromId()) || !hasNode(c, e.GetToId()) {
			t.Errorf("EMITTED_BY %s->%s names an endpoint the collection does not carry", e.GetFromId(), e.GetToId())
		}
	}

	correlations := edgesOfType(c, edgeTypeCorrelatesWith)
	if len(correlations) != 1 {
		t.Fatalf("%d CORRELATES_WITH edges, want the one the declared dependency confirms: %s", len(correlations), typeCounts(c))
	}
	if correlations[0].GetMethod() != correlationMethod {
		t.Errorf("correlation method = %q", correlations[0].GetMethod())
	}

	for _, e := range c.Edges {
		if e.GetTargetGraph() != "" || e.GetSourceGraph() != "" {
			t.Errorf("%s edge %s->%s names a foreign graph (source %q, target %q); every edge this collector "+
				"emits is in-graph", e.GetType(), e.GetFromId(), e.GetToId(), e.GetSourceGraph(), e.GetTargetGraph())
		}
	}
	if len(nodesOfType(c, nodeTypeLogTemplate)) == 0 || len(nodesOfType(c, nodeTypeLogStream)) == 0 {
		t.Errorf("the collection carries no log graph proper: %s", typeCounts(c))
	}
}

// TestWithNoContextTheCloudLinkedRowsAreAbsent: a run whose context answer is
// empty emits no proxy, EMITTED_BY or CORRELATES_WITH, and the log graph proper
// is its known positive.
func TestWithNoContextTheCloudLinkedRowsAreAbsent(t *testing.T) {
	c := collected(t, nil)
	if n := nodesOfType(c, nodeTypeProxy); len(n) != 0 {
		t.Errorf("%d proxy nodes with no context", len(n))
	}
	for _, edgeType := range []string{edgeTypeEmittedBy, edgeTypeCorrelatesWith} {
		if e := edgesOfType(c, edgeType); len(e) != 0 {
			t.Errorf("%d %s edges with no context", len(e), edgeType)
		}
	}
	if len(nodesOfType(c, nodeTypeLogTemplate)) == 0 || len(nodesOfType(c, nodeTypeLogStream)) == 0 {
		t.Fatalf("the collection produced no log graph at all: %s", typeCounts(c))
	}
}

// TestTwoDeclaredResourcesWithNoEdgeBetweenThemConfirmNoCorrelation is the
// dependency half on its own.
//
// THE TWO HALVES OF A CORRELATION FAIL SEPARATELY AND THIS SEPARATES THEM. The
// round trip above declares both resources AND an edge, so it would pass on a
// resolver that confirmed every pair it could resolve. Here the same two
// resources are declared with NO edge: the labels still resolve, so the proxies
// and the EMITTED_BY edges are still emitted — that is the control — and the
// correlation is NOT confirmed.
func TestTwoDeclaredResourcesWithNoEdgeBetweenThemConfirmNoCorrelation(t *testing.T) {
	c := collected(t, apiWorkerContext(false))
	if e := edgesOfType(c, edgeTypeCorrelatesWith); len(e) != 0 {
		t.Errorf("%d CORRELATES_WITH edges with no declared dependency", len(e))
	}
	if p := nodesOfType(c, nodeTypeProxy); len(p) != 2 {
		t.Fatalf("got %d proxies, want 2; the context did not resolve at all, so the zero "+
			"above says nothing about the dependency", len(p))
	}
}

// TestADeclaredResourceThatMatchesNoLabelResolvesNothing is the miss arm: a
// context naming resources this collect's labels do not name produces no
// proxies rather than resolving something approximate.
func TestADeclaredResourceThatMatchesNoLabelResolvesNothing(t *testing.T) {
	c := collected(t, map[string]*knowledgev1.CollectorContextFamily{familyAWS: {Graphs: []*knowledgev1.CollectorContextGraph{{
		GraphName: "acct",
		Nodes:     []*knowledgev1.CollectorContextNode{{Id: "res-other", Type: awsNodeTypeCloudResource, SymbolName: "billing"}},
	}}}})
	if n := nodesOfType(c, nodeTypeProxy); len(n) != 0 {
		t.Errorf("a context naming no matching resource produced %d proxies", len(n))
	}
}

// TestTheWiringSeamIsExactlyOneArgumentWide asserts something the round trip
// does not: that the cloud context changes ONLY the cloud-linked output and
// leaves the log graph proper identical.
func TestTheWiringSeamIsExactlyOneArgumentWide(t *testing.T) {
	entries := crossServiceErrorEntries()

	without, err := runPipeline(entries, defaultPipelineConfig(), nil)
	if err != nil {
		t.Fatalf("running without a cloud context: %v", err)
	}
	if len(without.Resolutions) != 0 {
		t.Errorf("a nil cloud context produced %d resolutions", len(without.Resolutions))
	}
	if confirmedCount(without.Correlations) != 0 {
		t.Errorf("a nil cloud context confirmed %d correlations", confirmedCount(without.Correlations))
	}

	cloud := &stubCloud{
		services: map[string]resolvedResource{
			"api":    {Account: "acct", ID: "res-api"},
			"worker": {Account: "acct", ID: "res-worker"},
		},
		dependent: map[string]bool{"res-api->res-worker": true},
	}
	with, err := runPipeline(entries, defaultPipelineConfig(), cloud)
	if err != nil {
		t.Fatalf("running with a cloud context: %v", err)
	}
	if len(with.Resolutions) == 0 {
		t.Fatalf("a populated cloud context produced no resolutions")
	}
	if confirmedCount(with.Correlations) == 0 {
		t.Fatalf("a populated cloud context confirmed no correlations")
	}

	if len(without.Templates) != len(with.Templates) ||
		len(without.Streams) != len(with.Streams) ||
		len(without.Chunks) != len(with.Chunks) {
		t.Errorf("the cloud context changed the log graph proper: templates %d/%d streams %d/%d chunks %d/%d",
			len(without.Templates), len(with.Templates),
			len(without.Streams), len(with.Streams),
			len(without.Chunks), len(with.Chunks))
	}
}

func confirmedCount(correlations []correlation.Result) int {
	n := 0
	for _, c := range correlations {
		if c.StructurallyConfirmed {
			n++
		}
	}
	return n
}
