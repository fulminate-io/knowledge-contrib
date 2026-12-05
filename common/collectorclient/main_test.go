// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// programChildEnv switches this test binary into the stub collector program:
// Main over the process's own arguments and environment, walking boardResult.
const programChildEnv = "COLLECTORCLIENT_TEST_PROGRAM_CHILD"

func TestMain(m *testing.M) {
	if os.Getenv(programChildEnv) == "1" {
		os.Exit(Main(stubSpec, returning(boardResult())))
	}
	collectortest.VerifyNoGoroutineLeaks(m)
}

// runProgram runs the stub collector program as a child process with args and
// exactly the environment env, its output captured to files, and answers its
// exit status and output.
func runProgram(t *testing.T, env []string, args ...string) outcome {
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
	cmd.Env = append([]string{programChildEnv + "=1"}, env...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = stdout, stderr
	runErr := cmd.Run()
	_ = stdout.Close()
	_ = stderr.Close()
	code := 0
	if runErr != nil {
		var exit *exec.ExitError
		if !errors.As(runErr, &exit) {
			t.Fatalf("running the program: %v", runErr)
		}
		code = exit.ExitCode()
	}
	out, _ := os.ReadFile(stdoutPath)
	errOut, _ := os.ReadFile(stderrPath)
	return outcome{code: code, stdout: string(out), stderr: string(errOut)}
}

// stampVersion sets the package's version stamp to a value no build carries
// for the rest of t, and answers it.
func stampVersion(t *testing.T) string {
	t.Helper()
	old := version
	version = "v0.0.0-collectorclient-test-stamp"
	t.Cleanup(func() { version = old })
	return version
}

// stubParams is the stub collector's params type.
type stubParams struct {
	Note string `json:"note,omitempty"`
}

// stubCollector answers decl and runs walk.
type stubCollector struct {
	decl Declaration
	walk func(ctx context.Context, id string, p stubParams, f ForeignContext) (Result, error)
}

func (s stubCollector) Describe() Declaration { return s.decl }

func (s stubCollector) Walk(ctx context.Context, id string, p stubParams, f ForeignContext) (Result, error) {
	return s.walk(ctx, id, p, f)
}

// stubDeclaration declares the node type issue and the edge type blocks.
func stubDeclaration() Declaration {
	return Declaration{
		Behavior:  BehaviorDeclaration{Embeddable: new(false), Syncable: new(true)},
		NodeTypes: []string{"issue"},
		EdgeTypes: []string{"blocks"},
	}
}

// returning is a stub collector whose walk returns r.
func returning(r Result) stubCollector {
	return stubCollector{decl: stubDeclaration(), walk: func(context.Context, string, stubParams, ForeignContext) (Result, error) {
		return r, nil
	}}
}

// boardResult is two issues, one blocking the other, from a complete walk.
func boardResult() Result {
	return Result{
		Nodes:    []Node{{ID: "a", Type: "issue", SymbolName: "A"}, {ID: "b", Type: "issue", SymbolName: "B"}},
		Edges:    []Edge{{FromID: "a", ToID: "b", Type: "blocks"}},
		Complete: Complete(),
	}
}

// outcome is one run's exit status and output.
type outcome struct {
	code           int
	stdout, stderr string
}

// stubSpec names the stub collector.
var stubSpec = Spec{Name: "stub", Summary: "a stub"}

// runWith runs c under ctx with args and the environment env.
func runWith(ctx context.Context, c Collector[stubParams], env map[string]string, args ...string) outcome {
	var stdout, stderr bytes.Buffer
	lookup := func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}
	code := run(ctx, func() {}, args, lookup, &stdout, &stderr, stubSpec, c)
	return outcome{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// serviceEnv names svc's address and token.
func serviceEnv(svc *collectortest.Service) map[string]string {
	return map[string]string{envClientURL: svc.URL, envToken: svc.Token}
}

// finished is the number of svc's collections that were finished.
func finished(svc *collectortest.Service) int {
	n := 0
	for _, c := range svc.Collections() {
		if c.Finished {
			n++
		}
	}
	return n
}
