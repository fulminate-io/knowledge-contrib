// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"reflect"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// The text a test puts in a field, a byte that is not UTF-8 followed by a
// literal backslash sequence, and the text the service must receive for it.
const (
	notUTF8       = "caf\xe9 \\x41"
	notUTF8OnWire = `caf\xe9 \x41`
)

// TestRun_TextThatIsNotUTF8IsEscapedAndTheCollectionAccepted: a byte that is
// not valid UTF-8 in any string the run sends (each node and edge string
// field, a metadata key and value, the incomplete reason, an id named for
// removal, the graph name and type, the version stamp, a declared type)
// reaches the service as \xNN in lowercase hex with the text around it, a
// literal backslash sequence included, unchanged; the run exits 0 and the
// collection is finished.
func TestRun_TextThatIsNotUTF8IsEscapedAndTheCollectionAccepted(t *testing.T) {
	type row struct {
		name    string
		result  Result
		args    []string
		version string
		edit    func(*Declaration)
		// got is the text the service received where the bad text was put.
		got func(svc *collectortest.Service, c collectortest.Collection) string
	}
	var rows []row
	protoField := func(m proto.Message, name string) string {
		r := m.ProtoReflect()
		return r.Get(r.Descriptor().Fields().ByName(protoreflect.Name(name))).String()
	}
	nodeType := reflect.TypeFor[Node]()
	for i := range nodeType.NumField() {
		sf := nodeType.Field(i)
		if sf.Type.Kind() != reflect.String {
			continue
		}
		field, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		n := Node{ID: "n1", Type: "issue"}
		reflect.ValueOf(&n).Elem().Field(i).SetString(notUTF8)
		rows = append(rows, row{name: "node_" + field, result: Result{Nodes: []Node{n}, Complete: Complete()},
			got: func(_ *collectortest.Service, c collectortest.Collection) string {
				return protoField(c.Nodes[0], field)
			}})
	}
	edgeType := reflect.TypeFor[Edge]()
	for i := range edgeType.NumField() {
		sf := edgeType.Field(i)
		if sf.Type.Kind() != reflect.String {
			continue
		}
		field, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		e := Edge{FromID: "a", ToID: "b", Type: "blocks"}
		reflect.ValueOf(&e).Elem().Field(i).SetString(notUTF8)
		rows = append(rows, row{name: "edge_" + field, result: Result{Nodes: boardResult().Nodes, Edges: []Edge{e}, Complete: Complete()},
			got: func(_ *collectortest.Service, c collectortest.Collection) string {
				return protoField(c.Edges[0], field)
			}})
	}
	rows = append(rows,
		row{name: "node_metadata_key", result: Result{Nodes: []Node{{ID: "n1", Type: "issue", Metadata: map[string]string{notUTF8: "v"}}}, Complete: Complete()},
			got: func(_ *collectortest.Service, c collectortest.Collection) string {
				for k := range c.Nodes[0].GetMetadata() {
					return k
				}
				return ""
			}},
		row{name: "node_metadata_value", result: Result{Nodes: []Node{{ID: "n1", Type: "issue", Metadata: map[string]string{"line": notUTF8}}}, Complete: Complete()},
			got: func(_ *collectortest.Service, c collectortest.Collection) string {
				return c.Nodes[0].GetMetadata()["line"]
			}},
		row{name: "incomplete_reason", result: Result{Nodes: boardResult().Nodes, Complete: Incomplete(notUTF8)},
			got: func(_ *collectortest.Service, c collectortest.Collection) string { return c.IncompleteReason }},
		row{name: "remove_node_id", result: Result{Nodes: boardResult().Nodes, RemoveNodeIDs: []string{notUTF8}, Complete: Complete()},
			got: func(_ *collectortest.Service, c collectortest.Collection) string {
				return strings.Join(c.RemoveNodeIDs, " ")
			}},
		row{name: "graph_name", args: []string{"--graph-name", notUTF8},
			got: func(_ *collectortest.Service, c collectortest.Collection) string { return c.GraphName }},
		row{name: "graph_type", args: []string{"--graph-name", "board", "--graph-type", notUTF8},
			got: func(svc *collectortest.Service, c collectortest.Collection) string {
				if reg := svc.Registrations(); len(reg) != 1 || reg[0].GetGraphType() != c.GraphType {
					return "the Register and the collection name different graph types"
				}
				return c.GraphType
			}},
		row{name: "version_stamp", version: notUTF8,
			got: func(_ *collectortest.Service, c collectortest.Collection) string { return c.CollectorVersion }},
		row{name: "declared_context_family", edit: func(d *Declaration) {
			d.Context = ForeignContextDeclaration{notUTF8: {NodeTypes: []string{"file"}}}
		},
			got: func(svc *collectortest.Service, _ collectortest.Collection) string {
				for family := range svc.Registrations()[0].GetSettings().GetContext() {
					return family
				}
				return ""
			}},
		row{name: "declared_node_type", edit: func(d *Declaration) { d.NodeTypes = append(d.NodeTypes, notUTF8) },
			got: func(svc *collectortest.Service, _ collectortest.Collection) string {
				return svc.Registrations()[0].GetSettings().GetVocabulary().GetNodeTypes()[1]
			}},
	)
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			if r.version != "" {
				old := version
				version = r.version
				t.Cleanup(func() { version = old })
			}
			c := returning(boardResult())
			if r.result.Complete.IsAsserted() {
				c = returning(r.result)
			}
			if r.edit != nil {
				r.edit(&c.decl)
			}
			args := r.args
			if args == nil {
				args = []string{"--graph-name", "board"}
			}
			svc := collectortest.NewService(t)
			got := runWith(t.Context(), c, serviceEnv(svc), args...)
			cols := svc.Collections()
			if got.code != exitAccepted || len(cols) != 1 || !cols[0].Finished {
				t.Fatalf("exit %d with collections %+v; want 0 and one finished collection; stderr: %s", got.code, cols, got.stderr)
			}
			if text := r.got(svc, cols[0]); text != notUTF8OnWire {
				t.Errorf("the service received %q, want %q", text, notUTF8OnWire)
			}
		})
	}
}

// TestRun_AnEscapedIDStillMeetsItsEdge: a node id holding a Latin-1 byte and
// an edge to it are escaped alike, so at the service the edge's to_id is the
// node's id.
func TestRun_AnEscapedIDStillMeetsItsEdge(t *testing.T) {
	svc := collectortest.NewService(t)
	result := Result{
		Nodes:    []Node{{ID: "caf\xe9", Type: "issue"}, {ID: "b", Type: "issue"}},
		Edges:    []Edge{{FromID: "b", ToID: "caf\xe9", Type: "blocks"}},
		Complete: Complete(),
	}
	got := runWith(t.Context(), returning(result), serviceEnv(svc), "--graph-name", "board")
	cols := svc.Collections()
	if got.code != exitAccepted || len(cols) != 1 || !cols[0].Finished {
		t.Fatalf("exit %d with collections %+v; want 0 and one finished collection; stderr: %s", got.code, cols, got.stderr)
	}
	node, edge := cols[0].Nodes[0], cols[0].Edges[0]
	if node.GetId() != `caf\xe9` || edge.GetToId() != node.GetId() {
		t.Errorf("node id %q and edge to_id %q; want both %q", node.GetId(), edge.GetToId(), `caf\xe9`)
	}
}

// TestRun_ParamsThatAreNotUTF8AreRefused: params whose JSON text is not valid
// UTF-8 exit 2 naming the params and make no call, where decoding them would
// have put U+FFFD in their place.
func TestRun_ParamsThatAreNotUTF8AreRefused(t *testing.T) {
	svc := collectortest.NewService(t)
	got := runWith(t.Context(), returning(boardResult()), serviceEnv(svc), "--graph-name", "board", "--params", "{\"note\":\"caf\xe9\"}")
	if got.code != exitUsage || !strings.Contains(got.stderr, "the params are not valid UTF-8") || len(svc.Registrations()) != 0 {
		t.Fatalf("exit %d with %d Register calls; want 2 naming the params and none; stderr: %s", got.code, len(svc.Registrations()), got.stderr)
	}
}
