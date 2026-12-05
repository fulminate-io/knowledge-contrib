// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/walk"
)

// describe_test.go — THIS MODULE'S DECLARATION, checked against the properties
// the service's ingest refusal depends on rather than against a literal copy of
// it.

// TestDescribe_TheDeclaredVocabularyIsWellFormed pins the two properties the
// server's ingest refusal depends on: every declared type is a non-empty name,
// and no type is declared twice.
func TestDescribe_TheDeclaredVocabularyIsWellFormed(t *testing.T) {
	decl := (walk.Collector{}).Describe()
	if len(decl.NodeTypes) == 0 {
		t.Fatal("a collector that declares no node type refuses every node it emits at ingest")
	}
	for _, pair := range []struct {
		label string
		types []string
	}{{label: "node", types: decl.NodeTypes}, {label: "edge", types: decl.EdgeTypes}} {
		seen := map[string]struct{}{}
		for _, ty := range pair.types {
			if ty == "" {
				t.Errorf("the declared %s vocabulary carries an empty type name", pair.label)
			}
			if _, dup := seen[ty]; dup {
				t.Errorf("the declared %s vocabulary names %q twice", pair.label, ty)
			}
			seen[ty] = struct{}{}
		}
	}
}
