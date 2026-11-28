// SPDX-License-Identifier: Apache-2.0

package installentry_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/enventry"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/installentry"
)

// installentry_test.go — the worked entry, and the one thing about it that is
// unlike every other collector's.

// TestTheWorkedEntryCarriesTheTokenAsAReferenceAndNeverAsAValue is this
// collector's own row, and it is an assertion about the ENCODED document rather
// than about the Go value: a nil map and an empty one are the same Go value to a
// reader, and only one of them marshals away.
//
// BOTH NAMES IN THIS COLLECTOR'S CLOSURE ARE CREDENTIALS, so the block an
// installer writes carries no literal at all — the primary name references
// itself and the operator's own environment supplies the value at spawn. The two
// shapes this row rules out are the ones that fail silently: a VALUE, which puts
// the credential in a file, and a `${NAME:-}` DEFAULT, which resolves to the
// empty string in a serving process that does not hold the name and hands this
// collector a token that is present and empty.
func TestTheWorkedEntryCarriesTheTokenAsAReferenceAndNeverAsAValue(t *testing.T) {
	rendered, err := installentry.Render()
	if err != nil {
		t.Fatalf("rendering the worked entry: %v", err)
	}
	want := `"` + enventry.PrimaryTokenVariable + `": "${` + enventry.PrimaryTokenVariable + `}"`
	if !strings.Contains(rendered, want) {
		t.Errorf(`the worked entry does not carry %s, so an operator copying it installs a collector with no way to receive its token:
%s`, want, rendered)
	}
	if strings.Contains(rendered, ":-") {
		t.Errorf(`the worked entry carries a DEFAULTED reference, which resolves to the empty string in a serving process that does not hold the name:
%s`, rendered)
	}
	// THE SECOND NAME IS NOT WRITTEN. It is the FALLBACK, consulted only when the
	// primary is unset, so an entry naming both would refuse every collect on a
	// machine holding one of the two.
	if strings.Contains(rendered, enventry.FallbackTokenVariable) {
		t.Errorf(`the worked entry names the fallback variable %q as well as the primary; the two are alternatives, and referencing both demands the operator hold both:
%s`,
			enventry.FallbackTokenVariable, rendered)
	}

	// The known positive for the matcher: the same document DOES carry the keys
	// an entry is required to have, so this is a document with content rather
	// than an empty one.
	for _, want := range []string{`"type"`, `"command"`, `"tool"`, `"behavior"`} {
		if !strings.Contains(rendered, want) {
			t.Errorf("the worked entry does not carry %s:\n%s", want, rendered)
		}
	}
}

// TestTheWorkedEntryIsKeyedByTheFamilyAndNamesTheToolTheBinaryServes pins the
// worked entry's identity to literals: the key it is filed under and the tool,
// transport and command it names. A wrong pair here writes an entry that dials a
// provider which does not answer to it, and the failure surfaces at the
// operator's first collect rather than at install.
func TestTheWorkedEntryIsKeyedByTheFamilyAndNamesTheToolTheBinaryServes(t *testing.T) {
	file := installentry.Worked()
	_, keyed := file.Collectors["github-actions"]
	_, builtIn := file.Collectors["cicd"]
	entry := file.Collectors[installentry.FamilyName]
	for _, row := range []struct {
		holds bool
		why   string
	}{
		{keyed, fmt.Sprintf("the worked entry is not keyed by %q: %v", "github-actions", file.Collectors)},
		// `cicd` is a BUILT-IN graph type: the client refuses to register it, so a
		// collector cannot claim the name however it is spelled. This module names
		// nothing else and attempts nothing else.
		{!builtIn, "the worked entry claims the built-in graph type name"},
		{len(file.Collectors) == 1, fmt.Sprintf("the worked entry declares %d collectors, want 1", len(file.Collectors))},
		{entry.Tool == "collect", fmt.Sprintf("the entry names the tool %q; the binary serves the framework's default, %q",
			entry.Tool, "collect")},
		{entry.Type == "stdio", fmt.Sprintf("the entry's transport is %q, want stdio", entry.Type)},
		{strings.HasSuffix(entry.Command, "knowledge-collector-github-actions"), fmt.Sprintf(
			"the entry's command is %q; the published archive carries a binary called "+
				"knowledge-collector-github-actions, so an operator who installed from a release and "+
				"one who built from source must write the same entry", entry.Command)},
	} {
		if !row.holds {
			t.Error(row.why)
		}
	}
}

// TestTheWorkedEntryDeclaresBehaviorWithItsFieldLists is R2's behavior
// clause: an entry with no block gets syncable true and embeddable FALSE, so a
// graph registered without it is collected and walkable and never embedded.
func TestTheWorkedEntryDeclaresBehaviorWithItsFieldLists(t *testing.T) {
	behavior := installentry.Worked().Collectors[installentry.FamilyName].Behavior
	if behavior == nil {
		t.Fatal("the worked entry carries no behavior block")
	}
	for name, value := range map[string]*bool{
		"syncable":   behavior.Syncable,
		"embeddable": behavior.Embeddable,
	} {
		if value == nil || !*value {
			t.Errorf("the behavior block does not declare %s true", name)
		}
	}
	for name, list := range map[string][]string{
		"embed_fields": behavior.EmbedFields,
		"bm25_fields":  behavior.Bm25Fields,
	} {
		if len(list) == 0 {
			t.Errorf("the behavior block leaves %s empty; nothing defaults it", name)
		}
		for _, field := range list {
			if !slices.Contains(installentry.NodeFieldsThisCollectorPopulates(), field) {
				t.Errorf("%s names %q, which this collector's nodes do not carry", name, field)
			}
		}
	}
}

// TestTheRenderedDocumentKeysItsEntriesUnderCollectors: the loader reads the
// entries from a top-level collectors object, so a rendered document without
// one registers nothing.
func TestTheRenderedDocumentKeysItsEntriesUnderCollectors(t *testing.T) {
	rendered, err := installentry.Render()
	if err != nil {
		t.Fatalf("rendering: %v", err)
	}
	var document map[string]json.RawMessage
	if err := json.Unmarshal([]byte(rendered), &document); err != nil {
		t.Fatalf("decoding the rendered document: %v", err)
	}
	if _, ok := document["collectors"]; !ok {
		t.Errorf("the rendered document has no top-level collectors object: %s", rendered)
	}
}
