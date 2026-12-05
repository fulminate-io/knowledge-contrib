// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// main_test.go — the goroutine-leak gate, and the switch that turns this test
// binary into the collector program.
//
// THE PROGRAM UNDER TEST IS THIS BINARY, RE-EXECED. TestMain checks one switch
// variable and, when it is set, runs the program instead of the tests: the
// module's own main() with its shipped collector, or the program over a
// collector whose read returns the recorded entries, so it reads no cloud and
// needs no credential.

// The switch variable and its modes.
const (
	programModeEnv = "KN_STACKDRIVER_PROGRAM_MODE"
	// modeMain runs the module's own main().
	modeMain = "main"
	// modeRecorded runs the program over a walk of the recorded entries.
	modeRecorded = "recorded"
)

// TestMain runs this package's tests under an EMPTY goleak allowlist, or runs
// the program when the switch variable names a mode.
func TestMain(m *testing.M) {
	switch os.Getenv(programModeEnv) {
	case modeMain:
		main()
	case modeRecorded:
		c := &Collector{config: defaultPipelineConfig(), read: readerReturning(drainResult{Entries: recordedEntries()})}
		os.Exit(collectorclient.Main(collectorclient.Spec{Name: "stackdriver", Summary: "Cloud Logging log graphs"}, c))
	default:
		collectortest.VerifyNoGoroutineLeaks(m)
	}
}

// programRun is one run of the program: its exit status and its output.
type programRun struct {
	code           int
	stdout, stderr string
}

// runProgram runs this test binary as the program with args and exactly env
// as its environment, from a scratch directory, its output captured to files.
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
	cmd := exec.CommandContext(t.Context(), self, args...)
	cmd.Env = env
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

// serviceEnv is the environment of a program run in mode against svc.
func serviceEnv(mode string, svc *collectortest.Service) []string {
	return []string{
		programModeEnv + "=" + mode,
		"PATH=" + os.Getenv("PATH"),
		"KNOWLEDGE_CLIENT_URL=" + svc.URL,
		"KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token,
	}
}
