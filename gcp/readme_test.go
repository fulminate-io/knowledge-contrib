// SPDX-License-Identifier: Apache-2.0

//go:build policing

package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/enventry"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/installentry"
)

// readme_test.go — THE DOCUMENTATION GATE, asserted against what the CONSUMER
// reads.
//
// THE MISTAKE THIS FILE REPLACES. The first version asserted that the README
// contained its own generator's output. That is an identity check: it proves the
// document and the generator agree and says nothing about whether either is what
// the client parses — and neither was. The document was in one serialization and
// the loader reads another, at a path the document never named, and the test
// passed.
//
// So the entry in the README is now EXTRACTED and DECODED through
// installentry.Decode, which refuses an unknown key as the loader does, over
// this module's own declaration of the loader's entry shape; the assertions are
// against key names written out rather than produced by the code under test.
// What this cannot prove is that the client's loader reads the same shape; no
// test here runs that loader over this README.

func readme(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("reading README.md: %v", err)
	}
	return string(raw)
}

// jsonFence extracts the first fenced JSON block from the document, which is the
// worked config entry an operator copies.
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
// the family, serves stdio, names a tool and the command the published archive
// carries, declares its behavior with field lists this collector's nodes carry,
// and declares exactly the environment names the credential chain reads.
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
	if entry.Tool == "" {
		t.Error("the worked entry names no tool, so the daemon would not know what to call")
	}
	if entry.Command == "" {
		t.Error("the worked entry names no command")
	}

	// THE COMMAND IS THE ONE THE PUBLISHED ARCHIVE CARRIES, and this compares
	// the README against the code rather than against a second literal. The
	// release publishes one archive per collector per platform, each holding a
	// binary called knowledge-collector-<collector>, so an operator who
	// installed from a release and one who built from source write the same
	// entry.
	if entry.Command != installentry.Worked("linux").Collectors[installentry.FamilyName].Command {
		t.Errorf("the README's worked command is %q and the collector's own entry names %q; "+
			"an operator copying the README would name a binary the release does not publish",
			entry.Command, installentry.Worked("linux").Collectors[installentry.FamilyName].Command)
	}

	// R2's behavior clause, asserted on the SHIPPED artifact rather than on the
	// generator.
	t.Run("Behavior", func(t *testing.T) {
		behavior := entry.Behavior
		if behavior == nil {
			t.Fatal("the README's worked entry carries no behavior block, so an operator who copies " +
				"it declares nothing and the two field lists stay empty")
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

	// The environment names are read from the README, not from the generator.
	t.Run("Environment", func(t *testing.T) {
		env := entry.Env
		for _, name := range enventry.Names("linux") {
			if _, ok := env[name]; !ok {
				t.Errorf("the README's entry does not declare %q, which the credential chain reads", name)
			}
		}
		// Nothing EXTRA either: a name an operator declares expecting it to do
		// something, and which nothing reads, is its own small lie.
		for name := range env {
			if !slices.Contains(enventry.Names("linux"), name) {
				t.Errorf("the README's entry declares %q, which is not in the computed set", name)
			}
		}
		// The deliberate omissions are absent from the SHIPPED document.
		for omitted := range enventry.DeliberatelyOmitted {
			if _, present := env[omitted]; present {
				t.Errorf("the README's entry declares %q, which is deliberately omitted", omitted)
			}
		}
		// The other target's one differing name is named in prose.
		if !strings.Contains(doc, "APPDATA") {
			t.Error("the README does not tell a Windows operator which name replaces HOME")
		}
	})
}

// TestTheReadmeNamesTheFileAndBothScopes checks the phrases the README must
// carry and must not carry, in the whole document or in its "Installing it"
// section, and its add invocation. It names the config file and both scopes,
// since an entry at a path the reader has to guess is the same failure as an
// entry in the wrong format, and the `knowledge collector add` verb; it carries
// no real path or token; it documents no serialization but JSON, the only one
// the loader parses; and its installing section points at the published
// repository and its install script. One add line carries this collector's own
// tool and family.
//
// The length floor is the known positive: a missing README fails the read, and a
// truncated one fails the floor rather than the phrase checks below.
func TestTheReadmeNamesTheFileAndBothScopes(t *testing.T) {
	doc := readme(t)
	if len(doc) < 1000 {
		t.Fatalf("README.md is %d bytes, too short to be this module's documentation; "+
			"the assertions below would pass or fail for the wrong reason", len(doc))
	}
	const heading = "## Installing it"
	_, section, ok := strings.Cut(doc, heading)
	if !ok {
		t.Fatalf("README.md carries no %q section; that section is where a reader is told how to get the binary", heading)
	}
	if end := strings.Index(section, "\n## "); end >= 0 {
		section = section[:end]
	}
	const (
		verb        = "knowledge collector add"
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
		{"the README", doc, "collectors.json", true, "and registration IS that file: a reader who has built the binary has nowhere to put it"},
		{"the README", doc, verb, true, "the command an operator reaches for first"},
		{"the README", doc, "/Users/", false, realValue},
		{"the README", doc, "/home/", false, realValue},
		{"the README", doc, "-----BEGIN", false, realValue},
		{"the README", doc, "AIza", false, realValue},
		{"the README", strings.ToLower(doc), "```toml", false, onlyJSON},
		{"the README", strings.ToLower(doc), "```yaml", false, onlyJSON},
		{"the README", strings.ToLower(doc), "```yml", false, onlyJSON},
		{"the README", strings.ToLower(doc), "```ini", false, onlyJSON},
		{"the " + heading + " section", section, "knowledge-contrib", true, published},
		{"the " + heading + " section", section, "install script", true, published},
	} {
		if strings.Contains(row.text, row.needle) != row.present {
			verbWord := "does not mention"
			if !row.present {
				verbWord = "contains"
			}
			t.Errorf("%s %s %q, %s", row.scope, verbWord, row.needle, row.why)
		}
	}

	// The invocation has to be THIS collector's, not a copied neighbour's: the
	// family name and the tool name are what a reader types, and a wrong pair
	// writes an entry that dials a provider which does not answer to it.
	const (
		family = "gcp"
		tool   = "collect"
	)
	var found bool
	for line := range strings.SplitSeq(doc, "\n") {
		if !strings.Contains(line, verb) {
			continue
		}
		// The trailing space on the tool needle keeps "--tool collect" from
		// matching as a prefix of a neighbour's "--tool collect_aws".
		if strings.Contains(line, "--tool "+tool+" ") && strings.Contains(line, " "+family+" ") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("no `%s` line in README.md carries both this collector's tool (--tool %s) and its family "+
			"name (%s). A copied neighbour's invocation registers the wrong provider under the wrong family",
			verb, tool, family)
	}
}
