// SPDX-License-Identifier: Apache-2.0

package awswalk

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// TestTheProgramSendsItsWalkToTheService runs the collector program over the
// fixture account against a collector service: it exits 0, and the one
// finished collection of aws/acct holds, in order, exactly the nodes and edges
// the same walk returns when called directly with the same params, with the
// completeness that walk asserts. The params name a region the fixture does not
// default to, so a program that dropped them would stamp the wrong region.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	const region = "eu-west-1"
	want := runWalk(t, fixtureClients(), Params{Region: region})
	if len(want.Nodes) == 0 || len(want.Edges) == 0 {
		t.Fatal("the fixture walk returned no rows, so the comparison below would pass on nothing")
	}
	svc := collectortest.NewService(t)

	self, err := os.Executable()
	if err != nil {
		t.Fatalf("resolving the test binary: %v", err)
	}
	dir := t.TempDir()
	stdoutPath, stderrPath := filepath.Join(dir, "stdout"), filepath.Join(dir, "stderr")
	stdout, err := os.Create(stdoutPath)
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := os.Create(stderrPath)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "--graph-name", "acct", "--params", `{"region": "`+region+`"}`)
	cmd.Env = []string{
		programModeEnv + "=1",
		"KNOWLEDGE_CLIENT_URL=" + svc.URL,
		"KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token,
		"PATH=" + os.Getenv("PATH"),
	}
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = stdout, stderr
	runErr := cmd.Run()
	_ = stdout.Close()
	_ = stderr.Close()
	out, _ := os.ReadFile(stdoutPath)
	errOut, _ := os.ReadFile(stderrPath)
	if runErr != nil {
		t.Fatalf("the program failed: %v\nstdout: %s\nstderr: %s", runErr, out, errOut)
	}

	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || cols[0].GraphType != "aws" || cols[0].GraphName != "acct" {
		t.Fatalf("collections = %+v, want one finished collection of aws/acct; stderr: %s", cols, errOut)
	}
	got := cols[0]
	if got.Complete != want.Complete.IsComplete() {
		t.Errorf("the collection was sent complete=%v, and the walk asserted complete=%v", got.Complete, want.Complete.IsComplete())
	}
	if len(got.Nodes) != len(want.Nodes) {
		t.Fatalf("the collection holds %d nodes, and the walk returned %d", len(got.Nodes), len(want.Nodes))
	}
	for i, w := range want.Nodes {
		g := got.Nodes[i]
		if g.GetId() != w.ID || g.GetType() != w.Type || g.GetSymbolName() != w.SymbolName ||
			g.GetSummary() != w.Summary || g.GetContent() != w.Content || g.GetSource() != w.Source ||
			!maps.Equal(g.GetMetadata(), w.Metadata) {
			t.Errorf("nodes[%d] reached the service as %v, and the walk returned %+v", i, g, w)
		}
	}
	if len(got.Edges) != len(want.Edges) {
		t.Fatalf("the collection holds %d edges, and the walk returned %d", len(got.Edges), len(want.Edges))
	}
	for i, w := range want.Edges {
		g := got.Edges[i]
		if g.GetFromId() != w.FromID || g.GetToId() != w.ToID || g.GetType() != w.Type ||
			g.GetMethod() != w.Method || g.GetEvidence() != w.Evidence {
			t.Errorf("edges[%d] reached the service as %v, and the walk returned %+v", i, g, w)
		}
	}
}
