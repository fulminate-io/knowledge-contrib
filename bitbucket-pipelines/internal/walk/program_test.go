// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/bbclient"
	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/walk"
)

// program_test.go — THE COLLECTOR RUN AS THE PROGRAM A PERSON RUNS, against a
// collector service. The program is this test binary, re-executed with
// programModeEnv set, its walk reading the recorded provider at the URL in
// fixtureURLEnv.

// programModeEnv switches this test binary into the collector program;
// fixtureURLEnv carries the recorded provider's base URL to it.
const (
	programModeEnv = "BITBUCKET_PIPELINES_COLLECTOR_WALK_PROGRAM_MODE"
	fixtureURLEnv  = "BITBUCKET_PIPELINES_COLLECTOR_WALK_FIXTURE_URL"
)

// runAsProgram runs the collector program over the recorded provider and
// answers its exit status.
func runAsProgram() int {
	base := os.Getenv(fixtureURLEnv)
	collector := walk.Collector{Client: func(username, appPassword string) *bbclient.Client {
		return bbclient.NewAt(base, http.DefaultClient, username, appPassword, bbclient.ParseRetryAfter)
	}}
	return collectorclient.Main(collectorclient.Spec{Name: "bitbucket-pipelines", Summary: "Bitbucket Pipelines runs"}, collector)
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

// serviceEnv is the two variables that point the program at svc.
func serviceEnv(svc *collectortest.Service) []string {
	return []string{"KNOWLEDGE_CLIENT_URL=" + svc.URL, "KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token}
}

// TestTheProgramSendsItsWalkToTheService runs the collector program against a
// collector service: it exits 0, and the one finished, complete collection of
// bitbucket-pipelines/acme holds every node and edge the same walk returns in
// process.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	f := newFixture(t)
	svc := collectortest.NewService(t)
	got := runProgram(t, append(serviceEnv(svc), fixtureURLEnv+"="+f.server.URL,
		"BITBUCKET_USERNAME=fixture-user", "BITBUCKET_APP_PASSWORD=fixture-app-password"),
		"--graph-name", "acme", "--params", `{"max_concurrency": 3}`)
	if got.code != 0 {
		t.Fatalf("the program exited %d\nstdout: %s\nstderr: %s", got.code, got.stdout, got.stderr)
	}

	withCredentials(t)
	want, err := f.collector().Walk(context.Background(), "acme", walk.Params{MaxConcurrency: new(3)}, collectorclient.ForeignContext{})
	if err != nil {
		t.Fatalf("the in-process walk of the same fixture: %v", err)
	}
	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || !cols[0].Complete || cols[0].GraphType != "bitbucket-pipelines" || cols[0].GraphName != "acme" {
		t.Fatalf("collections = %+v, want one finished complete collection of bitbucket-pipelines/acme; stderr: %s", cols, got.stderr)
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

// TestAWalkRefusalExitsOneNamingItsCause runs the program on the walk's two
// refusals: a malformed workspace, and no credential in the program's
// environment. Each exits 1 with the refusal's text on stderr, and no
// collection is finished.
func TestAWalkRefusalExitsOneNamingItsCause(t *testing.T) {
	f := newFixture(t)
	credentials := []string{"BITBUCKET_USERNAME=fixture-user", "BITBUCKET_APP_PASSWORD=fixture-app-password"}
	for _, arm := range []struct {
		name  string
		env   []string
		id    string
		names []string
	}{
		{name: "a malformed workspace", env: credentials, id: "acme/api", names: []string{"acme/api"}},
		{name: "a collect with no credential", id: "acme", names: []string{"BITBUCKET_USERNAME", "BITBUCKET_APP_PASSWORD"}},
	} {
		t.Run(arm.name, func(t *testing.T) {
			svc := collectortest.NewService(t)
			got := runProgram(t, append(serviceEnv(svc), append(arm.env, fixtureURLEnv+"="+f.server.URL)...),
				"--graph-name", arm.id)
			if got.code != 1 {
				t.Fatalf("the program exited %d, want 1\nstdout: %s\nstderr: %s", got.code, got.stdout, got.stderr)
			}
			for _, want := range arm.names {
				if !strings.Contains(got.stderr, want) {
					t.Errorf("stderr does not name %q: %s", want, got.stderr)
				}
			}
			for _, col := range svc.Collections() {
				if col.Finished {
					t.Errorf("a refused walk finished a collection: %+v", col)
				}
			}
		})
	}
}

// TestAnErrorBodyCutInsideACharacterIsStillCollected runs the program with the
// workspace runners listing answering 500 and a body that is not JSON, whose
// 4096-byte cut falls between the two bytes of an é: it exits 0, the
// collection is finished and incomplete, and its reason is valid UTF-8 holding
// the cut byte 0xc3 as the text \xc3.
func TestAnErrorBodyCutInsideACharacterIsStillCollected(t *testing.T) {
	const runners = "workspaces/acme/pipelines-config/runners"
	body := strings.Repeat("a", 4095) + "é</html>"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == runners {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, body)
			return
		}
		recordedBody, ok := recorded[path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error":{"message":"Resource not found"}}`)
			return
		}
		fmt.Fprint(w, recordedBody)
	}))
	t.Cleanup(server.Close)
	svc := collectortest.NewService(t)
	got := runProgram(t, []string{
		"KNOWLEDGE_CLIENT_URL=" + svc.URL,
		"KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token,
		fixtureURLEnv + "=" + server.URL,
		"BITBUCKET_USERNAME=fixture-user",
		"BITBUCKET_APP_PASSWORD=fixture-app-password",
	}, "--graph-name", "acme")
	if got.code != 0 {
		t.Fatalf("the program exited %d, want 0\nstdout: %s\nstderr: %s", got.code, got.stdout, got.stderr)
	}
	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || cols[0].Complete || len(cols[0].Nodes) == 0 {
		t.Fatalf("collections = %+v, want one finished incomplete collection holding nodes; stderr: %s", cols, got.stderr)
	}
	reason := cols[0].IncompleteReason
	if !utf8.ValidString(reason) || !strings.Contains(reason, `a\xc3`) {
		t.Errorf("the incomplete reason is not valid UTF-8 holding the cut byte as the text \\xc3: %q", reason)
	}
}
