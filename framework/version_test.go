// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// version_test.go — the argv switch, exercised on a REAL CHILD PROCESS.
//
// Every case here re-execs this test binary in fixture mode, the way dialStdio
// does, because the thing under test is what a collector binary does with the
// argv a daemon or an operator hands it. An in-process call to printVersion
// would assert the formatter and nothing about the entry point.

// runFixtureBinary re-execs this test binary in fixture mode with args and
// returns its stdout, its stderr and its exit error. Stdin is closed, so a child
// that reaches the stdio server reads EOF and exits instead of blocking.
func runFixtureBinary(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("resolving the test binary: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), self, args...)
	cmd.Env = append(os.Environ(), fixtureModeEnv+"="+string(fixtureConforming), fixtureToolEnv+"=")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	return stdout.String(), stderr.String(), runErr
}

// TestFirstArgvAnswersTheInstaller re-execs the fixture with each first-position
// argv switch and compares the lines it wrote to stdout with the answer the
// installer reads, exiting 0. The no-switch row is the protocol-stream control:
// stdout is the JSON-RPC framing, so a run with no switch writes nothing at all.
//
// The --version row wants the whole banner. The install script extracts the
// version as the first line's last field, so a banner of one bare token would
// let any extraction pass; an unstamped build reports the dev default.
func TestFirstArgvAnswersTheInstaller(t *testing.T) {
	for _, tc := range []struct {
		argv []string
		want []string // nil: stdout must be empty
	}{
		{argv: []string{describeToolArg}, want: []string{DefaultToolName}},
		{argv: []string{describeEnvTableArg}, want: []string{"path HOME", "selector FIXTURE_REGION", "secret FIXTURE_TOKEN"}},
		{argv: []string{"--describe-summary"}, want: []string{"Fixture graphs"}},
		{argv: []string{describeEnvSensitiveArg}, want: fixtureDeclaration().EmptySensitiveNames()},
		{argv: []string{"--version"}, want: []string{"knowledge-collector " + DefaultToolName + " dev"}},
		{argv: nil, want: nil},
	} {
		t.Run(fmt.Sprintf("%q", tc.argv), func(t *testing.T) {
			stdout, stderr, err := runFixtureBinary(t, tc.argv...)
			if err != nil {
				t.Fatalf("%q exited %v (stderr: %s)", tc.argv, err, stderr)
			}
			if tc.want == nil {
				if stdout != "" {
					t.Fatalf("a run with no argv switch wrote %q to stdout; stdout is the protocol stream", stdout)
				}
				return
			}
			if got := strings.Split(strings.TrimSpace(stdout), "\n"); !cmp.Equal(got, tc.want) {
				t.Errorf("%q printed %q, want %q", tc.argv, got, tc.want)
			}
		})
	}
}

// TestArgvSwitchesOutsideTheFirstPositionDoNotEatEntryArgs guards the property
// the config contract depends on: a collector entry may carry args, the daemon
// passes them through, and every argv switch in a non-first position is an
// ordinary argument. Each argv list must still reach a collector serving the
// collect tool, selected BY NAME so the row keeps holding when the contract
// gains a tool.
func TestArgvSwitchesOutsideTheFirstPositionDoNotEatEntryArgs(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("resolving the test binary: %v", err)
	}
	for _, args := range [][]string{
		{"--region", "us-east-1"},
		{"--region", "--version"},
		{"--region", describeEnvTableArg},
		{"--region", describeToolArg},
		{"--region", describeEnvSensitiveArg},
		{"--region", describeSummaryArg},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			cmd := exec.Command(self, args...)
			cmd.Env = append(os.Environ(), fixtureModeEnv+"="+string(fixtureConforming), fixtureToolEnv+"=")
			cmd.Stderr = os.Stderr

			client := mcp.NewClient(&mcp.Implementation{Name: "framework-suite", Version: "v1"}, nil)
			session, err := client.Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
			if err != nil {
				t.Fatalf("a collector spawned with args %v must still serve: %v", args, err)
			}
			tools, err := session.ListTools(t.Context(), nil)
			if err != nil {
				t.Fatalf("listing tools over a collector spawned with args %v: %v", args, err)
			}
			served := make([]string, 0, len(tools.Tools))
			for _, tool := range tools.Tools {
				served = append(served, tool.Name)
			}
			if !slices.Contains(served, DefaultToolName) {
				t.Fatalf("args %v: the collector serves %v, which does not include the collect tool %q",
					args, served, DefaultToolName)
			}
			if err := session.Close(); err != nil {
				t.Fatalf("closing the session: %v", err)
			}
		})
	}
}
