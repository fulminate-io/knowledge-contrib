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
	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/installentry"
	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/walk"
)

// readme_test.go — THE DOCUMENTATION GATE, asserted against what the CONSUMER
// reads.
//
// THE MISTAKE THIS FILE AVOIDS. The obvious version asserts that the README
// contains its own generator's output. That is an identity check: it proves the
// document and the generator agree and says nothing about whether either is what
// the client parses — and in a neighboring collector neither was, while the test
// stayed green.
//
// So the entry in the README is EXTRACTED and DECODED through the same strict
// decode the loader uses, and the assertions are against key names written out
// rather than produced by the code under test. What this still cannot prove is
// that the far side has not changed its shape; that is the live confirmation's
// job, and it is said here rather than implied.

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

// jsonFence extracts the first fenced JSON block, which is the worked config
// entry an operator copies.
func jsonFence(t *testing.T, doc string) string {
	t.Helper()
	const open = "```json\n"
	_, rest, ok := strings.Cut(doc, open)
	if !ok {
		t.Fatal("the README carries no fenced JSON block; the worked config entry is the whole " +
			"install mechanism and an operator has nothing to copy")
	}
	body, _, ok := strings.Cut(rest, "```")
	if !ok {
		t.Fatal("the README's JSON fence is never closed")
	}
	return body
}

// TestTheReadmeEntryDecodesWithItsBehaviorAndCredentialReferences is the
// assertion the whole file exists for: the thing an operator copies is a
// document the loader can read, not merely one this module can generate. The
// fence is decoded once and its three parts are checked: the entry itself, its
// behavior block, and its env block.
func TestTheReadmeEntryDecodesWithItsBehaviorAndCredentialReferences(t *testing.T) {
	fence := jsonFence(t, readme(t))
	got, err := installentry.Decode([]byte(fence))
	if err != nil {
		t.Fatalf(`the README's worked entry does not decode against the loader's shape: %v
An operator copying it would get a refusal rather than a collector.`, err)
	}
	entry, ok := got.Collectors[installentry.FamilyName]
	if !ok {
		t.Fatalf("the worked entry is not keyed by the graph family %q: %v",
			installentry.FamilyName, got.Collectors)
	}
	if entry.Type != "stdio" {
		t.Errorf("the worked entry's transport is %q, want stdio", entry.Type)
	}
	if entry.Tool != installentry.ToolName {
		t.Errorf("the worked entry names the tool %q; the binary serves %q",
			entry.Tool, installentry.ToolName)
	}

	// THE COMMAND IS THE ONE THE PUBLISHED ARCHIVE CARRIES, compared against the
	// code rather than against a second literal. The release publishes one
	// archive per collector per platform, each holding a binary called
	// knowledge-collector-<collector>, so an operator who installed from a
	// release and one who built from source write the same entry.
	want := installentry.Worked().Collectors[installentry.FamilyName].Command
	if entry.Command != want {
		t.Errorf("the README's worked command is %q and the collector's own entry names %q; an "+
			"operator copying the README would name a binary the release does not publish",
			entry.Command, want)
	}

	t.Run("behavior", func(t *testing.T) {
		behavior := entry.Behavior
		if behavior == nil {
			t.Fatal("the README's worked entry carries no behavior block, so an operator who copies " +
				"it gets a graph that is never embedded and two empty field lists")
		}
		for name, value := range map[string]*bool{
			"syncable":   behavior.Syncable,
			"embeddable": behavior.Embeddable,
		} {
			if value == nil || !*value {
				t.Errorf("the README's behavior block does not declare %s true", name)
			}
		}
		for name, list := range map[string][]string{
			"embed_fields": behavior.EmbedFields,
			"bm25_fields":  behavior.Bm25Fields,
		} {
			if len(list) == 0 {
				t.Errorf("the README's behavior block leaves %s empty; nothing defaults it", name)
			}
			for _, field := range list {
				if !slices.Contains(installentry.NodeFieldsThisCollectorPopulates(), field) {
					t.Errorf("%s names %q, which this collector's nodes do not carry", name, field)
				}
			}
		}
	})

	// THIS IS THE FIRST MIXED-CLASS COLLECTOR, so the env rule has two halves. Its
	// two CREDENTIAL names are written into an entry as bare references to their
	// own names and never as values; both are written because this collector
	// requires the pair together. Its one SELECTOR is written by an installer as a
	// LITERAL when the installing shell has it set, and the worked entry documents
	// the default installation, which does not — so the selector is absent from
	// the block. The prose names every variable; that half is a row of
	// TestTheReadmeCarriesWhatItsReadersActOn.
	t.Run("credentials_by_reference", func(t *testing.T) {
		if !strings.Contains(fence, `"env"`) {
			t.Errorf(`the README's worked entry carries no env block, so it names neither credential:
%s`, fence)
		}
		if strings.Contains(fence, ":-") {
			t.Errorf(`the README's worked entry carries a DEFAULTED reference, which reaches this collector present and empty:
%s`, fence)
		}
		if strings.Contains(fence, enventry.HistoryDepthVariable) {
			t.Errorf(`the README's worked entry names the selector, which an installer writes only when the installing shell has it set:
%s`, fence)
		}
		for name, class := range enventry.Classes() {
			if class != enventry.ClassSecret {
				continue
			}
			value, ok := entry.Env[name]
			if !ok {
				t.Errorf(`the README's worked entry does not carry %q; both halves are required together, so an entry naming one cannot authenticate:
%s`, name, fence)
				continue
			}
			if want := "${" + name + "}"; value != want {
				t.Errorf("the README's worked entry sets the credential key %q to %q, want the bare "+
					"reference %q: a credential key carries a reference to its own name and nothing "+
					"else", name, value, want)
			}
		}
	})
}

// readmeRow is one claim the README makes, read as substrings of the document
// or of one of its sections.
type readmeRow struct {
	name string
	// section is the heading whose section (up to the next "## ") is searched;
	// empty searches the whole document.
	section string
	// fold lower-cases the searched text first.
	fold    bool
	present []string
	absent  []string
	// line, when set, requires one line of the searched text to carry every one
	// of these substrings.
	line []string
	why  string
}

// TestTheReadmeCarriesWhatItsReadersActOn holds every claim the README makes
// that a consumer plans against or an operator acts on.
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
			"The `id` is the Bitbucket workspace", "no parameter naming a"},
		why: "the history depth is the value most likely to be looked for as a parameter, and " +
			"the collect id being the workspace is why there is no workspace parameter",
	}, {
		name: "the_three_incomplete_classes",
		present: []string{"| refused |", "| rate limited |", "| partial |",
			"A 404 on a listing is a partial read",
			"A 404 on a repository's pipeline definition is not"},
		why: "each outcome an operator reads on a marked collect has a different remedy, and a " +
			"404 on a listing marks a collect while one on the pipeline definition file does not",
	}, {
		name: "parameter_numbers",
		present: []string{
			fmt.Sprintf("| `%s` | %d | %d |", "max_concurrency",
				walk.DefaultConcurrency, walk.ConcurrencyCeiling),
			fmt.Sprintf("unset means %d", walk.DefaultHistoryDepth),
		},
		absent: []string{"| `max_runs` |"},
		why: "an operator plans a collect from the parameter and environment tables, so a number " +
			"they state and the walk does not apply is one a reader acts on and the collector ignores",
	}, {
		name:    "registration",
		present: []string{installentry.FileName, "knowledge collector add"},
		// THE TRAILING SPACE ON THE TOOL NEEDLE IS LOAD-BEARING: every collector
		// tool name in the tree begins with "collect", so without the delimiter
		// "--tool collect" is a PREFIX of "--tool collect_aws" and a copied
		// neighbour's invocation would satisfy it.
		line: []string{"knowledge collector add", "--tool " + installentry.ToolName + " ",
			" " + installentry.FamilyName + " "},
		why: "registration is an entry in collectors.json plus the command that writes it, and " +
			"the invocation has to carry this collector's own tool and family",
	}, {
		name:    "the_two_classes",
		present: []string{"credential", "selector", "writes no provider credential value"},
		why: "the two classes behave differently at install time, and the script writes no " +
			"credential VALUE, only a reference",
	}, {
		name:    "the_file_and_both_scopes",
		present: []string{installentry.FileName, installentry.UserScopePath, installentry.ProjectScopePath},
		why:     "an entry in the right format at a path the reader has to guess is the same failure",
	}, {
		name:    "every_variable",
		present: enventry.Names(),
		why:     "an operator has to know which variables to set",
	}, {
		name:   "no_real_value",
		absent: []string{"/Users/", "/home/", "-----BEGIN", "ATBB", "ATATT", "github_pat_"},
		why:    "a worked example that shipped a real path or token is wrong for every reader at best",
	}, {
		name:   "no_other_serialization",
		fold:   true,
		absent: []string{"```toml", "```yaml", "```yml", "```ini"},
		why:    "the config file is JSON and the loader parses nothing else",
	}, {
		name:    "the_installing_section",
		section: "## Installing it",
		present: []string{"knowledge-contrib", "install script", "writes no provider credential value"},
		why: "the section that tells a reader how to get the binary names the published " +
			"repository, the script, and that the script writes no provider credential value",
	}}

	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			text := doc
			if row.section != "" {
				_, section, ok := strings.Cut(doc, row.section)
				if !ok {
					t.Fatalf("README.md carries no %q section", row.section)
				}
				if end := strings.Index(section, "\n## "); end >= 0 {
					section = section[:end]
				}
				text = section
			}
			if row.fold {
				text = strings.ToLower(text)
			}
			for _, want := range row.present {
				if !strings.Contains(text, want) {
					t.Errorf("the README does not carry %q: %s", want, row.why)
				}
			}
			for _, wrong := range row.absent {
				if strings.Contains(text, wrong) {
					t.Errorf("the README carries %q: %s", wrong, row.why)
				}
			}
			if row.line == nil {
				return
			}
			for line := range strings.SplitSeq(text, "\n") {
				if containsAll(line, row.line) {
					return
				}
			}
			t.Errorf("no line of the README carries all of %q: %s", row.line, row.why)
		})
	}
}

// containsAll reports whether s carries every one of the substrings.
func containsAll(s string, subs []string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}
