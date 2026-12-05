// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
)

// TestSettingsOf_SendsTheDeclarationAndLeavesEmbeddingToTheFlag: the
// registration carries the declared behavior, override, vocabulary and context;
// embeddable is unset unless --embeddable is given, whatever
// the declaration suggests; --print-settings prints the same settings, which
// --settings-file registers unchanged; a settings file with an unknown key
// exits 2 naming it.
func TestSettingsOf_SendsTheDeclarationAndLeavesEmbeddingToTheFlag(t *testing.T) {
	decl := Declaration{
		Behavior: BehaviorDeclaration{
			Embeddable: new(true), Syncable: new(false),
			EmbedFields: []string{"content"}, Bm25Fields: []string{"symbol_name", "content"},
		},
		NodeTypeOverrides: map[string]NodeTypeOverrideDeclaration{"issue": {Embeddable: new(false), EmbedFields: []string{"summary"}}},
		NodeTypes:         []string{"issue"},
		EdgeTypes:         []string{"blocks"},
		Context: ForeignContextDeclaration{
			"aws":  {NodeTypes: []string{"ec2-instance"}, NodeFields: []string{"id", "type"}, MetadataKeys: []string{"region"}, Reason: "reason-aws-is-not-sent"},
			"code": {AllNodeTypes: true, NodeFields: []string{"id"}, EdgeFields: []string{"from_id", "to_id"}, PathBasenames: []string{"Dockerfile"}, Reason: "reason-code-is-not-sent"},
		},
	}
	want := &knowledgev1.CollectorGraphSettings{
		Behavior: &knowledgev1.CollectorBehavior{Syncable: new(false), EmbedFields: []string{"content"}, Bm25Fields: []string{"symbol_name", "content"}},
		NodeTypes: map[string]*knowledgev1.CollectorNodeTypeBehavior{
			"issue": {Embeddable: new(false), EmbedFields: []string{"summary"}},
		},
		Vocabulary: &knowledgev1.CollectorVocabulary{NodeTypes: []string{"issue"}, EdgeTypes: []string{"blocks"}},
		Context: map[string]*knowledgev1.CollectorContextRequest{
			"aws":  {NodeTypes: []string{"ec2-instance"}, NodeFields: []string{"id", "type"}, MetadataKeys: []string{"region"}},
			"code": {AllNodeTypes: true, NodeFields: []string{"id"}, EdgeFields: []string{"from_id", "to_id"}, PathBasenames: []string{"Dockerfile"}},
		},
	}
	got, err := settingsOf(decl, false)
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(got, want) {
		t.Fatalf("settings without --embeddable =\n%v\nwant\n%v", got, want)
	}
	flagged, err := settingsOf(decl, true)
	if err != nil {
		t.Fatal(err)
	}
	if flagged.GetBehavior().Embeddable == nil || !flagged.GetBehavior().GetEmbeddable() {
		t.Errorf("settings with --embeddable carry behavior.embeddable %v, want true", flagged.GetBehavior().Embeddable)
	}

	c := stubCollector{decl: decl, walk: func(context.Context, string, stubParams, ForeignContext) (Result, error) {
		return boardResult(), nil
	}}
	printed := runWith(t.Context(), c, map[string]string{}, "--print-settings")
	parsed := &knowledgev1.CollectorGraphSettings{}
	if printed.code != exitAccepted {
		t.Fatalf("--print-settings exited %d; stderr: %s", printed.code, printed.stderr)
	}
	if err := protojson.Unmarshal([]byte(printed.stdout), parsed); err != nil {
		t.Fatalf("--print-settings printed %s, which is not protobuf JSON: %v", printed.stdout, err)
	}
	if !proto.Equal(parsed, want) {
		t.Fatalf("--print-settings printed %s, want the protobuf JSON of %v", printed.stdout, want)
	}

	dir := t.TempDir()
	file := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(file, []byte(printed.stdout), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := collectortest.NewService(t)
	fromFile := runWith(t.Context(), returning(boardResult()), serviceEnv(svc), "--graph-name", "board", "--settings-file", file)
	regs := svc.Registrations()
	if fromFile.code != exitAccepted || len(regs) != 1 || !proto.Equal(regs[0].GetSettings(), want) {
		t.Fatalf("--settings-file exited %d registering %v, want 0 and %v; stderr: %s", fromFile.code, regs, want, fromFile.stderr)
	}

	unknown := filepath.Join(dir, "unknown.json")
	if err := os.WriteFile(unknown, []byte(`{"vocabulary": {"nodeTypes": ["issue"]}, "vocabularies": {}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := runWith(t.Context(), returning(boardResult()), serviceEnv(svc), "--graph-name", "board", "--settings-file", unknown)
	if bad.code != exitUsage || !strings.Contains(bad.stderr, "vocabularies") || len(svc.Registrations()) != 1 {
		t.Fatalf("a settings file with an unknown key exited %d with stderr %q; want 2 naming vocabularies and no Register", bad.code, bad.stderr)
	}
}

// TestRun_TheDeclaredContextReachesTheWalk: BeginCollect's context reaches the
// walk with every declared family a key, a family with no graphs present and
// empty, and each node's declared fields; a 6 MiB context is received whole.
func TestRun_TheDeclaredContextReachesTheWalk(t *testing.T) {
	declaring := func(ctx ForeignContextDeclaration, walk func(context.Context, string, stubParams, ForeignContext) (Result, error)) stubCollector {
		d := stubDeclaration()
		d.Context = ctx
		return stubCollector{decl: d, walk: walk}
	}
	svc := collectortest.NewService(t)
	svc.Context = map[string]*knowledgev1.CollectorContextFamily{
		"aws": {Graphs: []*knowledgev1.CollectorContextGraph{{
			GraphName: "prod",
			Nodes:     []*knowledgev1.CollectorContextNode{{Id: "i-1", Type: "ec2-instance", Metadata: map[string]string{"region": "us-east-1"}}},
			Edges:     []*knowledgev1.CollectorContextEdge{{FromId: "i-1", ToId: "i-2"}},
		}}},
		"k8s": {},
	}
	var seen ForeignContext
	c := declaring(ForeignContextDeclaration{
		"aws": {NodeTypes: []string{"ec2-instance"}, NodeFields: []string{"id", "type"}, MetadataKeys: []string{"region"}, EdgeFields: []string{"from_id", "to_id"}},
		"k8s": {},
	}, func(_ context.Context, _ string, _ stubParams, f ForeignContext) (Result, error) {
		seen = f
		return boardResult(), nil
	})
	if got := runWith(t.Context(), c, serviceEnv(svc), "--graph-name", "board"); got.code != exitAccepted {
		t.Fatalf("exit %d; stderr: %s", got.code, got.stderr)
	}
	k8s, declared := seen["k8s"]
	if fams := seen.Families(); len(fams) != 2 || !declared || len(k8s) != 0 {
		t.Fatalf("the walk received the families %v with k8s %v (present %v); want aws and k8s, k8s present and empty", fams, k8s, declared)
	}
	aws := seen["aws"]
	if len(aws) != 1 || aws[0].GraphName != "prod" || len(aws[0].Nodes) != 1 || len(aws[0].Edges) != 1 ||
		aws[0].Nodes[0].ID != "i-1" || aws[0].Nodes[0].Type != "ec2-instance" || aws[0].Nodes[0].Metadata["region"] != "us-east-1" ||
		aws[0].Edges[0] != (ForeignEdge{FromID: "i-1", ToID: "i-2"}) {
		t.Fatalf("the aws family reached the walk as %+v", aws)
	}

	t.Run("context_of_6MiB", func(t *testing.T) {
		svc := collectortest.NewService(t)
		const size = 6 << 20
		svc.Context = map[string]*knowledgev1.CollectorContextFamily{"code": {Graphs: []*knowledgev1.CollectorContextGraph{{
			GraphName: "repo",
			Nodes:     []*knowledgev1.CollectorContextNode{{Id: "f", Content: strings.Repeat("x", size)}},
		}}}}
		var received int
		c := declaring(ForeignContextDeclaration{FamilyCode: {AllNodeTypes: true, NodeFields: []string{"id", "content"}}},
			func(_ context.Context, _ string, _ stubParams, f ForeignContext) (Result, error) {
				for _, g := range f.Graphs(FamilyCode) {
					for _, n := range g.Nodes {
						received += len(n.Content)
					}
				}
				return boardResult(), nil
			})
		if got := runWith(t.Context(), c, serviceEnv(svc), "--graph-name", "board"); got.code != exitAccepted || received != size {
			t.Fatalf("exit %d with %d bytes of context received, want 0 and %d; stderr: %s", got.code, received, size, got.stderr)
		}
	})
}
