// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

// walk_test.go — the completeness assertion in all four cells, every error arm,
// the two filters, and the determinism the carry-forward rides.

// pagedGroups builds a two-page recording for the log group "/g", which is the
// group every table in this suite names.
func pagedGroups(first, second []recordedEvent) []recordedGroup {
	return []recordedGroup{{
		LogGroup: "/g",
		Pages: []recordedPage{
			{NextToken: "page-2", Events: first},
			{Events: second},
		},
	}}
}

// ev builds one recorded event on the log stream "s", which is the stream every
// table in this suite records against.
func ev(id string, tsMillis int64, message string) recordedEvent {
	ts := tsMillis
	return recordedEvent{EventID: id, Timestamp: &ts, LogStreamName: "s", Message: message}
}

// TestWalkFailsWholeOnAPageError is cell (4), in both positions: on the first
// page and on a LATER page after entries have already been read. The built-in
// adapter returns the partial result on the later-page arm; here that would
// assert a complete walk over a partial page set.
func TestWalkFailsWholeOnAPageError(t *testing.T) {
	for _, tc := range []struct {
		name      string
		errAtCall int
	}{
		{name: "on the first page", errAtCall: 1},
		{name: "on a later page, after entries were read", errAtCall: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			groups := pagedGroups([]recordedEvent{ev("1", 1772366774000, "alpha one")},
				[]recordedEvent{ev("2", 1772366780000, "alpha two")})
			client := newFakeClientFor(t, groups)
			client.err = errors.New("throttled")
			client.errAtCall = tc.errAtCall

			result, err := collectorWithFake(client).Walk(context.Background(), "id", Params{LogGroups: []string{"/g"}}, collectorclient.ForeignContext{})
			if err == nil {
				t.Fatalf("the walk returned %d nodes instead of an error", len(result.Nodes))
			}
			if len(result.Nodes) != 0 || len(result.Edges) != 0 {
				t.Errorf("the failed walk returned %d nodes and %d edges; it must write nothing",
					len(result.Nodes), len(result.Edges))
			}
			if !strings.Contains(err.Error(), "/g") || !strings.Contains(err.Error(), "throttled") {
				t.Errorf("the error names neither the log group nor the cause: %v", err)
			}
		})
	}
}
