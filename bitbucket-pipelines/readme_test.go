// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/bbgraph"
	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/enventry"
	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/walk"
)

// readme_test.go — THE DOCUMENTATION GATE, asserted against what the reader
// acts on.

func readme(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("reading README.md: %v", err)
	}
	// THE LENGTH FLOOR IS THE KNOWN POSITIVE. A missing README fails the read; a
	// TRUNCATED one would satisfy every "does not contain" assertion below and
	// fail none of them, so the floor is what distinguishes "the file is not
	// there" from "the file does not say it".
	if len(raw) < 2000 {
		t.Fatalf("README.md is %d bytes, too short to be this module's documentation; the "+
			"assertions below would pass or fail for the wrong reason", len(raw))
	}
	return string(raw)
}

// readmeRow is one claim the README makes, read as substrings of the document.
type readmeRow struct {
	name    string
	present []string
	absent  []string
	why     string
}

// TestTheReadmeCarriesWhatItsReadersActOn holds every claim the README makes
// that a consumer plans against or a person acts on.
//
// A DOCUMENT AND A GENERATOR AGREEING PROVES NOTHING, which is why the graph
// rows run in the other direction: the README is checked against the DECLARED
// VOCABULARY and the walk's own constants, and the vocabulary is checked
// against the emitted set by the parity suite. So a kind dropped from the code
// reds here as well as there, and a kind promised in prose that the code never
// declared reds here alone. A word the prose uses everywhere is matched as its
// table cell ("| runner |"), so the row reds when the table loses it.
func TestTheReadmeCarriesWhatItsReadersActOn(t *testing.T) {
	doc := readme(t)

	var kindCells []string
	for _, kind := range bbgraph.ResourceTypes() {
		kindCells = append(kindCells, "| "+kind+" |")
	}
	rows := []readmeRow{{
		name:    "resource_kinds",
		present: kindCells,
		why: "the resource-kind table omits a kind this collector emits; a consumer planning " +
			"against the document would not know it is there",
	}, {
		name: "edge_types",
		present: append(slices.Clone(bbgraph.EdgeTypes()),
			bbgraph.EdgeTriggeredBy, "There is no "+bbgraph.EdgeTriggeredBy),
		why: "every relationship this collector emits is named, and the one CI/CD relationship " +
			"this provider does not emit is named as NOT emitted, so a consumer looking for it gets " +
			"an answer rather than an empty query",
	}, {
		name: "metadata_keys",
		present: []string{bbgraph.UnresolvedRefsKey, bbgraph.UnresolvedDeploymentsKey,
			bbgraph.UnresolvedRunsOnKey, "resource_type"},
		why: "the unresolved-reference keys are this collector's own and resource_type is the " +
			"field a consumer filters this graph on; a consumer learns of them here or not at all",
	}, {
		name: "the_one_parameter",
		present: []string{"max_concurrency", "The history depth is NOT a parameter",
			"The `--graph-name` is the Bitbucket workspace", "no parameter naming a"},
		why: "the history depth is the value most likely to be looked for as a parameter, and " +
			"the graph name being the workspace is why there is no workspace parameter",
	}, {
		name: "the_three_incomplete_classes",
		present: []string{"| refused |", "| rate limited |", "| partial |",
			"A 404 on a listing is a partial read",
			"A 404 on a repository's pipeline definition is not"},
		why: "each outcome a person reads on a marked collect has a different remedy, and a " +
			"404 on a listing marks a collect while one on the pipeline definition file does not",
	}, {
		name: "parameter_numbers",
		present: []string{
			fmt.Sprintf("| `%s` | %d | %d |", "max_concurrency",
				walk.DefaultConcurrency, walk.ConcurrencyCeiling),
			fmt.Sprintf("unset means %d", walk.DefaultHistoryDepth),
		},
		absent: []string{"| `max_runs` |"},
		why: "a person plans a collect from the param and environment tables, so a number they " +
			"state and the walk does not apply is one a reader acts on and the collector ignores",
	}, {
		name:    "every_variable",
		present: enventry.Names(),
		why:     "a person has to know which variables to set",
	}, {
		name:   "no_real_value",
		absent: []string{"/Users/", "/home/", "-----BEGIN", "ATBB", "ATATT", "github_pat_"},
		why:    "a worked example that shipped a real path or token is wrong for every reader at best",
	}}

	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			for _, want := range row.present {
				if !strings.Contains(doc, want) {
					t.Errorf("the README does not carry %q: %s", want, row.why)
				}
			}
			for _, wrong := range row.absent {
				if strings.Contains(doc, wrong) {
					t.Errorf("the README carries %q: %s", wrong, row.why)
				}
			}
		})
	}
}
