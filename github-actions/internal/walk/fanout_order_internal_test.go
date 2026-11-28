// SPDX-License-Identifier: Apache-2.0

package walk

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/ghgraph"
)

// TestFanOutReportsFailuresInEnumerationOrder pins what an operator reads in
// an incomplete walk's message: the failures are named in the order the
// enumerations were declared, not in the order their workers happened to
// finish. The first enumeration is held until the second has returned, so a
// fan-out that recorded results as workers finished would name the second
// first. A fan-out that ran the two one at a time would hold the first until
// untilTestDeadline's context ends, and the row fails naming that.
func TestFanOutReportsFailuresInEnumerationOrder(t *testing.T) {
	ctx := untilTestDeadline(t)
	secondReturned := make(chan struct{})
	firstReleasedBySecond := false
	subs := []collect.Subcollector{
		{Name: "first", Run: func(ctx context.Context, _ string) (ghgraph.Result, error) {
			select {
			case <-secondReturned:
				firstReleasedBySecond = true
			case <-ctx.Done():
			}
			return ghgraph.Result{}, errors.New("first failed")
		}},
		{Name: "second", Run: func(context.Context, string) (ghgraph.Result, error) {
			defer close(secondReturned)
			return ghgraph.Result{}, errors.New("second failed")
		}},
	}
	_, _, failures := Collector{Concurrency: 2}.fanOut(ctx, "org", subs)
	if !firstReleasedBySecond {
		t.Fatal("the first enumeration was still waiting for the second when the test's deadline " +
			"neared: the fan-out ran them one at a time despite Concurrency 2")
	}
	want := []string{"first: first failed", "second: second failed"}
	if !cmp.Equal(failures, want) {
		t.Fatalf("failures = %q, want %q", failures, want)
	}
}

// untilTestDeadline returns a context that ends when a tenth of the time left
// before go test's deadline remains, or t.Context when the test has no deadline,
// so a row waiting on a call that never returns fails naming it before the test
// binary's timeout panic.
func untilTestDeadline(t *testing.T) context.Context {
	t.Helper()
	deadline, ok := t.Deadline()
	if !ok {
		return t.Context()
	}
	margin := time.Until(deadline) / 10
	ctx, cancel := context.WithDeadline(t.Context(), deadline.Add(-margin))
	t.Cleanup(cancel)
	return ctx
}
