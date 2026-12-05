// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"testing"
	"time"

	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
	"github.com/fulminate-io/knowledge-contrib/loki/internal/collect"
)

// context_roundtrip_test.go — THE DECLARED FOREIGN-GRAPH CONTEXT, end to end
// through the program: the context BeginCollect answers, the parameter the
// walk takes, this module's matching rules, and the proxy nodes, EMITTED_BY
// edges and CORRELATES_WITH edges that reach the service. The emission is
// provable from resolutions handed to the emitter directly; the ARRIVAL needs
// the whole program.

// TestTheContextChangesOnlyTheCloudLinkedRows: a context naming a resource no
// label matches yields no proxy, so the program test observes the MATCH rather
// than the context's mere presence; and a run with no context yields no proxy
// and no EMITTED_BY, with the same log graph proper as a run with one.
func TestTheContextChangesOnlyTheCloudLinkedRows(t *testing.T) {
	loki := checkoutLoki(t)

	unmatched := collected(t, windowParams(loki.URL), declaredContext("i-other", "payments"))
	if n := len(nodesOfType(unmatched, "proxy")); n != 0 {
		t.Fatalf("a context naming a resource no label matches produced %d proxy nodes", n)
	}

	withContext := collected(t, windowParams(loki.URL), declaredContext("i-0abc123", "checkout"))
	withoutContext := collected(t, windowParams(loki.URL), nil)
	if n := len(nodesOfType(withoutContext, "proxy")); n != 0 {
		t.Fatalf("a collect with no context returned %d proxy nodes", n)
	}
	if n := len(edgesOfType(withoutContext, "EMITTED_BY")); n != 0 {
		t.Fatalf("a collect with no context returned %d EMITTED_BY edges", n)
	}
	// And the base floor is identical either way: the context adds families, it
	// does not change the log graph.
	for _, want := range []string{"log-template", "log-stream", "log-chunk", "log-label"} {
		a, b := len(nodesOfType(withContext, want)), len(nodesOfType(withoutContext, want))
		if a == 0 || a != b {
			t.Fatalf("%s nodes: %d with the context, %d without; the context must not change the base floor", want, a, b)
		}
	}
}

// TestAConfirmedCorrelationReachesTheService is the correlation half of the
// same round trip: the context answered at BeginCollect reaches the walk, is
// turned into this module's cloud context, answers the common detector's two
// questions, and the edge the common materializer renders reaches the service.
//
// THE FIXTURE IS TWO SERVICES ERRORING IN THE SAME MINUTE, with a context
// naming both resources and ONE EDGE between them. That edge is the only thing
// that separates this run from its control below.
func TestAConfirmedCorrelationReachesTheService(t *testing.T) {
	loki := correlationLoki(t)
	params := `{"address": "` + loki.URL + `", "start": "2026-09-07T12:00:00Z", "end": "2026-09-07T13:00:00Z"}`

	withDependency := collected(t, params, checkoutPaymentsContext(true))
	edges := edgesOfType(withDependency, "CORRELATES_WITH")
	if len(edges) == 0 {
		t.Fatalf("the collection carries no CORRELATES_WITH edge; the declared dependency did not reach the detector")
	}
	for _, e := range edges {
		if e.GetMethod() != "temporal+cloud-dependency" {
			t.Fatalf("method = %q, want the common module's literal", e.GetMethod())
		}
		if e.GetConfidence() <= 0 {
			t.Fatalf("confidence = %v, want the cooccurrence score", e.GetConfidence())
		}
		// THE COMMON MODULE'S EVIDENCE SHAPE. WHICH SERVICE IS A AND WHICH IS B
		// IS THE DETECTOR'S, not alphabetical, so the assertion is on the SHAPE
		// and the PAIRING rather than on an order this module does not choose.
		evidence := e.GetEvidence()
		fields := regexp.MustCompile(
			`^services=([^,]+),([^ ]+) resources=([^,]+),([^ ]+) score=(\d+\.\d{3})$`).FindStringSubmatch(evidence)
		if fields == nil {
			t.Fatalf("evidence = %q, which is not the common module's shape (or the score is not at three decimals)", evidence)
		}
		serviceA, serviceB, resourceA, resourceB := fields[1], fields[2], fields[3], fields[4]
		if serviceA == serviceB {
			t.Fatalf("evidence = %q, which correlates a service with itself", evidence)
		}
		want := map[string]string{"checkout": "acct-1:i-checkout", "payments": "acct-1:i-payments"}
		for service, resource := range map[string]string{serviceA: resourceA, serviceB: resourceB} {
			expected, known := want[service]
			if !known {
				t.Fatalf("evidence = %q names the unexpected service %q", evidence, service)
			}
			if resource != expected {
				t.Fatalf("evidence = %q pairs service %q with resource %q, want %q", evidence, service, resource, expected)
			}
		}
	}

	// THE CONTROL, one thing varied: the SAME two services, the same two
	// resources, the same overlap, and NO declared edge between them.
	withoutDependency := collected(t, params, checkoutPaymentsContext(false))
	if n := len(edgesOfType(withoutDependency, "CORRELATES_WITH")); n != 0 {
		t.Fatalf("%d CORRELATES_WITH edges with no declared dependency; an unconfirmed pair emits nothing", n)
	}
	if a, b := len(nodesOfType(withDependency, "proxy")), len(nodesOfType(withoutDependency, "proxy")); a != b || a != 2 {
		t.Fatalf("proxy nodes: %d with the dependency, %d without; want 2 both ways", a, b)
	}

	// AND WITH NO CONTEXT AT ALL: no proxies and no correlations.
	bare := collected(t, params, nil)
	if n := len(edgesOfType(bare, "CORRELATES_WITH")); n != 0 {
		t.Fatalf("%d CORRELATES_WITH edges with no context", n)
	}
	if n := len(nodesOfType(bare, "proxy")); n != 0 {
		t.Fatalf("%d proxy nodes with no context", n)
	}
}

// checkoutPaymentsContext is a context answer of the first declared family
// naming the checkout and payments resources; withEdge declares the dependency
// between them.
func checkoutPaymentsContext(withEdge bool) map[string]*knowledgev1.CollectorContextFamily {
	family := collect.DeclaredForeignContext().Families()[0]
	nodeType := collect.DeclaredForeignContext()[family].NodeTypes[0]
	g := &knowledgev1.CollectorContextGraph{
		GraphName: "acct-1",
		Nodes: []*knowledgev1.CollectorContextNode{
			{Id: "i-checkout", Type: nodeType, SymbolName: "checkout"},
			{Id: "i-payments", Type: nodeType, SymbolName: "payments"},
		},
	}
	if withEdge {
		g.Edges = []*knowledgev1.CollectorContextEdge{{FromId: "i-checkout", ToId: "i-payments"}}
	}
	return map[string]*knowledgev1.CollectorContextFamily{family: {Graphs: []*knowledgev1.CollectorContextGraph{g}}}
}

// correlationLoki serves two services erroring inside one minute.
func correlationLoki(t *testing.T) *httptest.Server {
	t.Helper()
	base := time.Date(2026, 9, 7, 12, 30, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "success",
			"data": map[string]any{"result": []map[string]any{
				{
					"stream": map[string]string{"service": "checkout"},
					"values": [][]string{{strconv.FormatInt(base.UnixNano(), 10), "ERROR checkout upstream refused"}},
				},
				{
					"stream": map[string]string{"service": "payments"},
					"values": [][]string{{strconv.FormatInt(base.Add(2*time.Second).UnixNano(), 10), "ERROR payments gateway timed out"}},
				},
			}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}
