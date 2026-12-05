// SPDX-License-Identifier: Apache-2.0

package azure

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// programRun is one run of the collector program.
type programRun struct {
	code           int
	stdout, stderr string
}

// runProgram runs this test binary as the collector program in mode against
// svc, with args and the extra environment, its output captured to files.
func runProgram(t *testing.T, svc *collectortest.Service, mode string, env []string, args ...string) programRun {
	t.Helper()
	ctx, cancel := childContext(t)
	defer cancel()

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
	cmd := exec.CommandContext(ctx, testBinary(t), args...)
	stackChild(cmd)
	cmd.Env = []string{
		childModeEnv + "=" + mode,
		"KNOWLEDGE_CLIENT_URL=" + svc.URL,
		"KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token,
		"PATH=" + os.Getenv("PATH"),
	}
	cmd.Env = append(cmd.Env, env...)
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
			t.Fatalf("running the program: %v\nstderr: %s", runErr, errOut)
		}
		code = exit.ExitCode()
	}
	return programRun{code: code, stdout: string(out), stderr: string(errOut)}
}

// TestTheProgramSendsItsWalkToTheService runs the collector program against a
// collector service: it exits 0, and the one finished, complete collection of
// azure/sub-1 holds the walk's node, with its type and Azure resource type, and
// its edge.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	svc := collectortest.NewService(t)
	got := runProgram(t, svc, childModeProgram, nil, "--graph-name", "sub-1")
	if got.code != 0 {
		t.Fatalf("the program exited %d\nstdout: %s\nstderr: %s", got.code, got.stdout, got.stderr)
	}

	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || !cols[0].Complete || cols[0].GraphType != "azure" || cols[0].GraphName != "sub-1" {
		t.Fatalf("collections = %+v, want one finished complete collection of azure/sub-1; stderr: %s", cols, got.stderr)
	}
	nodes, edges := cols[0].Nodes, cols[0].Edges
	if len(nodes) != 1 || nodes[0].GetId() != vmID {
		t.Fatalf("the walk's node did not reach the service: %v", nodes)
	}
	if nodes[0].GetType() != nodeTypeCloudResource {
		t.Errorf("the node reached the service with type %q", nodes[0].GetType())
	}
	if nodes[0].GetMetadata()[metaResourceType] != rtVM {
		t.Errorf("the Azure resource type did not reach the service as metadata: %v", nodes[0].GetMetadata())
	}
	if len(edges) != 1 || edges[0].GetType() != edgeUsesSubnet || edges[0].GetFromId() != vmID || edges[0].GetToId() != subnetID {
		t.Errorf("the walk's edge did not reach the service: %v", edges)
	}
}

// TestTheProgramDeliversARefusedGraphReadAsAnIncompleteCollection runs the
// program with the Entra groups subcollector against a Microsoft Graph that
// refuses with 403, the body's text holding bytes that are not valid UTF-8 in
// the reason the walk builds: a character the 200-byte quotation bound splits,
// and a byte that is not UTF-8. Each run exits 0 and the collection is finished
// as incomplete, its reason naming the refusal and carried as valid UTF-8, with
// each byte that is not UTF-8 written as \xNN.
func TestTheProgramDeliversARefusedGraphReadAsAnIncompleteCollection(t *testing.T) {
	const prefix = `{"error":{"code":"Authorization_RequestDenied","message":"`
	for _, tc := range []struct {
		name, body, want string
	}{
		{
			name: "a character the quotation bound splits",
			body: prefix + strings.Repeat("x", 199-len(prefix)) + "é refusé" + `"}}`,
			want: prefix + strings.Repeat("x", 199-len(prefix)) + `\xc3...`,
		},
		{
			name: "a byte that is not UTF-8",
			body: prefix + "Accès refusé pour caf\xe9" + `"}}`,
			want: prefix + `Accès refusé pour caf\xe9"}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(graph.Close)
			svc := collectortest.NewService(t)

			got := runProgram(t, svc, childModeProgramGraph, []string{graphURLEnv + "=" + graph.URL}, "--graph-name", "sub-1")
			if got.code != 0 {
				t.Fatalf("the program exited %d\nstdout: %s\nstderr: %s", got.code, got.stdout, got.stderr)
			}
			cols := svc.Collections()
			if len(cols) != 1 || !cols[0].Finished || cols[0].Complete {
				t.Fatalf("collections = %+v, want one finished incomplete collection; stderr: %s", cols, got.stderr)
			}
			reason := cols[0].IncompleteReason
			if !utf8.ValidString(reason) {
				t.Errorf("the incomplete reason is not valid UTF-8: %q", reason)
			}
			if !strings.Contains(reason, "the Microsoft Graph call returned 403: "+tc.want) {
				t.Errorf("the incomplete reason does not quote the refusal as %q: %q", tc.want, reason)
			}
		})
	}
}
