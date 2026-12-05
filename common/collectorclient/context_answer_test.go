// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"context"
	"reflect"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
)

// TestRun_TheWalkReceivesOnlyWhatItsRegistrationDeclared: with the test
// service holding three families, a collector receives exactly the families
// its registration declared (none when it declared none, a declared family the
// service holds no graph of present and empty) and, in each, only the declared
// node types, path base names, node fields, metadata keys and edges.
func TestRun_TheWalkReceivesOnlyWhatItsRegistrationDeclared(t *testing.T) {
	held := map[string]*knowledgev1.CollectorContextFamily{
		"aws": {Graphs: []*knowledgev1.CollectorContextGraph{{
			GraphName: "prod",
			Nodes: []*knowledgev1.CollectorContextNode{
				{Id: "i-1", Type: "ec2-instance", SymbolName: "web", Metadata: map[string]string{"region": "us-east-1", "owner": "ops"}},
				{Id: "b-1", Type: "s3-bucket"},
			},
			Edges: []*knowledgev1.CollectorContextEdge{{FromId: "i-1", ToId: "i-2"}, {FromId: "x", ToId: "y"}},
		}}},
		FamilyCode: {Graphs: []*knowledgev1.CollectorContextGraph{{
			GraphName: "repo",
			Nodes: []*knowledgev1.CollectorContextNode{
				{Id: "c1", Type: "file", FilePath: "deploy/Chart.yaml", Content: "apiVersion: v2"},
				{Id: "c2", Type: "file", FilePath: "src/main.go"},
			},
			Edges: []*knowledgev1.CollectorContextEdge{{FromId: "c1", ToId: "d1"}, {FromId: "y", ToId: "z"}},
		}}},
		"k8s": {Graphs: []*knowledgev1.CollectorContextGraph{{GraphName: "cluster"}}},
	}
	for _, r := range []struct {
		name string
		decl ForeignContextDeclaration
		want ForeignContext
	}{
		{name: "declares_nothing", want: ForeignContext{}},
		{name: "declares_one_of_the_held_families", decl: ForeignContextDeclaration{"k8s": {}},
			want: ForeignContext{"k8s": {{GraphName: "cluster"}}}},
		{name: "declares_a_family_the_service_holds_no_graph_of", decl: ForeignContextDeclaration{"gcp": {}},
			want: ForeignContext{"gcp": {}}},
		{name: "node_types_fields_and_metadata_keys",
			decl: ForeignContextDeclaration{"aws": {NodeTypes: []string{"ec2-instance"}, NodeFields: []string{"id"}, MetadataKeys: []string{"region", "zone"}}},
			want: ForeignContext{"aws": {{GraphName: "prod", Nodes: []ForeignNode{{ID: "i-1", Metadata: map[string]string{"region": "us-east-1"}}}}}}},
		{name: "every_node_type_path_base_names_and_edges",
			decl: ForeignContextDeclaration{FamilyCode: {AllNodeTypes: true, NodeFields: []string{"id", "file_path"}, EdgeFields: []string{"from_id", "to_id"}, PathBasenames: []string{"Chart.yaml"}}},
			want: ForeignContext{FamilyCode: {{GraphName: "repo", Nodes: []ForeignNode{{ID: "c1", FilePath: "deploy/Chart.yaml"}}, Edges: []ForeignEdge{{FromID: "c1", ToID: "d1"}}}}}},
	} {
		t.Run(r.name, func(t *testing.T) {
			svc := collectortest.NewService(t)
			svc.Context = held
			d := stubDeclaration()
			d.Context = r.decl
			var seen ForeignContext
			c := stubCollector{decl: d, walk: func(_ context.Context, _ string, _ stubParams, f ForeignContext) (Result, error) {
				seen = f
				return boardResult(), nil
			}}
			if got := runWith(t.Context(), c, serviceEnv(svc), "--graph-name", "board"); got.code != exitAccepted {
				t.Fatalf("exit %d; stderr: %s", got.code, got.stderr)
			}
			if !reflect.DeepEqual(seen, r.want) {
				t.Errorf("the walk received\n%#v\nwant\n%#v", seen, r.want)
			}
		})
	}
}

// TestRun_TheContextReportIsPrintedOnStderr: a collector declaring a family the
// service holds no graph of is accepted and prints the service's context
// report on stderr as one line prefixed with its name; a collector declaring
// nothing prints nothing on stderr.
func TestRun_TheContextReportIsPrintedOnStderr(t *testing.T) {
	for _, r := range []struct {
		name       string
		decl       ForeignContextDeclaration
		wantStderr string
	}{
		{name: "declares_a_family_the_service_holds_no_graph_of", decl: ForeignContextDeclaration{"gcp": {}},
			wantStderr: "stub collector: foreign context: gcp (no collector registered here; answered empty).\n"},
		{name: "declares_nothing", wantStderr: ""},
	} {
		t.Run(r.name, func(t *testing.T) {
			svc := collectortest.NewService(t)
			d := stubDeclaration()
			d.Context = r.decl
			c := stubCollector{decl: d, walk: func(context.Context, string, stubParams, ForeignContext) (Result, error) {
				return boardResult(), nil
			}}
			got := runWith(t.Context(), c, serviceEnv(svc), "--graph-name", "board")
			if got.code != exitAccepted {
				t.Fatalf("exit %d; stderr: %s", got.code, got.stderr)
			}
			if got.stderr != r.wantStderr {
				t.Errorf("stderr is %q, want %q", got.stderr, r.wantStderr)
			}
		})
	}
}
