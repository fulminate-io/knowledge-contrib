// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/installentry"
)

// version_test.go — THE VERSION BANNER THIS BINARY REPORTS, observed by building
// it and running it.
//
// WHY THE BINARY AND NOT THE SYMBOL. The stamp is injected at link time with a
// -X flag naming a symbol by its full import path, and a WRONG path is SILENT:
// the link succeeds and the default is left in place, so a build that stamped
// nothing is indistinguishable from a correct one until the binary runs. The
// framework's own comment says exactly that. A test that called a Go function
// would therefore be asserting about the one thing that cannot go wrong here.
//
// AND WHY THE OUTPUT AND NOT THE EXIT STATUS. Measured on both sides of the
// framework change that added this flag: before it, the binary read no argv at
// all, served stdio, saw EOF and returned — exit 0 with ZERO bytes on stdout.
// After it, exit 0 with the banner. The status is 0 either way, so a pin
// asserting on it would have passed against a binary that answered nothing.
//
// THE CHILD'S STDIN IS CLOSED AND THE WAIT IS BOUNDED, which is what makes a
// binary that ignores --version fail cleanly instead of hanging: it falls through
// to serving the protocol on stdin and waits forever for a frame.

// buildCollector builds this module's binary into a scratch directory and
// returns its path. The optional ldflags stamp the framework's version symbol.
func buildCollector(t *testing.T, ldflags string) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "knowledge-collector-bitbucket-pipelines")
	args := []string{"build", "-o", binary}
	if ldflags != "" {
		args = append(args, "-ldflags", ldflags)
	}
	args = append(args, ".")

	build := exec.Command("go", args...)
	var stderr bytes.Buffer
	build.Stderr = &stderr
	if err := build.Run(); err != nil {
		t.Fatalf("building this collector: %v\n%s", err, stderr.String())
	}
	return binary
}

// runVersion runs a built binary with --version in argv position 1, with stdin
// closed, and returns what it wrote to stdout.
func runVersion(t *testing.T, binary string) string {
	t.Helper()
	ctx, cancel := childContext(t)
	defer cancel()

	cmd := exec.CommandContext(ctx, binary, "--version")
	stackChild(cmd)
	// CLOSED, not inherited. An inherited stdin from the test runner is a pipe
	// nobody writes to, so a binary that ignored the flag would block on it until
	// go test's deadline; closed, it reaches EOF at once and the failure is the
	// empty output rather than the deadline.
	cmd.Stdin = nil
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Logf("the binary exited with %v (stderr: %s)", err, stderr.String())
	}
	if ctx.Err() != nil {
		fmt.Fprintf(os.Stderr, "the binary was still running %s before go test's deadline and was sent SIGQUIT; its stderr:\n%s\n", childDeadlineMargin, stderr.String())
		t.Fatalf("the binary did not answer --version before go test's deadline; it fell through to serving the protocol")
	}
	return stdout.String()
}

// TestTheBinaryAnswersTheVersionFlagWithItsStamp is the pin.
//
// It asserts the PROPERTY the install script's up-to-date check reads: the first
// line is non-empty and its LAST FIELD is the stamp. The banner string is not
// written out as a literal here — that would pin this module to a wording the
// framework owns and would red on a harmless rewording, while saying nothing
// about the field the script actually compares.
func TestTheBinaryAnswersTheVersionFlagWithItsStamp(t *testing.T) {
	const stamp = "v0.0.0-version-pin"
	binary := buildCollector(t,
		"-X github.com/fulminate-io/knowledge-contrib/framework.version="+stamp)

	out := runVersion(t, binary)
	if out == "" {
		t.Fatal("the binary answered --version with no output at all. The install script's " +
			"up-to-date check reads the first line of this, so a silent binary makes every " +
			"installed copy look out of date and be reinstalled on every run")
	}
	first, _, _ := strings.Cut(strings.TrimRight(out, "\n"), "\n")
	if strings.TrimSpace(first) == "" {
		t.Fatalf("the first line of the banner is blank: %q", out)
	}
	fields := strings.Fields(first)
	if got := fields[len(fields)-1]; got != stamp {
		t.Errorf("the last field of the banner's first line is %q, and the -X flag stamped %q; "+
			"that field is what the install script compares against the release tag", got, stamp)
	}
	// The banner also names the tool this collector serves, which is what makes
	// it more than a bare stamp: an extraction heuristic reading the last field
	// of a ONE-token line would pass whatever it did.
	if len(fields) < 3 {
		t.Errorf("the banner's first line is %q, %d field(s); a one-token banner would let any "+
			"extraction pass", first, len(fields))
	} else if fields[1] != installentry.ToolName {
		t.Errorf("the banner names the tool %q and this collector serves %q: %q",
			fields[1], installentry.ToolName, first)
	}
}
