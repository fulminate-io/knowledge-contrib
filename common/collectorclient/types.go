// SPDX-License-Identifier: Apache-2.0

// Package collectorclient runs a knowledge collector as a program: it reads
// the client's address and the graph's token from flags or the environment,
// registers the collector's graph type with the knowledge client's
// CollectorService, sends one collection of the collector's walk and exits
// with a status saying whether the collection was accepted.
//
// A collector implements [Collector] and its main is one call:
//
//	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "slack", Summary: "..."}, walk.Collector{}))
//
// The service's contract is cmd/collectors/proto/knowledge/v1/collector.proto;
// this package's knowledge/v1 bindings are generated from it.
//
// Every string a run sends is valid UTF-8: each string of a row (every node and
// edge field, every metadata key and value), each id named for removal, the
// incomplete reason, the graph type and name, the version, the scope and the
// declaration's strings are sent with each byte that is not part of valid
// UTF-8 written as the four characters \xNN (the byte in lowercase hex), and
// valid text sent unchanged. A collector puts provider text in a row or a
// reason as it read it, cut wherever it likes; it needs no escaping of its
// own. The same text always escapes the same way, so an escaped id still meets
// the edges that name it. Text that already holds a backslash sequence such as
// \xe9 is sent as it is, so the escape is not reversible in general.
package collectorclient

// Result is one walk's output. Complete has no usable zero value: see
// [Completeness].
//
// RemoveNodeIDs names nodes of the graph the walk asserts are gone. The
// service removes each one the graph holds, with every edge from it and to it,
// whether the result is complete or not, and counts an id the graph does not
// hold. A result naming an empty id, or the id of one of its own Nodes, is
// refused before anything is sent.
type Result struct {
	Nodes         []Node
	Edges         []Edge
	RemoveNodeIDs []string
	Complete      Completeness
}

// Node is one node a walk produced. Each field is sent as the
// CollectorNode field of the same name. The service stamps created, updated
// and tombstoned times itself; anything beyond the typed fields rides in
// Metadata.
type Node struct {
	ID          string            `json:"id"`
	Type        string            `json:"type"`
	SymbolName  string            `json:"symbol_name,omitempty"`
	FilePath    string            `json:"file_path,omitempty"`
	Language    string            `json:"language,omitempty"`
	StartLine   int               `json:"start_line,omitempty"`
	EndLine     int               `json:"end_line,omitempty"`
	Content     string            `json:"content,omitempty"`
	Signature   string            `json:"signature,omitempty"`
	Summary     string            `json:"summary,omitempty"`
	Description string            `json:"description,omitempty"`
	Source      string            `json:"source,omitempty"`
	Status      string            `json:"status,omitempty"`
	Keywords    string            `json:"keywords,omitempty"`
	IsExported  bool              `json:"is_exported,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// Edge is one edge a walk produced. Endpoints are referenced by node id. Each
// field is sent as the CollectorEdge field of the same name.
//
// An edge with neither SourceGraph nor TargetGraph set is an edge of this
// collection's own graph, and its endpoints are stored as given. An edge
// setting TargetGraph names the graph type ToID lives in; one setting
// SourceGraph names the graph type FromID lives in; the client resolves that
// endpoint in that graph type and links the edge into the linkage graph. The
// service refuses an edge setting both.
type Edge struct {
	FromID     string  `json:"from_id"`
	ToID       string  `json:"to_id"`
	Type       string  `json:"type"`
	Weight     float64 `json:"weight,omitempty"`
	Confidence float64 `json:"confidence,omitempty"`
	Method     string  `json:"method,omitempty"`
	Evidence   string  `json:"evidence,omitempty"`

	// SourceGraph is the graph type FromID lives in ("code", or a registered
	// custom graph type), never a graph name. Empty for an in-graph edge.
	SourceGraph string `json:"source_graph,omitempty"`

	// TargetGraph is the graph type ToID lives in ("logs", or a registered
	// custom graph type), never a graph name. Empty for an in-graph edge.
	TargetGraph string `json:"target_graph,omitempty"`
}

// Completeness is a walk's assertion about whether it enumerated the whole
// source. Build it with [Complete] or [Incomplete]; its zero value is not an
// assertion, and a result carrying it is refused before anything is sent.
//
// A complete collection lets the client remove the rows of the graph it did
// not carry; an incomplete one removes nothing but the nodes its
// RemoveNodeIDs names.
type Completeness struct {
	// asserted is true on a value built by Complete or Incomplete.
	asserted bool
	complete bool
	reason   string
}

// Complete asserts that this walk enumerated the whole source.
func Complete() Completeness {
	return Completeness{asserted: true, complete: true}
}

// Incomplete asserts that this walk did not enumerate the whole source, and
// carries the reason, which is sent as the collection's incomplete_reason. An
// empty reason is refused before anything is sent.
func Incomplete(reason string) Completeness {
	return Completeness{asserted: true, complete: false, reason: reason}
}

// IsComplete reports the assertion this value carries. It is meaningful only on
// an asserted value; see [Completeness.IsAsserted].
func (c Completeness) IsComplete() bool { return c.complete }

// IsAsserted reports whether this value was built by [Complete] or
// [Incomplete] rather than left as the zero value.
func (c Completeness) IsAsserted() bool { return c.asserted }

// Reason is the reason an incomplete walk carries, and is empty on a complete
// one.
func (c Completeness) Reason() string { return c.reason }
