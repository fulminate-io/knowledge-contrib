// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/walk"
)

// programModeEnv switches this test binary into the collector program, its walk
// answering the canned enumeration below.
const programModeEnv = "GCP_COLLECTOR_WALK_PROGRAM_MODE"

// programProject is the project the canned enumeration answers for.
const programProject = "proj-a-123456"

// cannedInstanceID is the one resource the canned enumeration returns.
const cannedInstanceID = "https://www.googleapis.com/compute/v1/projects/p/zones/z/instances/vm"

// runAsProgram runs collectorclient.Main over this module's collector, its one
// enumeration returning one compute instance, and answers the exit status.
func runAsProgram() int {
	collector := walk.Collector{
		Enumerations: func(context.Context, string) ([]collect.Subcollector, func(), error) {
			return []collect.Subcollector{{
				Name: "canned",
				Run: func(context.Context, string) (gcpgraph.Result, error) {
					return gcpgraph.Result{Resources: []gcpgraph.Resource{{
						ID:           cannedInstanceID,
						Name:         "vm",
						ResourceType: gcpgraph.ResourceTypeInstance,
					}}}, nil
				},
			}}, func() {}, nil
		},
	}
	return collectorclient.Main(collectorclient.Spec{Name: "gcp", Summary: "GCP resource inventory"}, collector)
}

// TestTheProgramSendsItsWalkToTheService runs the collector program against a
// collector service: it exits 0, and the one finished, complete collection of
// gcp/<project> holds the canned instance.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	svc := collectortest.NewService(t)
	params, err := json.Marshal(map[string]string{"project": programProject})
	if err != nil {
		t.Fatal(err)
	}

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
	cmd := exec.Command(self, "--graph-name", programProject, "--params", string(params))
	cmd.Env = []string{
		programModeEnv + "=1",
		"KNOWLEDGE_CLIENT_URL=" + svc.URL,
		"KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token,
		"PATH=" + os.Getenv("PATH"),
	}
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
	if len(cols) != 1 || !cols[0].Finished || !cols[0].Complete || cols[0].GraphType != "gcp" || cols[0].GraphName != programProject {
		t.Fatalf("collections = %+v, want one finished complete collection of gcp/%s; stderr: %s", cols, programProject, errOut)
	}
	if len(cols[0].Nodes) != 1 {
		t.Fatalf("the collection holds %d nodes, want the 1 the canned enumeration returned", len(cols[0].Nodes))
	}
	if n := cols[0].Nodes[0]; n.GetId() != cannedInstanceID || n.GetType() != gcpgraph.ResourceTypeInstance {
		t.Errorf("the collection's node is %s of type %s, want %s of type %s",
			n.GetId(), n.GetType(), cannedInstanceID, gcpgraph.ResourceTypeInstance)
	}
}
