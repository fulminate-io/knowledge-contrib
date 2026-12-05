// SPDX-License-Identifier: Apache-2.0

package logpipe

import (
	"bytes"
	"encoding/base64"
	"testing"
	"time"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

// graph_test.go — the seven type strings, the three edge DIRECTIONS, and the
// chunk's compressed content.
//
// A declaration table proves its rows agree with each other and nothing more,
// so each block below is paired with an assertion over a graph the pipeline
// actually built: the vocabulary is checked against what AssembleGraph emitted,
// not against a second copy of the constants.

// TestVocabularyLiterals pins the exact strings. Nothing in this module
// compiles against the client's own vocabulary, so a typo here produces a graph
// that validates and reads as an unrelated shape.
func TestVocabularyLiterals(t *testing.T) {
	for name, got := range map[string]string{
		"node template": NodeLogTemplate,
		"node stream":   NodeLogStream,
		"node chunk":    NodeLogChunk,
		"node label":    NodeLogLabel,
		"node proxy":    NodeProxy,
		"edge contains": EdgeContains,
		"edge belongs":  EdgeBelongsTo,
		"edge label":    EdgeHasLabel,
		"edge emitted":  EdgeEmittedBy,
		"edge correl":   EdgeCorrelatesWith,
	} {
		want := map[string]string{
			"node template": "log-template",
			"node stream":   "log-stream",
			"node chunk":    "log-chunk",
			"node label":    "log-label",
			"node proxy":    "proxy",
			"edge contains": "CONTAINS",
			"edge belongs":  "BELONGS_TO",
			"edge label":    "HAS_LABEL",
			"edge emitted":  "EMITTED_BY",
			"edge correl":   "CORRELATES_WITH",
		}[name]
		if got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
}

// buildFixtureGraph is the shared fixture: two pods of one container in one
// namespace, two templates, spanning one window.
func buildFixtureGraph(t *testing.T) Result {
	t.Helper()
	base := time.Date(2026, 9, 7, 10, 0, 0, 0, time.UTC)
	labelsA := map[string]string{"container": "api", "container_pod": "api-1", "namespace": "dev"}
	labelsB := map[string]string{"container": "api", "container_pod": "api-2", "namespace": "dev"}
	entries := []Entry{
		{Timestamp: base, Message: "connection to database failed for alpha", Labels: labelsA},
		{Timestamp: base.Add(time.Second), Message: "connection to database failed for beta", Labels: labelsA},
		{Timestamp: base.Add(2 * time.Second), Message: "request served in good time", Labels: labelsB},
	}
	res, err := Build(entries, Options{ChunkWindow: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestEmittedGraphUsesOnlyTheDeclaredVocabulary is the pairing that stops the
// table above from being a self-check.
func TestEmittedGraphUsesOnlyTheDeclaredVocabulary(t *testing.T) {
	res := buildFixtureGraph(t)

	nodeTypes := map[string]bool{}
	for _, n := range res.Nodes {
		nodeTypes[n.Type] = true
	}
	for _, want := range []string{NodeLogTemplate, NodeLogStream, NodeLogChunk, NodeLogLabel} {
		if !nodeTypes[want] {
			t.Errorf("the emitted graph carries no %q node; the four are the no-cloud parity floor", want)
		}
		delete(nodeTypes, want)
	}
	if len(nodeTypes) != 0 {
		t.Errorf("the emitted graph carries node types outside the vocabulary: %v", nodeTypes)
	}

	edgeTypes := map[string]bool{}
	for _, e := range res.Edges {
		edgeTypes[e.Type] = true
	}
	for _, want := range []string{EdgeContains, EdgeBelongsTo, EdgeHasLabel} {
		if !edgeTypes[want] {
			t.Errorf("the emitted graph carries no %q edge", want)
		}
		delete(edgeTypes, want)
	}
	if len(edgeTypes) != 0 {
		t.Errorf("the emitted graph carries edge types outside the no-cloud floor: %v", edgeTypes)
	}
}

// TestEdgeDirections pins the two that run backwards from the node order a
// reader would guess.
func TestEdgeDirections(t *testing.T) {
	res := buildFixtureGraph(t)
	byType := map[string][]collectorclient.Edge{}
	for _, e := range res.Edges {
		byType[e.Type] = append(byType[e.Type], e)
	}
	typeOf := map[string]string{}
	for _, n := range res.Nodes {
		typeOf[n.ID] = n.Type
	}

	for _, tc := range []struct{ edge, from, to string }{
		{EdgeBelongsTo, NodeLogChunk, NodeLogStream},
		{EdgeContains, NodeLogTemplate, NodeLogChunk},
		{EdgeHasLabel, NodeLogStream, NodeLogLabel},
	} {
		edges := byType[tc.edge]
		if len(edges) == 0 {
			t.Fatalf("no %s edge was emitted", tc.edge)
		}
		for _, e := range edges {
			if typeOf[e.FromID] != tc.from || typeOf[e.ToID] != tc.to {
				t.Fatalf("%s runs %s -> %s; it runs %s -> %s",
					tc.edge, typeOf[e.FromID], typeOf[e.ToID], tc.from, tc.to)
			}
		}
	}
}

// TestChunkContentIsTheBase64OfTheCompressedFrame: a chunk node's Content is the
// standard base64 of the chunk's zstd frame and decodes back to that frame byte
// for byte, and its content_encoding metadata names the encoding.
func TestChunkContentIsTheBase64OfTheCompressedFrame(t *testing.T) {
	res := buildFixtureGraph(t)
	node, ok := firstNodeOfType(res.Nodes, NodeLogChunk)
	if !ok {
		t.Fatal("no chunk node was emitted")
	}
	if node.SymbolName != "" {
		t.Fatalf("the chunk node carries the symbol name %q; a chunk has no readable name", node.SymbolName)
	}
	if got, want := node.Metadata["content_encoding"], "base64+zstd"; got != want {
		t.Errorf("the chunk node's content_encoding is %q, want %q", got, want)
	}
	var chunk *Chunk
	for _, c := range res.Chunks {
		if c.ID == node.ID {
			chunk = c
		}
	}
	if chunk == nil || len(chunk.CompressedData) == 0 {
		t.Fatalf("no chunk with a compressed frame has the node's id %s", node.ID)
	}
	decoded, err := base64.StdEncoding.DecodeString(node.Content)
	if err != nil {
		t.Fatalf("the chunk node's content is not standard base64: %v", err)
	}
	if !bytes.Equal(decoded, chunk.CompressedData) {
		t.Fatal("the chunk node's content does not decode to the chunk's compressed frame")
	}
	if _, err := decompressBytes(decoded); err != nil {
		t.Fatalf("the decoded content is not a zstd frame: %v", err)
	}
}

func firstNodeOfType(nodes []collectorclient.Node, nodeType string) (collectorclient.Node, bool) {
	for _, n := range nodes {
		if n.Type == nodeType {
			return n, true
		}
	}
	return collectorclient.Node{}, false
}
