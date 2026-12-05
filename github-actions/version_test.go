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
)

// version_test.go — THE VERSION BANNER THIS BINARY REPORTS, observed by building
// it and running it.
//
// WHY THE BINARY AND NOT THE SYMBOL. The stamp is injected at link time with a
// -X flag naming a symbol by its full import path, and a WRONG path is SILENT:
// the link succeeds and the default is left in place, so a build that stamped
// nothing is indistinguishable from a correct one until the binary runs. A test
// that called a Go function would therefore be asserting about the one thing
// that cannot go wrong here.
//
// AND WHY THE OUTPUT AND NOT THE EXIT STATUS. A binary that answered --version
// with exit 0 and no output would pass a pin asserting on the status alone.
//
// THE CHILD'S STDIN IS CLOSED AND THE WAIT IS BOUNDED, so a binary that ignores
// --version and blocks fails cleanly instead of hanging.

// buildCollector builds this module's binary into a scratch directory and
// returns its path. The optional ldflags stamp the collector client module's
// version symbol.
func buildCollector(t *testing.T, ldflags string) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "knowledge-collector-github-actions")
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
	// CLOSED, not inherited: an inherited stdin from the test runner is a pipe
	// nobody writes to, and a binary that read it would block until go test's
	// deadline.
	cmd.Stdin = nil
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Logf("the binary exited with %v (stderr: %s)", err, stderr.String())
	}
	if ctx.Err() != nil {
		fmt.Fprintf(os.Stderr, "the binary was still running %s before go test's deadline and was sent SIGQUIT; its stderr:\n%s\n", childDeadlineMargin, stderr.String())
		t.Fatalf("the binary did not answer --version before go test's deadline")
	}
	return stdout.String()
}

// TestTheBinaryAnswersTheVersionFlagWithItsStamp is the pin.
//
// It asserts the PROPERTY the release's version check reads: the first line is
// non-empty and its LAST FIELD is the stamp. The banner string is not written
// out as a literal here — that would pin this module to a wording the collector
// client module owns and would red on a harmless rewording, while saying
// nothing about the field the check actually compares.
func TestTheBinaryAnswersTheVersionFlagWithItsStamp(t *testing.T) {
	const stamp = "v0.0.0-version-pin"
	binary := buildCollector(t,
		"-X github.com/fulminate-io/knowledge-contrib/common/collectorclient.version="+stamp)

	out := runVersion(t, binary)
	if out == "" {
		t.Fatal("the binary answered --version with no output at all. The release's version " +
			"check reads the first line of this, so a silent binary cannot be verified")
	}
	first, _, _ := strings.Cut(strings.TrimRight(out, "\n"), "\n")
	if strings.TrimSpace(first) == "" {
		t.Fatalf("the first line of the banner is blank: %q", out)
	}
	fields := strings.Fields(first)
	if got := fields[len(fields)-1]; got != stamp {
		t.Errorf("the last field of the banner's first line is %q, and the -X flag stamped %q; "+
			"that field is what the release's version check compares against the release tag", got, stamp)
	}
	// The banner also names this collector, which is what makes it more than a
	// bare stamp: an extraction heuristic reading the last field of a ONE-token
	// line would pass whatever it did.
	const collectorName = "github-actions"
	if len(fields) < 3 {
		t.Errorf("the banner's first line is %q, %d field(s); a one-token banner would let any "+
			"extraction pass", first, len(fields))
	} else if fields[1] != collectorName {
		t.Errorf("the banner names the collector %q, want %q: %q", fields[1], collectorName, first)
	}
}
