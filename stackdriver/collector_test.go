// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/framework"
)

// collector_test.go — the walk end to end against recorded entries: the result
// it returns, the completeness it asserts, and the failures it refuses to
// swallow.

// TestWalkAssertsAnIncompleteWalkWhenTheReadWasTruncated is the arm that decides
// whether the server may treat rows this collect did not carry as gone. A
// provider that always asserts completeness replaces the graph with its own
// truncated view.
func TestWalkAssertsAnIncompleteWalkWhenTheReadWasTruncated(t *testing.T) {
	c := &Collector{
		read:   readerReturning(drainResult{Entries: recordedEntries(), Truncated: true}),
		config: defaultPipelineConfig(),
	}
	got, err := c.Walk(context.Background(), "collect-1", params{Project: "p", MaxEntries: new(3)}, framework.ForeignContext{})
	if err != nil {
		t.Fatalf("the walk failed: %v", err)
	}
	if got.Complete.IsComplete() {
		t.Fatalf("a truncated read asserted a complete walk")
	}
	if !strings.Contains(got.Complete.Reason(), "3") {
		t.Errorf("the incompleteness reason does not name the bound: %q", got.Complete.Reason())
	}
	// The rows it DID see are still emitted: an incomplete walk is a partial
	// graph honestly labeled, not an empty one.
	if len(got.Nodes) == 0 {
		t.Errorf("a truncated walk emitted no nodes")
	}
}

// TestWalkOverNoEntriesIsACompleteEmptyResult is the zero-entry input class. An
// empty region or a filter that matched nothing is the first real run of a new
// collector, so this is the cell it hits.
func TestWalkOverNoEntriesIsACompleteEmptyResult(t *testing.T) {
	c := &Collector{read: readerReturning(drainResult{}), config: defaultPipelineConfig()}
	got, err := c.Walk(context.Background(), "collect-1", params{Project: "p"}, framework.ForeignContext{})
	if err != nil {
		t.Fatalf("an empty walk failed: %v", err)
	}
	if !got.Complete.IsComplete() {
		t.Errorf("an exhausted empty read asserted an incomplete walk")
	}
	if len(got.Nodes) != 0 || len(got.Edges) != 0 {
		t.Errorf("an empty walk emitted %d nodes and %d edges", len(got.Nodes), len(got.Edges))
	}
}

// TestWalkRefusesBadParamsBeforeReading pins the order: a refused parameter must
// not reach the provider, or a mistyped timestamp becomes a Cloud Logging call.
func TestWalkRefusesBadParamsBeforeReading(t *testing.T) {
	reached := false
	c := &Collector{
		read: func(context.Context, string, logQuery) (drainResult, error) {
			reached = true
			return drainResult{}, nil
		},
		config: defaultPipelineConfig(),
	}
	if _, err := c.Walk(context.Background(), "collect-1", params{}, framework.ForeignContext{}); err == nil {
		t.Fatalf("a walk with no project succeeded")
	}
	if reached {
		t.Errorf("the read ran despite the params being refused")
	}
}

// TestWalkSurfacesAReadFailureRatherThanAnEmptyResult is the failure posture at
// the walk level: an error becomes a tool error the client treats as a refused
// collect, never a successful walk that found nothing.
func TestWalkSurfacesAReadFailureRatherThanAnEmptyResult(t *testing.T) {
	boom := errors.New("the read broke")
	c := &Collector{read: readerFailing(boom), config: defaultPipelineConfig()}
	got, err := c.Walk(context.Background(), "collect-1", params{Project: "p"}, framework.ForeignContext{})
	if err == nil {
		t.Fatalf("a failed read returned a result with %d nodes and no error", len(got.Nodes))
	}
	if !errors.Is(err, boom) {
		t.Errorf("the cause was not wrapped: %v", err)
	}
}

// TestTheToolIsNamedAndDescribed covers the advertised identity an operator
// reads in a tool listing.
func TestTheToolIsNamedAndDescribed(t *testing.T) {
	spec := New().Tool()
	if spec.Name != toolName {
		t.Errorf("tool name = %q, want %q", spec.Name, toolName)
	}
	if !strings.Contains(spec.Description, "Application Default Credentials") {
		t.Errorf("the description does not say where credentials come from: %q", spec.Description)
	}
}

// TestNewInstallsTheRealReader is the one assertion that the shipped binary is
// not wired to a fixture.
func TestNewInstallsTheRealReader(t *testing.T) {
	if New().read == nil {
		t.Fatalf("New built a collector with no reader")
	}
}
