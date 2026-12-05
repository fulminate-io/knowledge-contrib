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
// module's own main() with its shipped collector, or the program over the
// shipped collector reading recorded pages.

// The switch variable and its modes.
const (
	programModeEnv = "KN_CLOUDWATCH_PROGRAM_MODE"
	// modeMain runs the module's own main().
	modeMain = "main"
	// modeRoundTrip runs the program over the SHIPPED collector with its
	// CloudWatch client serving recorded pages.
	modeRoundTrip = "roundtrip"
	// modeCorrelate runs the program over the SHIPPED collector against pages
	// carrying error bursts in TWO services, which is what a correlation needs.
	modeCorrelate = "correlate"
)

// TestMain installs the goroutine-leak gate with an EMPTY allowlist, or runs
// the program when the switch variable names a mode.
func TestMain(m *testing.M) {
	spec := collectorclient.Spec{Name: "cloudwatch", Summary: "CloudWatch log graphs"}
	switch os.Getenv(programModeEnv) {
	case modeMain:
		main()
	case modeRoundTrip:
		os.Exit(collectorclient.Main(spec, roundTripCollector()))
	case modeCorrelate:
		os.Exit(collectorclient.Main(spec, recordedCollector(correlationEvents())))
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
