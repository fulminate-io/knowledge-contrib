// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// readmeSection returns the part of text that follows heading, up to the first
// of ends found after it, or to the end of text when none is.
func readmeSection(t *testing.T, text, heading string, ends ...string) string {
	t.Helper()
	_, rest, found := strings.Cut(text, heading)
	require.True(t, found,
		"README.md carries no %q section — this gate reads a section that no longer exists", heading)
	cut := len(rest)
	for _, end := range ends {
		if i := strings.Index(rest, end); i >= 0 && i < cut {
			cut = i
		}
	}
	return rest[:cut]
}

// TestREADME_DescribesWhatTheCollectorShips reads README.md once and checks,
// one subtest per statement, what a person relies on it for: the cross-graph
// section names the four emitted shapes and none of the retired claims, and the
// prose under the context declaration names each shape its entries serve. Each
// section-scoped check reads only its section, so a sentence landing under
// another heading does not satisfy it.
func TestREADME_DescribesWhatTheCollectorShips(t *testing.T) {
	body, err := os.ReadFile("README.md")
	require.NoError(t, err, "reading README.md, the file this gate is about")
	text := string(body)
	// THE KNOWN POSITIVE: the README really was read and really is this
	// module's documentation, so a truncated or renamed file fails here rather
	// than passing or failing the checks below for the wrong reason.
	require.Greaterf(t, len(text), 2000,
		"README.md is %d bytes, too short to be this module's documentation", len(text))

	t.Run("CrossGraphSection", func(t *testing.T) {
		section := readmeSection(t, text, "## Cross-graph edges", "\n## ")
		for _, want := range []struct{ phrase, why string }{
			{phrase: "All four are emitted",
				why: "the Helm shape is emitted now; a reader told three of four would look for a held shape that is not held"},
			{phrase: "source_graph",
				why: "and the field it uses, since which field a shape sets is the statement of which end is foreign"},
			{phrase: "target_graph",
				why: "beside the field the other three use"},
			{phrase: "is not emitted",
				why: "and the workload-to-repository shape that this collector does NOT emit, so a reader " +
					"is told about the gap rather than left to find it"},
		} {
			assert.Contains(t, section, want.phrase, want.why)
		}
		for _, retired := range []struct{ phrase, why string }{
			{phrase: "All five are emitted",
				why: "the workload-to-repository shape was dropped, so four shapes remain"},
			{phrase: "Four of the five are emitted",
				why: "the held shape was emitted when the source-graph field landed"},
			{phrase: "The fifth is computed and held",
				why: "the same paragraph, which described a state that ended with that field"},
			{phrase: "goes red the moment a target-graph field exists",
				why: "that pin was retired when the target-graph field landed, a change earlier; the sentence outlived it because nothing read this file"},
		} {
			assert.NotContains(t, section, retired.phrase,
				"the cross-graph section still carries the retired claim %q: %s", retired.phrase, retired.why)
		}
	})

	// The reason each context declaration carries is a Go field that is never
	// sent, so the prose under the context declaration is the only place a
	// person reads why each entry is there.
	t.Run("ContextBlockProse", func(t *testing.T) {
		prose := readmeSection(t, text, "### The context it declares", "\n## ", "\n### ")
		for _, phrase := range []string{"WORKLOAD_IDENTITY", "DEPLOYS", "cloud-resource"} {
			require.Containsf(t, prose, phrase,
				"the collector declares a context whose entries carry no reason on the wire, so the README owes "+
					"the reader %q in prose", phrase)
		}
	})
}
