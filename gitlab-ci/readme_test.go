// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/enventry"
	"github.com/fulminate-io/knowledge-contrib/gitlab-ci/internal/installentry"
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

// TestTheReadmeEntryDecodesWithItsBehaviorAndTokenReference is the assertion
// the whole file exists for: the thing an operator copies is a document the
// loader can read, not merely one this module can generate. The fence is decoded
// once and its three parts are checked: the entry itself, its behavior block,
// and its env block.
func TestTheReadmeEntryDecodesWithItsBehaviorAndTokenReference(t *testing.T) {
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
	// code rather than against a second literal. The release publishes one archive
	// per collector per platform, each holding a binary called
	// knowledge-collector-<collector>, so an operator who installed from a release
	// and one who built from source write the same entry.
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

	// Its closure is three names: two credentials, of which the entry carries the
	// primary as a bare reference to its own name, and one selector, written out
	// as a host. The three wrong shapes are ruled out separately because each
	// fails differently: a credential VALUE puts the secret in a file; a
	// `${NAME:-}` default resolves to the empty string in a serving process that
	// lacks the name, which this collector reports as a missing token; and
	// referencing BOTH token names demands two variables to authenticate once.
	// That the prose names both token names is a row of
	// TestTheReadmeCarriesWhatItsReadersActOn.
	t.Run("selector_and_token_by_reference", func(t *testing.T) {
		if !strings.Contains(fence, `"env"`) {
			t.Errorf(`the README's worked entry carries no env block; this collector's selector is the one thing about its entry a reader cannot guess:
%s`, fence)
		}
		if !strings.Contains(fence, enventry.BaseURLVariable) {
			t.Errorf("the env block does not name %q", enventry.BaseURLVariable)
		}
		want := fmt.Sprintf("%q: %q", enventry.PrimaryTokenVariable,
			"${"+enventry.PrimaryTokenVariable+"}")
		if !strings.Contains(fence, want) {
			t.Errorf(`the README's worked entry does not carry %s, so an operator copying it installs a collector with no way to receive its token:
%s`, want, fence)
		}
		if strings.Contains(fence, ":-") {
			t.Errorf(`the README's worked entry carries a DEFAULTED reference, which arrives at this collector present and empty:
%s`, fence)
		}
		if strings.Contains(fence, enventry.FallbackTokenVariable) {
			t.Errorf(`the README's worked entry names the fallback %q beside the primary; the two are alternatives:
%s`, enventry.FallbackTokenVariable, fence)
		}
		// AND NO CREDENTIAL KEY HOLDS ANYTHING BUT A REFERENCE TO ITS OWN NAME,
		// checked on the DECODED block rather than by string search: a value is a
		// value whatever it looks like.
		for key, value := range entry.Env {
			if enventry.Classes()[key] != enventry.ClassSecret {
				continue
			}
			if value != "${"+key+"}" {
				t.Errorf("the README's worked entry sets the credential key %q to %q; a credential key "+
					"carries a reference to its own name and nothing else", key, value)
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
	why     string
}

// TestTheReadmeCarriesWhatItsReadersActOn holds every claim the README makes
// that an operator acts on. IT PINS MEANING RATHER THAN WORDING: the installing
// section must mention the published repository and the script, in whatever
// sentence.
func TestTheReadmeCarriesWhatItsReadersActOn(t *testing.T) {
	doc := readme(t)
	rows := []readmeRow{{
		name:    "the_file_and_both_scopes",
		present: []string{installentry.FileName, installentry.UserScopePath, installentry.ProjectScopePath},
		why:     "an entry in the right format at a path the reader has to guess is the same failure",
	}, {
		name:    "the_registration_mechanism",
		present: []string{"collectors.json", "knowledge collector add"},
		why: "a reader is told the config file the entry goes in and the command that writes it, so " +
			"they need not write JSON by hand",
	}, {
		name:    "both_token_names",
		present: enventry.TokenNames(),
		why:     "an operator has to know which variable to set",
	}, {
		name:   "no_real_value",
		absent: []string{"/Users/", "/home/", "-----BEGIN", "glpat-", "gldt-"},
		why:    "a worked example that shipped a real path or token is wrong for every reader at best",
	}, {
		name:   "no_other_serialization",
		fold:   true,
		absent: []string{"```toml", "```yaml", "```yml", "```ini"},
		why:    "the config file is JSON and the loader parses nothing else",
	}, {
		name:    "the_installing_section",
		section: "## Installing it",
		present: []string{"knowledge-contrib", "install script", "writes no provider credential value", "selector"},
		why: "the section that tells a reader how to get the binary names the published repository " +
			"and the script, says the script writes no provider credential value, and names the " +
			"instance selector, the one key the script DOES write for this collector",
	}, {
		name:    "the_family_is_not_the_bare_provider_name",
		present: []string{"not `gitlab`"},
		why: "the shorter name is held by a compiled-in collector, and a reader who corrected the " +
			"family in their own entry would get a post-collect step written for another provider",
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
		})
	}
}
