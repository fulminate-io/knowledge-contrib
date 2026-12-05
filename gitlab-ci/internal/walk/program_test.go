// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"

	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/walk"
)

// program_test.go — THE COLLECTOR RUN AS THE PROGRAM A PERSON RUNS, against a
// collector service. The program is this test binary, re-executed with
// programModeEnv set, its walk reading this package's recorded provider.

// programModeEnv switches this test binary into the collector program;
// definitionEnv, when set, carries hex-encoded the .gitlab-ci.yml every
// project's file read answers in it.
const (
	programModeEnv = "GITLAB_CI_COLLECTOR_WALK_PROGRAM_MODE"
	definitionEnv  = "GITLAB_CI_COLLECTOR_WALK_DEFINITION_HEX"
)

// runAsProgram runs the collector program over the recorded provider and
// answers its exit status.
func runAsProgram() int {
	build := (&recordingAPI{}).build
	if raw, ok := os.LookupEnv(definitionEnv); ok {
		definition, err := hex.DecodeString(raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s is not hex: %v\n", definitionEnv, err)
			return 2
		}
		build = withDefinition(build, definition)
	}
	return collectorclient.Main(collectorclient.Spec{Name: "gitlab-ci", Summary: "GitLab CI pipelines"},
		walk.Collector{API: build})
}

// definitionFile answers every file read with one .gitlab-ci.yml.
type definitionFile struct{ content []byte }

func (d definitionFile) GetFile(context.Context, any, string, *gl.GetFileOptions) (*gl.File, *gl.Response, error) {
	return &gl.File{Content: base64.StdEncoding.EncodeToString(d.content)}, &gl.Response{}, nil
}

// withDefinition is build with its file reads answering definition.
func withDefinition(build walk.APIBuilder, definition []byte) walk.APIBuilder {
	return func(ctx context.Context) (collect.API, func(), error) {
		api, release, err := build(ctx)
		api.Files = definitionFile{content: definition}
		return api, release, err
	}
}

// programRun is one run of the program: its exit status and its output.
type programRun struct {
	code           int
	stdout, stderr string
}

// runProgram runs the program with args and exactly env plus PATH, its output
// captured to files.
func runProgram(t *testing.T, env []string, args ...string) programRun {
	t.Helper()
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
	cmd.Env = append([]string{programModeEnv + "=1", "PATH=" + os.Getenv("PATH")}, env...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = stdout, stderr
	runErr := cmd.Run()
	_ = stdout.Close()
	_ = stderr.Close()
	out, _ := os.ReadFile(stdoutPath)
	errOut, _ := os.ReadFile(stderrPath)
	code := 0
	if runErr != nil {
		var exit *exec.ExitError
		if !errors.As(runErr, &exit) {
			t.Fatalf("running the program: %v", runErr)
		}
		code = exit.ExitCode()
	}
	return programRun{code: code, stdout: string(out), stderr: string(errOut)}
}

// TestTheProgramSendsItsWalkToTheService runs the collector program against a
// collector service: it exits 0, and the one finished, complete collection of
// gitlab-ci/acme holds every node and edge the same walk returns in process.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	svc := collectortest.NewService(t)
	got := runProgram(t, []string{"KNOWLEDGE_CLIENT_URL=" + svc.URL, "KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token},
		"--graph-name", fixtureGroup, "--params", `{"max_pipeline_runs": 5}`)
	if got.code != 0 {
		t.Fatalf("the program exited %d\nstdout: %s\nstderr: %s", got.code, got.stdout, got.stderr)
	}

	want, err := walk.Collector{API: (&recordingAPI{}).build}.Walk(
		context.Background(), fixtureGroup, walk.Params{MaxPipelineRuns: new(5)}, collectorclient.ForeignContext{})
	if err != nil {
		t.Fatalf("the in-process walk of the same fixture: %v", err)
	}
	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || !cols[0].Complete || cols[0].GraphType != "gitlab-ci" || cols[0].GraphName != fixtureGroup {
		t.Fatalf("collections = %+v, want one finished complete collection of gitlab-ci/%s; stderr: %s", cols, fixtureGroup, got.stderr)
	}

	var sentNodes, wantNodes, sentEdges, wantEdges []string
	for _, n := range cols[0].Nodes {
		sentNodes = append(sentNodes, n.GetId())
	}
	for _, n := range want.Nodes {
		wantNodes = append(wantNodes, n.ID)
	}
	for _, e := range cols[0].Edges {
		sentEdges = append(sentEdges, e.GetFromId()+" "+e.GetType()+" "+e.GetToId())
	}
	for _, e := range want.Edges {
		wantEdges = append(wantEdges, e.FromID+" "+e.Type+" "+e.ToID)
	}
	if len(wantNodes) == 0 || len(wantEdges) == 0 {
		t.Fatalf("the in-process walk returned %d nodes and %d edges; the comparison below would pass over nothing", len(wantNodes), len(wantEdges))
	}
	if !slices.Equal(sentNodes, wantNodes) {
		t.Errorf("the collection holds nodes %v, want the walk's %v", sentNodes, wantNodes)
	}
	if !slices.Equal(sentEdges, wantEdges) {
		t.Errorf("the collection holds edges %v, want the walk's %v", sentEdges, wantEdges)
	}
}

// TestAGroupWhoseDefinitionIsNotUTF8IsStillCollected runs the program with
// every project's .gitlab-ci.yml holding the Latin-1 byte 0xe9: it exits 0,
// the collection is finished and incomplete naming the definition that did not
// parse, and a pipeline node carries the definition with that byte written as
// the text \xe9.
func TestAGroupWhoseDefinitionIsNotUTF8IsStillCollected(t *testing.T) {
	svc := collectortest.NewService(t)
	definition := "# caf\xe9\nbuild:\n  stage: build\n  script: [make]\n"
	got := runProgram(t, []string{
		"KNOWLEDGE_CLIENT_URL=" + svc.URL,
		"KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token,
		definitionEnv + "=" + hex.EncodeToString([]byte(definition)),
	}, "--graph-name", fixtureGroup)
	if got.code != 0 {
		t.Fatalf("the program exited %d, want 0\nstdout: %s\nstderr: %s", got.code, got.stdout, got.stderr)
	}
	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || cols[0].Complete {
		t.Fatalf("collections = %+v, want one finished incomplete collection; stderr: %s", cols, got.stderr)
	}
	if !strings.Contains(cols[0].IncompleteReason, ".gitlab-ci.yml") || !strings.Contains(cols[0].IncompleteReason, "did not parse") {
		t.Errorf("the incomplete reason does not name the definition that did not parse: %s", cols[0].IncompleteReason)
	}
	escaped := 0
	for _, n := range cols[0].Nodes {
		if strings.Contains(n.GetContent(), `# caf\xe9`) {
			escaped++
		}
	}
	if escaped == 0 {
		t.Errorf("no node carries the definition with 0xe9 written as the text \\xe9; %d nodes were sent", len(cols[0].Nodes))
	}
}
