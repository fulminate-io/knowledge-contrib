// SPDX-License-Identifier: Apache-2.0

package k8slogs

import (
	"slices"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/k8s-logs/internal/logpipe"
)

// describe_test.go — THIS MODULE'S DECLARATION, checked against what the
// service's ingest and indexing depend on. That the declaration validates and
// registers is the module's --print-settings row (stdio_test.go).

// TestDescribe_TheVocabularyIsWellFormed: the declaration names at least one
// node type, since a collector that declares none refuses every node it emits
// at ingest, and no type is empty or declared twice.
func TestDescribe_TheVocabularyIsWellFormed(t *testing.T) {
	decl := (&Collector{}).Describe()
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

// TestBehaviorDeclaresBothAndExcludesChunkContent. Embeddable gates the
// vectors; syncable gates SYNC, which is a separate mechanism the search fields
// do not reach. Neither graph-wide field list names `content`, and the
// log-chunk override turns embedding off and keyword-indexes no content: a
// chunk's content is encoded compressed bytes.
func TestBehaviorDeclaresBothAndExcludesChunkContent(t *testing.T) {
	decl := (&Collector{}).Describe()
	b := decl.Behavior
	for name, got := range map[string]*bool{"syncable": b.Syncable, "embeddable": b.Embeddable} {
		if got == nil || !*got {
			t.Errorf("behavior.%s is %v; without it the graph is collected and then never "+
				"enters the index or the sync path", name, got)
		}
	}
	for name, fields := range map[string][]string{"bm25_fields": b.Bm25Fields, "embed_fields": b.EmbedFields} {
		if len(fields) == 0 {
			t.Errorf("behavior.%s is empty", name)
		}
		if slices.Contains(fields, "content") {
			t.Errorf("behavior.%s names `content` graph-wide. A chunk node's content is the encoded "+
				"COMPRESSED payload, so naming it here embeds and indexes compressed bytes for the graph's "+
				"largest node type", name)
		}
	}
	chunk, ok := decl.NodeTypeOverrides[logpipe.NodeLogChunk]
	if !ok {
		t.Fatal("the declaration carries no log-chunk override; a chunk carries no readable text at all")
	}
	if chunk.Embeddable == nil || *chunk.Embeddable {
		t.Error("the log-chunk override does not turn embedding off")
	}
	if slices.Contains(chunk.Bm25Fields, "content") {
		t.Error("the log-chunk override still indexes content")
	}
}
