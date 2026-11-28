// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/framework"
)

// bound_pages_test.go — whether a walk asserts completeness, in every shape a
// paged, bounded, windowed or multi-group source can present.

// TestTheWalkIsCompleteExactlyWhenItReadItsWholeSource walks one recorded
// source per row and requires the completeness the read measured, never one
// inferred from a bound being named: a collector that reported truncation
// whenever a bound was set, or whenever a window was narrower than the log,
// would make every such collect incomplete forever and the server's deletion
// phase would never run again, with nothing going red. Truncation is the bound
// cutting off an entry this collect would have kept, so the rows probe the
// cursor past the boundary (a page boundary, an empty page, an entry the
// filter drops) and across groups (a later group's first page empty, a later
// group empty), and an incomplete walk names what cut it. An empty log group is
// a complete walk that found nothing, carried as empty slices rather than nil so
// the envelope validates.
func TestTheWalkIsCompleteExactlyWhenItReadItsWholeSource(t *testing.T) {
	twoPages := pagedGroups([]recordedEvent{ev("1", 1772366774000, "alpha one")},
		[]recordedEvent{ev("2", 1772366780000, "alpha two")})
	bound := func(v int) *int { return &v }
	for _, tc := range []struct {
		name         string
		groups       []recordedGroup
		params       Params
		wantComplete bool
		reasonNames  string
		wantEntries  int
		wantCalls    int
		wantEmpty    bool
	}{
		{
			name: "an absent bound drains the cursor", groups: twoPages,
			params: Params{LogGroups: []string{"/g"}}, wantComplete: true, wantEntries: 2, wantCalls: 2,
		},
		{
			name: "a generous bound that was never reached", groups: twoPages,
			params: Params{LogGroups: []string{"/g"}, MaxEntries: bound(1000)}, wantComplete: true,
		},
		{
			// The read stops because the budget is spent AND the cursor is
			// exhausted at a page boundary, so the whole source was enumerated.
			name: "a bound equal to the source size", groups: twoPages,
			params: Params{LogGroups: []string{"/g"}, MaxEntries: bound(2)}, wantComplete: true, wantEntries: 2,
		},
		{
			name: "a bound one below the source size", groups: twoPages,
			params:      Params{LogGroups: []string{"/g"}, MaxEntries: bound(1)},
			reasonNames: "max_entries",
		},
		{
			name: "a bound that cuts a page", groups: pagedGroups(
				[]recordedEvent{ev("1", 1772366774000, "alpha one"), ev("2", 1772366775000, "alpha two")},
				[]recordedEvent{ev("3", 1772366780000, "alpha three")}),
			params:      Params{LogGroups: []string{"/g"}, MaxEntries: bound(1)},
			reasonNames: "max_entries",
		},
		{
			name: "the budget lands on a page boundary and the cursor still holds an entry",
			groups: []recordedGroup{{LogGroup: "/g", Pages: []recordedPage{
				{NextToken: "p2", Events: []recordedEvent{ev("1", 1772366774000, "alpha one")}},
				{NextToken: "p3", Events: []recordedEvent{ev("2", 1772366780000, "alpha two")}},
				{Events: []recordedEvent{ev("3", 1772366790000, "alpha three")}},
			}}},
			params: Params{LogGroups: []string{"/g"}, MaxEntries: bound(2)},
		},
		{
			name: "an empty page beyond the boundary is not more data",
			groups: []recordedGroup{{LogGroup: "/g", Pages: []recordedPage{
				{NextToken: "p2", Events: []recordedEvent{
					ev("1", 1772366774000, "alpha one"), ev("2", 1772366780000, "alpha two")}},
				{},
			}}},
			params: Params{LogGroups: []string{"/g"}, MaxEntries: bound(2)}, wantComplete: true,
		},
		{
			// A paged API may answer with no events and a cursor that still
			// points at data, so the probe is a loop, not a single request.
			name: "an empty page between the bound and the remaining data is followed",
			groups: []recordedGroup{{LogGroup: "/g", Pages: []recordedPage{
				{NextToken: "p2", Events: []recordedEvent{
					ev("1", 1772366774000, "alpha one"), ev("2", 1772366780000, "alpha two")}},
				{NextToken: "p3"},
				{Events: []recordedEvent{ev("3", 1772366790000, "alpha three")}},
			}}},
			params: Params{LogGroups: []string{"/g"}, MaxEntries: bound(2)},
		},
		{
			name: "an entry beyond the bound that the filter excludes is not more data",
			groups: []recordedGroup{{LogGroup: "/g", Pages: []recordedPage{
				{NextToken: "p2", Events: []recordedEvent{
					ev("1", 1772366774000, "keep alpha"), ev("2", 1772366780000, "keep beta")}},
				{Events: []recordedEvent{ev("3", 1772366790000, "drop gamma")}},
			}}},
			params:       Params{LogGroups: []string{"/g"}, MaxEntries: bound(2), TextFilter: "keep"},
			wantComplete: true,
		},
		{
			name: "a later group that holds an entry",
			groups: []recordedGroup{
				{LogGroup: "/a", Pages: []recordedPage{{Events: []recordedEvent{ev("1", 1772366774000, "alpha one")}}}},
				{LogGroup: "/b", Pages: []recordedPage{{Events: []recordedEvent{ev("2", 1772366780000, "beta one")}}}},
			},
			params:      Params{LogGroups: []string{"/a", "/b"}, MaxEntries: bound(1)},
			reasonNames: "/b",
		},
		{
			name: "a later group whose first page is empty but whose cursor holds data",
			groups: []recordedGroup{
				{LogGroup: "/a", Pages: []recordedPage{{Events: []recordedEvent{ev("1", 1772366774000, "alpha one")}}}},
				{LogGroup: "/b", Pages: []recordedPage{
					{NextToken: "b2"},
					{Events: []recordedEvent{ev("2", 1772366780000, "beta one")}},
				}},
			},
			params:      Params{LogGroups: []string{"/a", "/b"}, MaxEntries: bound(1)},
			reasonNames: "/b",
		},
		{
			name: "a later group that is empty",
			groups: []recordedGroup{
				{LogGroup: "/a", Pages: []recordedPage{{Events: []recordedEvent{ev("1", 1772366774000, "alpha one")}}}},
				{LogGroup: "/b", Pages: []recordedPage{{}}},
			},
			params: Params{LogGroups: []string{"/a", "/b"}, MaxEntries: bound(1)}, wantComplete: true,
		},
		{
			// The requested window IS the source for this collect.
			name: "a bounded window", groups: twoPages,
			params: Params{
				LogGroups: []string{"/g"}, StartTime: "2026-03-01T12:00:00Z", EndTime: "2026-03-01T12:30:00Z",
			},
			wantComplete: true,
		},
		{
			name: "an empty log group", groups: []recordedGroup{{LogGroup: "/g", Pages: []recordedPage{{}}}},
			params: Params{LogGroups: []string{"/g"}}, wantComplete: true, wantEmpty: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newFakeClientFor(t, tc.groups)
			result, err := collectorWithFake(client).Walk(context.Background(), "id", tc.params, framework.ForeignContext{})
			if err != nil {
				t.Fatalf("walk: %v", err)
			}
			if got := result.Complete.IsComplete(); got != tc.wantComplete {
				t.Fatalf("the walk asserted complete=%v (%q), want %v", got, result.Complete.Reason(), tc.wantComplete)
			}
			if tc.reasonNames != "" && !strings.Contains(result.Complete.Reason(), tc.reasonNames) {
				t.Errorf("the reason %q does not name %q, which cut the walk", result.Complete.Reason(), tc.reasonNames)
			}
			if tc.wantEntries != 0 {
				if got := countChunkEntries(result); got != tc.wantEntries {
					t.Errorf("the walk kept %d entries, want %d", got, tc.wantEntries)
				}
			}
			if tc.wantCalls != 0 && client.calls != tc.wantCalls {
				t.Errorf("the walk made %d requests, want %d; an absent bound drains the cursor", client.calls, tc.wantCalls)
			}
			if tc.wantEmpty && (result.Nodes == nil || result.Edges == nil || len(result.Nodes) != 0 || len(result.Edges) != 0) {
				t.Errorf("an empty log group produced nodes %#v and edges %#v, want two empty non-nil slices",
					result.Nodes, result.Edges)
			}
		})
	}
}
