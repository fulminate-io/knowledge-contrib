// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"io"
	"os/exec"
	"strings"
	"testing"
)

// serve_error_test.go — WHAT THE BINARY DOES WHEN SERVING FAILS.
//
// THE ARM IS SMALL AND NOTHING ELSE REACHES IT. main writes the error to STDERR
// and exits NON-ZERO; the stdio suite re-execs this test binary and calls the
// framework itself, so it never runs main, and the version pin exercises the
// path that returns before serving. So a main that swallowed the error, or wrote
// it to stdout, or exited zero, would pass every other test in this module.
//
// WHY EACH HALF MATTERS TO AN OPERATOR. The spawning daemon reads the child's
// exit status and its stderr. A collector that failed silently with status ZERO
// is recorded as a successful collect that found nothing — which is the same
// shape as an empty workspace, and it is the reading this module spends its
// completeness assertion to prevent everywhere else. A message on STDOUT is
// worse than none: stdout is the protocol stream, so it corrupts the framing
// instead of explaining anything.

// TestTheServeExitStatusAndStderrFollowTheOutcome runs one build of the binary
// over two stdins.
//
// THE PLANTED FAILURE IS A MALFORMED FRAME. The transport reads newline-
// delimited JSON-RPC from stdin; a line that is not JSON makes the framework's
// serve return an error, which is the one input that reaches this arm without a
// test hook in the shipped binary. A CLOSED STDIN is the same-run known positive:
// the transport reaches EOF at once and the serve returns cleanly, which is what
// an operator's daemon does when it stops the child. Without it the failure row
// is satisfied by a binary that fails on every input.
func TestTheServeExitStatusAndStderrFollowTheOutcome(t *testing.T) {
	binary := buildCollector(t, "")

	for _, row := range []struct {
		name  string
		stdin io.Reader
		fails bool
	}{
		{name: "malformed_frame", stdin: strings.NewReader("this is not a json-rpc frame\n"), fails: true},
		{name: "stdin_closed", stdin: nil, fails: false},
	} {
		t.Run(row.name, func(t *testing.T) {
			ctx, cancel := childContext(t)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary)
			stackChild(cmd)
			cmd.Stdin = row.stdin
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()

			if ctx.Err() != nil {
				t.Fatalf("the binary was still running %s before go test's deadline and was sent "+
					"SIGQUIT; its stderr:\n%s", childDeadlineMargin, stderr.String())
			}
			if !row.fails {
				if err != nil {
					t.Fatalf("a clean serve exited non-zero: %v (stderr: %s)", err, stderr.String())
				}
				if stderr.Len() != 0 {
					t.Errorf("a clean serve wrote to stderr: %q", stderr.String())
				}
				return
			}
			if err == nil {
				t.Fatal("a serve failure exited ZERO. The spawning daemon reads the status, so a " +
					"collector that failed silently is recorded as a successful collect that found " +
					"nothing — indistinguishable from an empty workspace")
			}
			if stderr.Len() == 0 {
				t.Fatal("a serve failure wrote nothing to stderr; the daemon reads it and an operator " +
					"is left with a non-zero status and no reason")
			}
			// THE MESSAGE NAMES THIS COLLECTOR, because an operator's daemon spawns
			// several and the status alone says which one only by luck.
			if !strings.Contains(stderr.String(), "bitbucket-pipelines collector") {
				t.Errorf("the failure does not name this collector: %q", stderr.String())
			}
			// AND IT IS NOT ON STDOUT, which is the protocol stream.
			if strings.Contains(stdout.String(), "bitbucket-pipelines collector") {
				t.Errorf("the failure was written to stdout, which is the protocol stream: %q",
					stdout.String())
			}
		})
	}
}
