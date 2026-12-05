// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
	"github.com/fulminate-io/knowledge-contrib/common/correlation"
)

// correlate_test.go — the correlation half, end to end and at its seams.
//
// THE ROUND TRIP IS THE LOAD-BEARING ARM and it runs the program as a child
// process, so what it observes is a collection: the context BeginCollect
// answered handed to the walk as an argument, this collect's own templates and
// streams fed to the common detector, the declared edges answering the
// confirmation, the common module rendering the edge, and the rows sent to the
// service. Nothing in that path is substituted except the CloudWatch client,
// which serves recorded pages.

// correlationEdgesOf returns the collection's correlation edges.
func correlationEdgesOf(c collectortest.Collection) []*knowledgev1.CollectorEdge {
	var out []*knowledgev1.CollectorEdge
	for _, e := range c.Edges {
		if e.GetType() == correlation.EdgeCorrelatesWith {
			out = append(out, e)
		}
	}
	return out
}

// TestThisModulesSeverityVocabularyIsTheCommonDetectorsToo is the seam pin
// between two copies of one vocabulary.
//
// THE FILTER MOVED AND THE SPELLING DID NOT. The common detector keeps only
// templates at ERROR or above, and it reads the severity string THIS module
// writes into a Template. Nothing in the compiler relates the two vocabularies,
// so a rename or a re-ranking on either side would silently stop correlating
// this collector's errors while every other test stayed green.
func TestThisModulesSeverityVocabularyIsTheCommonDetectorsToo(t *testing.T) {
	levels := []string{SeverityTrace, SeverityDebug, SeverityInfo, SeverityWarn, SeverityError, SeverityCritical}
	common := []string{
		correlation.SeverityTrace, correlation.SeverityDebug, correlation.SeverityInfo,
		correlation.SeverityWarn, correlation.SeverityError, correlation.SeverityCritical,
	}
	for i, name := range levels {
		if name != common[i] {
			t.Errorf("severity %d is %q here and %q in the common detector", i, name, common[i])
		}
	}
	for _, level := range levels {
		for _, min := range levels {
			if got, want := correlation.SeverityAtLeast(level, min), SeverityAtLeast(level, min); got != want {
				t.Errorf("SeverityAtLeast(%q, %q) = %v in the common detector and %v here", level, min, got, want)
			}
		}
	}
	// THE ONE COMPARISON THE FILTER MAKES, stated on its own so a reader sees
	// which way it must go.
	if !correlation.SeverityAtLeast(SeverityError, correlation.SeverityError) {
		t.Error("this module's ERROR does not satisfy the common detector's ERROR minimum")
	}
	if correlation.SeverityAtLeast(SeverityWarn, correlation.SeverityError) {
		t.Error("this module's WARN satisfies the common detector's ERROR minimum")
	}
}

// TestTheCorrelationEdgeTypeIsTheCommonModulesToo pins the second shared
// spelling. This module names the type in its own edge vocabulary for a reader's
// benefit, and the value comes from the module that emits it.
func TestTheCorrelationEdgeTypeIsTheCommonModulesToo(t *testing.T) {
	if edgeCorrelatesWith != correlation.EdgeCorrelatesWith {
		t.Errorf("this module names the edge %q and the common module emits %q",
			edgeCorrelatesWith, correlation.EdgeCorrelatesWith)
	}
}

// TestTheDetectorRefusesThisModulesMalformedOutput pins that the detector's
// bad-input contract is live at this module's own call site.
//
// WHAT IT DOES NOT REACH, stated rather than left to be noticed: buildGraph's own
// propagation of that error. No entry set can drive this pipeline into producing
// input the detector refuses — drain gives every template a non-empty id, a
// cluster's FirstSeen is its minimum and its LastSeen its maximum, and neither
// buildStreams nor assembleChunks emits a nil element — so the branch is
// defensive against a future change to THIS pipeline rather than against any
// input a collect can carry. It is kept because the alternative is a walk that
// ships a graph with its correlation half silently missing; it is named here
// because a branch no test can reach is a liability a reader should know about
// rather than discover.
func TestTheDetectorRefusesThisModulesMalformedOutput(t *testing.T) {
	for _, tc := range []struct {
		name      string
		templates []*LogTemplate
		chunks    []*LogChunk
		streams   []*LogStream
	}{
		{name: "a template with an empty id", templates: []*LogTemplate{{ID: "", Severity: SeverityError}}, chunks: nil, streams: nil},
		{name: "a nil template", templates: []*LogTemplate{nil}, chunks: nil, streams: nil},
		{
			name:      "a nil chunk",
			templates: []*LogTemplate{{ID: "t1", Severity: SeverityError}},
			chunks:    []*LogChunk{nil},
			streams:   []*LogStream{{ID: "s1", Labels: map[string]string{"service": "a"}}},
		},
		{
			name:      "a stream with an empty id",
			templates: []*LogTemplate{{ID: "t1", Severity: SeverityError}},
			chunks:    nil,
			streams:   []*LogStream{{ID: "", Labels: map[string]string{"service": "a"}}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := findCorrelations(tc.templates, tc.chunks, tc.streams, nil, CloudContext{}); err == nil {
				t.Fatalf("%s was accepted", tc.name)
			}
		})
	}

	// THE CONTROL: well-formed input of the same shape is accepted, so the
	// refusals above are about the malformation and not about the call.
	if _, err := findCorrelations(
		[]*LogTemplate{{ID: "t1", Severity: SeverityError}},
		[]*LogChunk{{StreamID: "s1", TemplateID: "t1"}},
		[]*LogStream{{ID: "s1", Labels: map[string]string{"service": "a"}}},
		nil, CloudContext{},
	); err != nil {
		t.Fatalf("well-formed input was refused: %v", err)
	}
}
