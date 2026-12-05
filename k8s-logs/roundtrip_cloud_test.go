// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
	"github.com/fulminate-io/knowledge-contrib/common/correlation"
	"github.com/fulminate-io/knowledge-contrib/k8s-logs/internal/logpipe"
)

// roundtrip_cloud_test.go — THE CLOUD HALF, END TO END, through the same real
// child process as every other program test.
//
// WHY THESE TWO ARE HERE RATHER THAN AS UNIT ARMS. The context is answered at
// BeginCollect, converted by the collector client module and handed to the
// walk, and the detector that consumes it lives in a third module. A unit test
// can show that the computation is right given a slice; only a run shows that
// the slice arrives at all. Both tests below carry their own control — the
// identical collect with the context, or the dependency, removed — so each zero
// is a measurement rather than an absence.

// TestTheContextAddsExactlyTheProxy — the same collect with and without a
// context answer naming the dev namespace: without it no proxy and no
// EMITTED_BY, and with it exactly one more node, the proxy.
func TestTheContextAddsExactlyTheProxy(t *testing.T) {
	api := newStubAPI(t)

	control := collected(t, api.URL, "dev-window", devParams, nil)
	if n := len(nodesOfType(control, logpipe.NodeProxy)); n != 0 {
		t.Fatalf("%d proxy nodes came back from a collect whose context carried nothing", n)
	}
	if n := len(edgesOfType(control, logpipe.EdgeEmittedBy)); n != 0 {
		t.Fatalf("%d EMITTED_BY edges came back from a collect whose context carried nothing", n)
	}

	withContext := collected(t, api.URL, "dev-window", devParams, awsContext(&knowledgev1.CollectorContextGraph{
		GraphName: "fulminate-services",
		Nodes: []*knowledgev1.CollectorContextNode{{
			Id: "ns/dev", Type: "k8s_namespace",
			Metadata: map[string]string{"namespace": "dev", "resource_type": "k8s_namespace"},
		}},
	}))
	if n := len(nodesOfType(withContext, logpipe.NodeProxy)); n != 1 {
		t.Fatalf("%d proxy nodes came back from a collect whose context carried a cloud slice, want 1", n)
	}
	if len(withContext.Nodes) != len(control.Nodes)+1 {
		t.Fatalf("the context added %d nodes, want exactly the one proxy", len(withContext.Nodes)-len(control.Nodes))
	}
}

// TestAConfirmedCorrelationReachesTheService — the whole correlation path
// through the common detector: two services' errors from a stub cluster read,
// projected into the detector's vocabulary, resolved against the context the
// service answered, and the edge reaching the service.
//
// THE CONTROL IS THE SAME COLLECT WITH THE DEPENDENCY REMOVED, in the same test.
// Both services still error at the same instant and both still resolve, so the
// pair is still a CANDIDATE — what changes is only whether the context says the
// resources are connected.
func TestAConfirmedCorrelationReachesTheService(t *testing.T) {
	api := newStubAPI(t)
	params := `{"namespaces": ["dev", "data"], "chunk_window_seconds": 3600}`
	cloudGraph := func(edges []*knowledgev1.CollectorContextEdge) map[string]*knowledgev1.CollectorContextFamily {
		return awsContext(&knowledgev1.CollectorContextGraph{
			GraphName: "acct",
			Nodes: []*knowledgev1.CollectorContextNode{
				{Id: "r-api", Type: "k8s_namespace", Metadata: map[string]string{"namespace": "dev"}},
				{Id: "r-db", Type: "k8s_namespace", Metadata: map[string]string{"namespace": "data"}},
			},
			Edges: edges,
		})
	}

	unconfirmed := collected(t, api.URL, "two-services", params, cloudGraph(nil))
	if n := len(edgesOfType(unconfirmed, correlation.EdgeCorrelatesWith)); n != 0 {
		t.Fatalf("%d CORRELATES_WITH edges came back with the two resources declared but NO edge between "+
			"them. Two services erroring at the same moment is a coincidence until the operator's graph "+
			"says their resources depend on each other", n)
	}

	confirmed := collected(t, api.URL, "two-services", params,
		cloudGraph([]*knowledgev1.CollectorContextEdge{{FromId: "r-api", ToId: "r-db"}}))
	edges := edgesOfType(confirmed, correlation.EdgeCorrelatesWith)
	if len(edges) != 1 {
		t.Fatalf("%d CORRELATES_WITH edges came back with the dependency declared, want 1", len(edges))
	}
	e := edges[0]
	if e.GetMethod() != correlation.CorrelationMethod {
		t.Errorf("the edge's method is %q, want the common detector's %q", e.GetMethod(), correlation.CorrelationMethod)
	}
	if e.GetConfidence() <= 0 || e.GetConfidence() > 1 {
		t.Errorf("the edge's confidence is %v, want a score in (0,1]", e.GetConfidence())
	}
	// THE PAIR'S ORDER IS THE TEMPLATE LIST'S, NOT ALPHABETICAL: with one result
	// the detector's sort changes nothing, so the order is the order the walk
	// produced.
	for _, want := range []string{"services=dev,data", "resources=acct:r-api,acct:r-db", "score="} {
		if !strings.Contains(e.GetEvidence(), want) {
			t.Errorf("the edge's evidence %q does not carry %q", e.GetEvidence(), want)
		}
	}
	if e.GetFromId() == "" || e.GetToId() == "" || e.GetFromId() == e.GetToId() {
		t.Errorf("the edge joins %q -> %q", e.GetFromId(), e.GetToId())
	}
}
