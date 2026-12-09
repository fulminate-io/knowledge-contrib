// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"maps"
	"slices"
)

// FamilyCode is the graph type of the code graph, the one family a collector
// can declare that is not a registered custom graph type.
const FamilyCode = "code"

// FamilyOwn names the graph type the run collects into, the collector's name
// or the type --graph-type gives, as a family of a declaration's Context and
// of the ForeignContext the walk receives. Register asks for that type's
// context, and the walk receives BeginCollect's answer for it under FamilyOwn.
// It is no graph type's name: the client refuses a family holding ':'.
const FamilyOwn = ":own"

// ForeignContext is the context a walk receives: the slices of the client's
// other graphs this collector's declaration asks for, keyed by graph type, as
// BeginCollect answered them, and the slices of the run's own graph type
// keyed FamilyOwn when the declaration asks for them under FamilyOwn.
//
// A declared family is always present, even when the client held no graph of
// that type: its value is an empty slice rather than a missing key. A missing
// key means the declaration did not ask for that family.
type ForeignContext map[string][]ForeignGraph

// ForeignGraph is one graph's slice. GraphName is always carried, even where
// the declaration asks for no nodes.
type ForeignGraph struct {
	GraphName string        `json:"graph_name"`
	Nodes     []ForeignNode `json:"nodes"`
	Edges     []ForeignEdge `json:"edges"`
}

// ForeignNode is one node of a slice, carrying the declared fields. A field the
// declaration did not ask for is its zero value.
type ForeignNode struct {
	ID         string            `json:"id,omitempty"`
	Type       string            `json:"type,omitempty"`
	SymbolName string            `json:"symbol_name,omitempty"`
	FilePath   string            `json:"file_path,omitempty"`
	Content    string            `json:"content,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

// ForeignEdge is one edge of a slice. Endpoints are node ids in the same graph.
type ForeignEdge struct {
	FromID string `json:"from_id,omitempty"`
	ToID   string `json:"to_id,omitempty"`
}

// IsEmpty reports whether this context carries no family at all, which is what
// a collector that declares no context receives.
func (f ForeignContext) IsEmpty() bool { return len(f) == 0 }

// Graphs returns the slice under one family name, nil when the family was not
// declared. An empty declared family also iterates zero times; a caller that
// must tell the two apart indexes the map with the two-value form.
func (f ForeignContext) Graphs(family string) []ForeignGraph { return f[family] }

// Families returns every family name present, sorted.
func (f ForeignContext) Families() []string { return slices.Sorted(maps.Keys(f)) }

// Except returns every family's graphs except those named, flattened, in
// sorted family order.
func (f ForeignContext) Except(families ...string) []ForeignGraph {
	var out []ForeignGraph
	for _, name := range f.Families() {
		if slices.Contains(families, name) {
			continue
		}
		out = append(out, f[name]...)
	}
	return out
}
