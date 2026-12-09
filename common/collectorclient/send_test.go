// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// TestSend_FillsRequestsToTheBoundInOrder: 192 nodes of 64 KiB content and
// 1,000 edges arrive in the walk's order in 4 requests numbered 1 to 4, none
// over the service's bound: a node is 65,558 bytes in a request, so 63 fill
// one, the nodes take four and the edges join the fourth. An empty result
// sends no SendRows and finishes with last_sequence 0. A removal id that does
// not fit the request a node filled is sent in a second request holding only
// it. A node too large for a request of its own is refused naming it and its
// size, with nothing more sent when rows came before it, and the collection is
// not finished.
func TestSend_FillsRequestsToTheBoundInOrder(t *testing.T) {
	const nodeContent = 64 << 10
	content := strings.Repeat("x", nodeContent)
	var big Result
	for i := range (12 << 20) / nodeContent {
		big.Nodes = append(big.Nodes, Node{ID: fmt.Sprintf("n%04d", i), Type: "issue", Content: content})
	}
	for i := range 1000 {
		big.Edges = append(big.Edges, Edge{FromID: fmt.Sprintf("n%04d", i%len(big.Nodes)), ToID: fmt.Sprintf("e%04d", i), Type: "blocks"})
	}
	big.Complete = Complete()

	svc := collectortest.NewService(t)
	got := runWith(t.Context(), returning(big), serviceEnv(svc), "--graph-name", "board")
	if got.code != exitAccepted {
		t.Fatalf("exit %d, want 0; stderr: %s", got.code, got.stderr)
	}
	c := svc.Collections()[0]
	if !c.Finished || c.Requests != 4 || c.LastSequence != 4 || c.LargestRequest > maxRequestBytes {
		t.Fatalf("finished %v after %d requests, last sequence %d, largest %d bytes; want finished after 4 requests numbered 1 to 4, none over %d",
			c.Finished, c.Requests, c.LastSequence, c.LargestRequest, maxRequestBytes)
	}
	if len(c.Nodes) != len(big.Nodes) || len(c.Edges) != len(big.Edges) {
		t.Fatalf("%d nodes and %d edges arrived, want %d and %d", len(c.Nodes), len(c.Edges), len(big.Nodes), len(big.Edges))
	}
	for i, n := range c.Nodes {
		if n.GetId() != big.Nodes[i].ID {
			t.Fatalf("nodes[%d] arrived as %q, want %q: the walk's order is not kept", i, n.GetId(), big.Nodes[i].ID)
		}
	}
	for i, e := range c.Edges {
		if e.GetToId() != big.Edges[i].ToID {
			t.Fatalf("edges[%d] arrived to %q, want %q: the walk's order is not kept", i, e.GetToId(), big.Edges[i].ToID)
		}
	}

	t.Run("empty_result", func(t *testing.T) {
		svc := collectortest.NewService(t)
		got := runWith(t.Context(), returning(Result{Complete: Complete()}), serviceEnv(svc), "--graph-name", "board")
		c := svc.Collections()
		if got.code != exitAccepted || len(c) != 1 || !c[0].Finished || c[0].Requests != 0 || c[0].LastSequence != 0 {
			t.Fatalf("exit %d, collections %+v; want 0 and one finished collection with no SendRows; stderr: %s", got.code, c, got.stderr)
		}
	})

	t.Run("removal_starts_a_second_request", func(t *testing.T) {
		svc := collectortest.NewService(t)
		node := Node{ID: "n", Type: "issue"}
		requestSize := func() int {
			return requestBaseSize("collection-1", 1) + protowire.SizeTag(sendRowsNodesField) + protowire.SizeBytes(proto.Size(nodeProto(&node)))
		}
		for l := maxRequestBytes; ; l -= requestSize() - maxRequestBytes {
			node.Content = strings.Repeat("x", l)
			if requestSize() <= maxRequestBytes {
				break
			}
		}
		got := runWith(t.Context(), returning(Result{Nodes: []Node{node}, RemoveNodeIDs: []string{"GONE-1"}, Complete: Incomplete("one issue per run")}),
			serviceEnv(svc), "--graph-name", "board")
		c := svc.Collections()
		if got.code != exitAccepted || len(c) != 1 || !c[0].Finished {
			t.Fatalf("exit %d, collections %+v; want 0 and one finished collection; stderr: %s", got.code, c, got.stderr)
		}
		if c[0].Requests != 2 || c[0].LastSequence != 2 || c[0].LargestRequest != maxRequestBytes || len(c[0].Nodes) != 1 ||
			!slices.Equal(c[0].RemoveNodeIDs, []string{"GONE-1"}) {
			t.Fatalf("%d requests, last sequence %d, largest %d bytes, %d nodes, removals %v; "+
				"want the node filling request 1 to the %d-byte bound and GONE-1 in request 2",
				c[0].Requests, c[0].LastSequence, c[0].LargestRequest, len(c[0].Nodes), c[0].RemoveNodeIDs, maxRequestBytes)
		}
	})

	hugeNode := Node{ID: "huge", Type: "issue", Content: strings.Repeat("x", 5<<20)}
	for _, row := range []struct {
		name  string
		nodes []Node
		want  string
	}{
		{name: "node_over_the_bound", nodes: []Node{hugeNode}, want: `nodes[0] (id "huge") is 52428`},
		{name: "node_over_the_bound_after_others", nodes: []Node{{ID: "a", Type: "issue"}, {ID: "b", Type: "issue"}, hugeNode}, want: `nodes[2] (id "huge") is 52428`},
	} {
		t.Run(row.name, func(t *testing.T) {
			svc := collectortest.NewService(t)
			got := runWith(t.Context(), returning(Result{Nodes: row.nodes, Complete: Complete()}), serviceEnv(svc), "--graph-name", "board")
			if got.code != exitRefused || !strings.Contains(got.stderr, row.want) || strings.Contains(got.stderr, "refused") {
				t.Fatalf("exit %d with stderr %q; want 1 naming the row, its id and its encoded size, not as a refusal", got.code, got.stderr)
			}
			if c := svc.Collections(); len(c) != 1 || c[0].Finished || c[0].Requests != 0 {
				t.Errorf("collections = %+v, want one unfinished collection that was sent nothing", c)
			}
		})
	}
}

// TestNodeAndEdgeProto_CarryEveryField: every field of Node and Edge, each set
// to a distinct value, reaches the CollectorNode or CollectorEdge field of the
// same name, and every field of the two messages is reached.
func TestNodeAndEdgeProto_CarryEveryField(t *testing.T) {
	var n Node
	var e Edge
	unfilled := slices.Concat(fillDistinct(reflect.ValueOf(&n).Elem()), fillDistinct(reflect.ValueOf(&e).Elem()))
	if len(unfilled) > 0 {
		t.Fatalf("this test cannot fill %v", unfilled)
	}
	for _, problem := range slices.Concat(
		uncarried(reflect.ValueOf(n), nodeProto(&n).ProtoReflect()),
		uncarried(reflect.ValueOf(e), edgeProto(&e).ProtoReflect()),
	) {
		t.Error(problem)
	}
}

// fillDistinct sets every field of the struct v to a value no other field
// holds, and answers the fields of a kind it cannot fill.
func fillDistinct(v reflect.Value) []string {
	var unfilled []string
	for i := range v.NumField() {
		f, name := v.Field(i), v.Type().Field(i).Name
		switch f.Kind() {
		case reflect.String:
			f.SetString("v-" + name)
		case reflect.Int:
			f.SetInt(int64(100 + i))
		case reflect.Float64:
			f.SetFloat(float64(i) + 0.5)
		case reflect.Bool:
			f.SetBool(true)
		case reflect.Map:
			f.Set(reflect.ValueOf(map[string]string{"k-" + name: "v-" + name}))
		default:
			unfilled = append(unfilled, fmt.Sprintf("%s.%s (a %s)", v.Type().Name(), name, f.Kind()))
		}
	}
	return unfilled
}

// uncarried answers each field of the struct v that the field of m named by the
// struct field's json name does not hold, and each field of m no field of v
// reaches.
func uncarried(v reflect.Value, m protoreflect.Message) []string {
	var problems []string
	fields := m.Descriptor().Fields()
	reached := map[protoreflect.Name]bool{}
	for i := range v.NumField() {
		sf := v.Type().Field(i)
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		fd := fields.ByName(protoreflect.Name(name))
		if fd == nil {
			problems = append(problems, fmt.Sprintf("%s.%s has no field %q in %s", v.Type().Name(), sf.Name, name, m.Descriptor().Name()))
			continue
		}
		reached[fd.Name()] = true
		want := v.Field(i).Interface()
		if fd.IsMap() {
			got := map[string]string{}
			m.Get(fd).Map().Range(func(k protoreflect.MapKey, val protoreflect.Value) bool {
				got[k.String()] = val.String()
				return true
			})
			if !maps.Equal(got, want.(map[string]string)) {
				problems = append(problems, fmt.Sprintf("%s.%s = %v reached %s as %v", v.Type().Name(), sf.Name, want, fd.Name(), got))
			}
			continue
		}
		if got := fmt.Sprint(m.Get(fd).Interface()); got != fmt.Sprint(want) {
			problems = append(problems, fmt.Sprintf("%s.%s = %v reached %s as %v", v.Type().Name(), sf.Name, want, fd.Name(), got))
		}
	}
	for i := range fields.Len() {
		if !reached[fields.Get(i).Name()] {
			problems = append(problems, fmt.Sprintf("%s.%s is reached by no field of %s", m.Descriptor().Name(), fields.Get(i).Name(), v.Type().Name()))
		}
	}
	return problems
}
