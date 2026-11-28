// SPDX-License-Identifier: Apache-2.0

package walk

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/bbgraph"
	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/collect"
)

// TestFanOutReportsFailuresInEnumerationOrder pins what an operator reads in
// an incomplete walk's message: the failures are named in the order the
// enumerations were declared, not in the order their workers happened to
// finish. The first enumeration is held until the second has returned, so a
// fan-out that recorded results as workers finished would name the second
// first.
//
// A FAN-OUT THAT RAN THE TWO ONE AT A TIME never starts the second while the
// first waits. The fan-out's context ends a tenth of the remaining time before
// the test's own deadline, so the first then returns a failure of its own and
// the comparison below names it, rather than go test's alarm panicking.
func TestFanOutReportsFailuresInEnumerationOrder(t *testing.T) {
	ctx := t.Context()
	if deadline, ok := t.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, deadline.Add(-time.Until(deadline)/10))
		defer cancel()
	}

	secondReturned := make(chan struct{})
	subs := []collect.Subcollector{
		{Name: "first", Run: func(ctx context.Context, _ string) (bbgraph.Result, error) {
			select {
			case <-secondReturned:
				return bbgraph.Result{}, errors.New("first failed")
			case <-ctx.Done():
				return bbgraph.Result{}, errors.New("first gave up: second never returned, so the two did not run at once")
			}
		}},
		{Name: "second", Run: func(context.Context, string) (bbgraph.Result, error) {
			defer close(secondReturned)
			return bbgraph.Result{}, errors.New("second failed")
		}},
	}
	_, _, failures := Collector{}.fanOut(ctx, 2, "ws", subs, nil)
	want := []string{"first: first failed", "second: second failed"}
	if !cmp.Equal(failures, want) {
		t.Fatalf("failures = %q, want %q", failures, want)
	}
}
