// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/loki/internal/collect"
)

// describe_test.go — THIS MODULE'S DECLARATION, checked against what the
// service's ingest refusal depends on. That the declaration validates and
// registers is the module's --print-settings row (main_test.go).

// TestDescribe_TheVocabularyIsWellFormed: the declaration names at least one
// node type, since a collector that declares none refuses every node it emits
// at ingest, and no type is empty or declared twice.
func TestDescribe_TheVocabularyIsWellFormed(t *testing.T) {
	decl := (&collect.Collector{}).Describe()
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
