// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/enventry"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/ghgraph"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/installentry"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/walk"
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

// TestTheReadmeEntryDecodesThroughTheLoadersOwnShape is the assertion the whole
// file exists for: the thing an operator copies is a document the loader can
// read, not merely one this module can generate. The decoded entry is keyed by
// the family, serves stdio, names the tool and the command the published archive
// carries, declares its behavior with field lists this collector's nodes carry,
// and carries the primary token as a reference to itself and no value.
func TestTheReadmeEntryDecodesThroughTheLoadersOwnShape(t *testing.T) {
	doc := readme(t)
	fence := jsonFence(t, doc)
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

	t.Run("Behavior", func(t *testing.T) {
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

	// Both names in the token's closure are credentials, so the entry carries the
	// primary name REFERENCING ITSELF and no value anywhere. Each wrong shape is
	// ruled out separately: a value puts the credential in a file; a `${NAME:-}`
	// default resolves to the empty string in a serving process that lacks the
	// name; and referencing BOTH names demands two variables to authenticate once.
	t.Run("TokenReference", func(t *testing.T) {
		if !strings.Contains(fence, `"env"`) {
			t.Errorf(`the README's worked entry carries no env block, so an operator copying it installs a collector with no way to receive its token:
%s`, fence)
		}
		want := fmt.Sprintf("%q: %q", enventry.PrimaryTokenVariable,
			"${"+enventry.PrimaryTokenVariable+"}")
		if !strings.Contains(fence, want) {
			t.Errorf("the README's worked entry does not carry %s:\n%s", want, fence)
		}
		if strings.Contains(fence, ":-") {
			t.Errorf(`the README's worked entry carries a DEFAULTED reference, which arrives at this collector present and empty:
%s`, fence)
		}
		if strings.Contains(fence, enventry.FallbackTokenVariable) {
			t.Errorf(`the README's worked entry names the fallback %q beside the primary; the two are alternatives:
%s`, enventry.FallbackTokenVariable, fence)
		}
		for _, name := range enventry.Names() {
			// THE PROSE NAMES BOTH, which is the known positive for the assertion
			// above: a document that mentioned neither would pass it while leaving
			// an operator with no idea what to set.
			if !strings.Contains(doc, name) {
				t.Errorf("the README never names %q, so an operator does not know which variable to "+
					"set", name)
			}
		}
		// AND NO CREDENTIAL KEY HOLDS ANYTHING BUT A REFERENCE TO ITS OWN NAME,
		// checked on the DECODED block rather than by string search.
		for key, value := range entry.Env {
			if !enventry.IsDeclared(key) {
				continue
			}
			if value != "${"+key+"}" {
				t.Errorf("the README's worked entry sets the credential key %q to %q; a credential key "+
					"carries a reference to its own name and nothing else", key, value)
			}
		}
	})
}

// TestTheReadmeNamesTheFileAndBothScopes checks the phrases the README must
// carry and must not carry, in the whole document or in its "Installing it"
// section. It names the config file and both scopes, since an entry at a path
// the reader has to guess is the same failure as an entry in the wrong format;
// it carries no real path or token; it documents no serialization but JSON, the
// only one the loader parses; and its installing section points at the published
// repository and its install script, and says the script writes no provider
// credential value. The section rows pin meaning rather than wording.
func TestTheReadmeNamesTheFileAndBothScopes(t *testing.T) {
	doc := readme(t)
	const heading = "## Installing it"
	_, section, ok := strings.Cut(doc, heading)
	if !ok {
		t.Fatalf("README.md carries no %q section; that section is where a reader is told how to "+
			"get the binary", heading)
	}
	if end := strings.Index(section, "\n## "); end >= 0 {
		section = section[:end]
	}
	const (
		whereItGoes = "so an operator cannot know where the entry goes"
		realValue   = "which looks like a real value rather than a placeholder"
		onlyJSON    = "the config file is JSON and the loader parses nothing else"
		published   = "so it does not tell a reader where the released binaries live or how to get one"
	)
	for _, row := range []struct {
		scope, text string
		needle      string
		present     bool
		why         string
	}{
		{"the README", doc, installentry.FileName, true, whereItGoes},
		{"the README", doc, installentry.UserScopePath, true, whereItGoes},
		{"the README", doc, installentry.ProjectScopePath, true, whereItGoes},
		{"the README", doc, "/Users/", false, realValue},
		{"the README", doc, "/home/", false, realValue},
		{"the README", doc, "-----BEGIN", false, realValue},
		{"the README", doc, "ghp_", false, realValue},
		{"the README", doc, "github_pat_", false, realValue},
		{"the README", strings.ToLower(doc), "```toml", false, onlyJSON},
		{"the README", strings.ToLower(doc), "```yaml", false, onlyJSON},
		{"the README", strings.ToLower(doc), "```yml", false, onlyJSON},
		{"the README", strings.ToLower(doc), "```ini", false, onlyJSON},
		{"the " + heading + " section", section, "knowledge-contrib", true, published},
		{"the " + heading + " section", section, "install script", true, published},
		{"the " + heading + " section", section, "writes no provider credential value", true,
			"which is the one thing about this collector's installation that differs from every other's"},
	} {
		if strings.Contains(row.text, row.needle) != row.present {
			verb := "does not mention"
			if !row.present {
				verb = "contains"
			}
			t.Errorf("%s %s %q, %s", row.scope, verb, row.needle, row.why)
		}
	}
}

// TestTheReadmeNamesEveryDeclaredKindAndRelationship closes the prose half of the
// vocabulary, which nothing compared to anything.
//
// THE EXPECTATION IS DERIVED FROM THE VOCABULARY RATHER THAN WRITTEN OUT. A list
// of kinds and edge types retyped here would go stale on the same change the
// README does, and on the same day; reading the declared vocabulary means a class
// added to the collector and not to the document is a red, which is the direction
// that matters. Nothing in this row pins HOW MANY there are: a count in prose is
// a second copy of the list that can disagree with it silently, and the two count
// words this module's README used to carry were both wrong the moment a class was
// added.
//
// WHAT IT CANNOT PROVE is that the sentence about a class is TRUE. That is a
// reader's job and a reviewer's; what it proves is that the document has not
// simply stopped mentioning something the collector produces.
func TestTheReadmeNamesEveryDeclaredKindAndRelationship(t *testing.T) {
	doc := readme(t)

	// THE KIND HALF MATCHES THE TABLE ROW, NOT THE WORD. Every kind but one is an
	// ordinary English word this document uses many times over — `repository`
	// twenty-three times, `environment` twenty-two — so a substring search was
	// satisfied by prose that says nothing about the vocabulary. Measured on this
	// tree: deleting the whole `user` table row AND the section describing the
	// people left the row green, because the word survived elsewhere.
	//
	// The row is the carrier because it is what a reader consults: a kind in the
	// first cell of a table row is the document DESCRIBING that kind, and a kind
	// mentioned in a sentence is not.
	for _, kind := range ghgraph.ResourceTypes() {
		row := regexp.MustCompile(`(?m)^\| ` + regexp.QuoteMeta(kind) + ` \|`)
		if !row.MatchString(doc) {
			t.Errorf("the README's kind table carries no row for %q, which this collector emits "+
				"and a consumer queries on. A mention in a sentence is not the table an operator "+
				"reads to find out what the graph contains.", kind)
		}
	}
	for _, edgeType := range ghgraph.EdgeTypes() {
		if !strings.Contains(doc, edgeType) {
			t.Errorf("the README never names the relationship %q, which this collector emits",
				edgeType)
		}
	}

	// THE KNOWN POSITIVE for the matcher: a relationship this collector declares
	// and does NOT emit is named too, as an absence the document states on
	// purpose. Without it a matcher that found every string in any document would
	// pass this row unchanged.
	if !strings.Contains(doc, ghgraph.EdgeRunsIn) {
		t.Errorf("the README never names %q, whose deliberate absence is a documented property "+
			"of this collector", ghgraph.EdgeRunsIn)
	}
	// AND NO COUNT WORD STANDS IN FOR THE LIST. These are the two the document
	// carried, each a second copy of a list it sits beside.
	for _, stale := range []string{"eleven resource kinds", "Six relationship types"} {
		if strings.Contains(doc, stale) {
			t.Errorf("the README carries %q. A count of a list the collector decides is a copy of "+
				"that list which nothing keeps true; name the classes instead", stale)
		}
	}
}

// TestTheReadmeCapTableCarriesTheRealDefaults closes the prose half of the same
// property the collect package pins as literals.
//
// THE TABLE IS OPERATOR-FACING AND NOTHING COMPARED IT TO ANYTHING. A reader
// plans a collect from those two numbers, and they were free to disagree with
// the code: measured on this tree, changing both defaults left every package
// green and the table silently false. So the document is read and the numbers in
// it are compared against the constants the walk actually applies — which is the
// one direction that has to hold, since the collect package separately pins
// those constants to the parity literals.
func TestTheReadmeCapTableCarriesTheRealDefaults(t *testing.T) {
	doc := readme(t)
	for _, row := range []struct {
		parameter string
		value     int
	}{
		{parameter: "max_runs", value: collect.DefaultMaxRuns},
		{parameter: "max_deployments", value: collect.DefaultMaxDeployments},
	} {
		// The row as the table writes it: the parameter in backticks, then the
		// default, then the ceiling.
		want := fmt.Sprintf("| `%s` | %d | %d |", row.parameter, row.value, walk.CapCeiling)
		if !strings.Contains(doc, want) {
			t.Errorf("the README's parameter table carries no row %q. An operator plans a collect "+
				"from that table, so a default it states and the walk does not apply is a number "+
				"a reader acts on and the collector ignores", want)
		}
	}

	// THE KNOWN POSITIVE for the matcher: a row this collector does NOT document
	// must be absent, so an assertion that passed against any document would not
	// pass here.
	if strings.Contains(doc, "| `max_runners` |") {
		t.Error("the README documents a parameter this collector does not take")
	}
}
