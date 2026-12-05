// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	gogithub "github.com/google/go-github/v68/github"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"

	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/walk"
)

// programModeEnv switches this test binary into the collector program, its walk
// reading the recorded organization of fixture_test.go. Its value is the
// program mode.
const programModeEnv = "GITHUB_ACTIONS_COLLECTOR_WALK_PROGRAM_MODE"

// The program modes: the recorded organization as it is, and the same
// organization with splitSummaryDeployments as its deployments.
const (
	plainMode        = "plain"
	splitSummaryMode = "split-summary"
)

// splitDeploymentID is the id of the one deployment splitSummaryDeployments
// answers.
const splitDeploymentID = "github:acme/Deployment/acme/api/7"

// splitSummaryDeployments is one deployment of environment production whose
// ref puts the first byte of "é" at byte 499 of its summary, so the summary's
// cut at 500 bytes ends in half a character.
func splitSummaryDeployments() []*gogithub.Deployment {
	ref := strings.Repeat("a", 435) + "é" + "-tail"
	return []*gogithub.Deployment{{ID: new(int64(7)), Environment: new("production"), Ref: new(ref)}}
}

// runAsProgram runs collectorclient.Main over this module's collector, reading
// the recorded organization the mode names, and answers the exit status.
func runAsProgram(mode string) int {
	api := &recordingAPI{}
	if mode == splitSummaryMode {
		api.deployments = splitSummaryDeployments()
	}
	collector := walk.Collector{API: api.build}
	return collectorclient.Main(collectorclient.Spec{Name: "github-actions", Summary: "GitHub Actions runs"}, collector)
}

// runProgram runs this test binary as the collector program in mode against a
// new collector service with args, its output captured to files, and answers
// the service, its stderr and the run's error.
func runProgram(t *testing.T, mode string, args ...string) (*collectortest.Service, []byte, error) {
	t.Helper()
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
	cmd := exec.Command(self, args...)
	cmd.Env = []string{
		programModeEnv + "=" + mode,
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
		t.Logf("the program's stdout: %s", out)
	}
	return svc, errOut, runErr
}

// TestTheProgramSendsItsWalkToTheService runs the collector program against a
// collector service: it exits 0, and the one finished, complete collection of
// github-actions/acme holds every node and edge a walk of the same organization
// with the same params returns.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	svc, errOut, runErr := runProgram(t, plainMode, "--graph-name", "acme", "--params", `{"max_runs": 5}`)
	if runErr != nil {
		t.Fatalf("the program failed: %v\nstderr: %s", runErr, errOut)
	}

	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || !cols[0].Complete || cols[0].GraphType != "github-actions" || cols[0].GraphName != "acme" {
		t.Fatalf("collections = %+v, want one finished complete collection of github-actions/acme; stderr: %s", cols, errOut)
	}
	want := mustWalk(t, &recordingAPI{}, walk.Params{MaxRuns: new(5)})
	if len(want.Nodes) == 0 {
		t.Fatal("a walk of the recorded organization returned no nodes; the counts below would compare nothing")
	}
	if len(cols[0].Nodes) != len(want.Nodes) || len(cols[0].Edges) != len(want.Edges) {
		t.Errorf("the collection holds %d nodes and %d edges, and the walk returned %d and %d",
			len(cols[0].Nodes), len(cols[0].Edges), len(want.Nodes), len(want.Edges))
	}
}

// TestASummaryCutInsideACharacterIsAccepted runs the program over a deployment
// whose summary's 500-byte cut splits "é": the program exits 0, the collection
// is finished, and the deployment's summary arrives as valid UTF-8 ending in
// the cut byte written as \xc3.
func TestASummaryCutInsideACharacterIsAccepted(t *testing.T) {
	// The known positive: the walk itself returns the split summary, so the
	// fixture reaches the cut it is about.
	direct := mustWalk(t, &recordingAPI{deployments: splitSummaryDeployments()}, walk.Params{})
	var walked string
	for _, n := range direct.Nodes {
		if n.ID == splitDeploymentID {
			walked = n.Summary
		}
	}
	if walked == "" || utf8.ValidString(walked) {
		t.Fatalf("the walk's summary of %s is %q; the fixture no longer cuts inside a character", splitDeploymentID, walked)
	}

	svc, errOut, runErr := runProgram(t, splitSummaryMode, "--graph-name", "acme")
	if runErr != nil {
		t.Fatalf("the program failed: %v\nstderr: %s", runErr, errOut)
	}
	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished {
		t.Fatalf("collections = %+v, want one finished collection; stderr: %s", cols, errOut)
	}
	var sent string
	for _, n := range cols[0].Nodes {
		if n.GetId() == splitDeploymentID {
			sent = n.GetSummary()
		}
	}
	if !utf8.ValidString(sent) || !strings.HasSuffix(sent, `\xc3`) {
		t.Errorf("the collection's summary of %s is %q, want valid UTF-8 ending in the cut byte as \\xc3", splitDeploymentID, sent)
	}
}
