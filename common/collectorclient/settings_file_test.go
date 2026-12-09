// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"bytes"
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

// TestRun_ASettingsFileThatDoesNotAskForTheRunsOwnContextIsRefused: for a
// collector declaring FamilyOwn, a --settings-file run registers the file only
// when its context request for the graph type the run collects into asks for
// all FamilyOwn asks for. A file printed under another graph type, one with
// that request removed, keyed ":own", or narrowed by a node type, node field,
// metadata key, edge field or all node types exits 2 naming the graph types
// and what is missing, with no Register, no walk, and the file as it was; so
// does --print-settings with such a file. A file printed under the run's type,
// or widened, is registered as written and the walk reads the run's graph
// under FamilyOwn.
func TestRun_ASettingsFileThatDoesNotAskForTheRunsOwnContextIsRefused(t *testing.T) {
	own := ForeignFamilyDeclaration{NodeTypes: []string{"issue"}, NodeFields: []string{"id"}, MetadataKeys: []string{"state"}, EdgeFields: []string{"from_id"}}
	allTypes := ForeignFamilyDeclaration{AllNodeTypes: true, NodeFields: []string{"id"}}
	for _, row := range []struct {
		name         string
		own          ForeignFamilyDeclaration
		printedUnder string
		runUnder     string
		print        bool
		edit         func(s *knowledgev1.CollectorGraphSettings)
		named        []string
	}{
		{name: "printed_under_the_run_type", own: own, printedUnder: "research", runUnder: "research"},
		{name: "printed_under_the_collector_name_run_under_it", own: own, printedUnder: stubSpec.Name, runUnder: stubSpec.Name},
		{name: "printed_under_the_collector_name_run_under_research", own: own, printedUnder: stubSpec.Name, runUnder: "research",
			named: []string{`"stub"`, `"research"`}},
		{name: "printed_under_research_run_under_the_collector_name", own: own, printedUnder: "research", runUnder: stubSpec.Name,
			named: []string{`"research"`, `"stub"`}},
		{name: "print_settings_printed_under_another_type", own: own, printedUnder: stubSpec.Name, runUnder: "research", print: true,
			named: []string{`"stub"`, `"research"`}},
		{name: "own_request_removed", own: own, printedUnder: "research", runUnder: "research",
			edit:  func(s *knowledgev1.CollectorGraphSettings) { delete(s.Context, "research") },
			named: []string{`"aws"`, `"research"`}},
		{name: "every_request_removed", own: own, printedUnder: "research", runUnder: "research",
			edit:  func(s *knowledgev1.CollectorGraphSettings) { s.Context = nil },
			named: []string{"no graph type's context", `"research"`}},
		{name: "own_request_keyed_own_literally", own: own, printedUnder: "research", runUnder: "research",
			edit: func(s *knowledgev1.CollectorGraphSettings) {
				s.Context[FamilyOwn] = s.Context["research"]
				delete(s.Context, "research")
			},
			named: []string{`":own"`, `"research"`}},
		{name: "own_node_type_dropped", own: own, printedUnder: "research", runUnder: "research",
			edit:  func(s *knowledgev1.CollectorGraphSettings) { s.Context["research"].NodeTypes = []string{"epic"} },
			named: []string{`"research"`, `node type "issue"`}},
		{name: "own_node_field_dropped", own: own, printedUnder: "research", runUnder: "research",
			edit:  func(s *knowledgev1.CollectorGraphSettings) { s.Context["research"].NodeFields = []string{"type"} },
			named: []string{`"research"`, `node field "id"`}},
		{name: "own_metadata_key_dropped", own: own, printedUnder: "research", runUnder: "research",
			edit:  func(s *knowledgev1.CollectorGraphSettings) { s.Context["research"].MetadataKeys = nil },
			named: []string{`"research"`, `metadata key "state"`}},
		{name: "own_edge_field_dropped", own: own, printedUnder: "research", runUnder: "research",
			edit:  func(s *knowledgev1.CollectorGraphSettings) { s.Context["research"].EdgeFields = []string{"to_id"} },
			named: []string{`"research"`, `edge field "from_id"`}},
		{name: "own_all_node_types_narrowed_to_a_list", own: allTypes, printedUnder: "research", runUnder: "research",
			edit: func(s *knowledgev1.CollectorGraphSettings) {
				s.Context["research"].AllNodeTypes, s.Context["research"].NodeTypes = false, []string{"issue"}
			},
			named: []string{`"research"`, "all node types"}},
		{name: "own_widened", own: own, printedUnder: "research", runUnder: "research",
			edit: func(s *knowledgev1.CollectorGraphSettings) {
				s.Context["research"].MetadataKeys = append(s.Context["research"].MetadataKeys, "assignee")
			}},
		{name: "own_node_types_widened_to_all", own: own, printedUnder: "research", runUnder: "research",
			edit: func(s *knowledgev1.CollectorGraphSettings) {
				s.Context["research"].AllNodeTypes, s.Context["research"].NodeTypes = true, nil
			}},
	} {
		t.Run(row.name, func(t *testing.T) {
			walked := false
			var seen ForeignContext
			d := stubDeclaration()
			d.Context = ForeignContextDeclaration{FamilyOwn: row.own, "aws": {}}
			c := stubCollector{decl: d, walk: func(_ context.Context, _ string, _ stubParams, f ForeignContext) (Result, error) {
				walked, seen = true, f
				return boardResult(), nil
			}}
			printed := runWith(t.Context(), c, map[string]string{}, "--print-settings", "--graph-type", row.printedUnder)
			if printed.code != exitAccepted {
				t.Fatalf("--print-settings exited %d; stderr: %s", printed.code, printed.stderr)
			}
			raw := []byte(printed.stdout)
			if row.edit != nil {
				s := &knowledgev1.CollectorGraphSettings{}
				if err := protojson.Unmarshal(raw, s); err != nil {
					t.Fatal(err)
				}
				row.edit(s)
				var err error
				if raw, err = (protojson.MarshalOptions{Multiline: true}).Marshal(s); err != nil {
					t.Fatal(err)
				}
			}
			file := filepath.Join(t.TempDir(), "settings.json")
			if err := os.WriteFile(file, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			svc := collectortest.NewService(t)
			svc.Context = map[string]*knowledgev1.CollectorContextFamily{
				row.runUnder: {Graphs: []*knowledgev1.CollectorContextGraph{{
					GraphName: "board", Nodes: []*knowledgev1.CollectorContextNode{{Id: "ISSUE-1", Type: "issue"}},
				}}},
			}
			args := []string{"--graph-name", "board", "--settings-file", file}
			if row.runUnder != stubSpec.Name {
				args = append(args, "--graph-type", row.runUnder)
			}
			if row.print {
				args = append(args, "--print-settings")
			}
			got := runWith(t.Context(), c, serviceEnv(svc), args...)
			after, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(after, raw) {
				t.Errorf("the run rewrote the settings file:\n%s\nwas:\n%s", after, raw)
			}
			if row.named != nil {
				if got.code != exitUsage || walked || len(svc.Registrations()) != 0 || got.stdout != "" {
					t.Fatalf("exit %d, walked %v, %d registrations, stdout %q; want exit 2 with no Register, no walk and nothing printed; stderr: %s",
						got.code, walked, len(svc.Registrations()), got.stdout, got.stderr)
				}
				for _, want := range row.named {
					if !strings.Contains(got.stderr, want) {
						t.Errorf("stderr %q does not name %s", got.stderr, want)
					}
				}
				return
			}
			if got.code != exitAccepted {
				t.Fatalf("exit %d; stderr: %s", got.code, got.stderr)
			}
			want := &knowledgev1.CollectorGraphSettings{}
			if err := protojson.Unmarshal(raw, want); err != nil {
				t.Fatal(err)
			}
			if regs := svc.Registrations(); len(regs) != 1 || !proto.Equal(regs[0].GetSettings(), want) {
				t.Fatalf("registered %v, want the file's settings as written", regs)
			}
			if g := seen.Graphs(FamilyOwn); len(g) != 1 || g[0].GraphName != "board" || len(g[0].Nodes) != 1 || g[0].Nodes[0].ID != "ISSUE-1" {
				t.Errorf("the walk received under FamilyOwn %+v, want the board graph of %s holding ISSUE-1", g, row.runUnder)
			}
		})
	}
}
