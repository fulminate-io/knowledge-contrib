// SPDX-License-Identifier: Apache-2.0

package azure

import (
	"context"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// childWaitDelay is how long a child's Wait runs after the child is sent its
// Cancel signal, or after it exits, before the child is killed and its output
// pipes are closed.
const childWaitDelay = 5 * time.Second

// childDeadlineMargin is how long before go test's deadline the context
// childContext returns ends.
const childDeadlineMargin = childWaitDelay + time.Second

// childContext returns the context a test's child process runs under. It ends
// childDeadlineMargin before go test's deadline, and only when canceled if the
// binary runs with -timeout 0.
func childContext(t *testing.T) (context.Context, context.CancelFunc) {
	if deadline, ok := t.Deadline(); ok {
		return context.WithDeadline(context.Background(), deadline.Add(-childDeadlineMargin))
	}
	return context.WithCancel(context.Background())
}

// stackChild makes cmd's Cancel send the child SIGQUIT, so a Go child prints
// every goroutine's stack as it exits, and bounds cmd's Wait after that signal
// by childWaitDelay.
func stackChild(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGQUIT) }
	cmd.WaitDelay = childWaitDelay
}
