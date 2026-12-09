// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ForeignFamilyDeclaration is what a collector declares it needs from one
// graph family. It is sent as one CollectorContextRequest of the registration's
// settings.
//
// A family declared with no node types yields the graph names and no nodes.
type ForeignFamilyDeclaration struct {
	// NodeTypes selects which node types enter the slice, by exact string
	// equality against the producing collector's node type. Empty means no
	// nodes, unless AllNodeTypes is set.
	NodeTypes []string `json:"node_types,omitempty"`
	// AllNodeTypes selects every node of the family, whatever its type. The
	// client refuses it beside a non-empty NodeTypes.
	AllNodeTypes bool `json:"all_node_types,omitempty"`
	// NodeFields names the typed node fields carried on each node, any of id,
	// type, symbol_name, file_path and content. The client refuses EdgeFields
	// without id here.
	NodeFields []string `json:"node_fields,omitempty"`
	// MetadataKeys names the metadata keys carried on each node.
	MetadataKeys []string `json:"metadata_keys,omitempty"`
	// EdgeFields names the edge fields carried on each edge, any of from_id and
	// to_id. Empty means no edges.
	EdgeFields []string `json:"edge_fields,omitempty"`
	// PathBasenames narrows the code family's nodes to those whose file path has
	// one of these basenames. The client refuses it on any other family.
	PathBasenames []string `json:"path_basenames,omitempty"`
	// Reason records why the collector needs the family. It is not sent.
	Reason string `json:"-"`
}

// ForeignContextDeclaration is a collector's whole context declaration, keyed
// by graph family: "code", a registered custom graph type, or FamilyOwn for
// the graph type the run collects into. The client refuses at BeginCollect a
// family it cannot supply, naming it.
type ForeignContextDeclaration map[string]ForeignFamilyDeclaration

// Families returns the declared family names, sorted.
func (d ForeignContextDeclaration) Families() []string {
	out := make([]string, 0, len(d))
	for family := range d {
		out = append(out, family)
	}
	slices.Sort(out)
	return out
}

// Declaration is what a collector is: the behavior it suggests for its graph,
// the node and edge types it emits and the context it needs. Register sends it
// as the graph's settings.
type Declaration struct {
	// Behavior is the graph-level behavior. Both booleans must be set.
	Behavior BehaviorDeclaration `json:"behavior"`
	// NodeTypeOverrides is the per-node-type behavior, keyed by node type.
	NodeTypeOverrides map[string]NodeTypeOverrideDeclaration `json:"node_type_overrides,omitempty"`
	// NodeTypes is every node type this collector emits. The service refuses a
	// node of a type the registration does not list.
	NodeTypes []string `json:"node_types"`
	// EdgeTypes is every edge type this collector emits; an empty slice for a
	// collector that emits no edges.
	EdgeTypes []string `json:"edge_types"`
	// Context is the context this collector needs, keyed by graph family.
	Context ForeignContextDeclaration `json:"context,omitempty"`
}

// BehaviorDeclaration is the graph-level behavior. The two booleans are
// pointers so a declared false is distinguishable from an omitted one, which
// [Declaration] refuses.
type BehaviorDeclaration struct {
	// Embeddable is the collector's suggestion. It is not sent: the graph is
	// registered embeddable only when the person passes --embeddable, and --help
	// prints the suggestion.
	Embeddable *bool `json:"embeddable"`
	// Syncable is sent as declared.
	Syncable *bool `json:"syncable"`
	// EmbedFields and Bm25Fields name the node fields and metadata keys each
	// text is composed from, in order. Empty means the client's defaults.
	EmbedFields []string `json:"embed_fields,omitempty"`
	Bm25Fields  []string `json:"bm25_fields,omitempty"`
}

// NodeTypeOverrideDeclaration is one node type's override of the graph-level
// behavior. An unset field inherits the graph's.
type NodeTypeOverrideDeclaration struct {
	Embeddable  *bool    `json:"embeddable,omitempty"`
	EmbedFields []string `json:"embed_fields,omitempty"`
	Bm25Fields  []string `json:"bm25_fields,omitempty"`
}

// validate refuses a declaration with an unset behavior boolean, a nil type
// list, or a blank or repeated type name, naming what is wrong.
func (d Declaration) validate() error {
	if d.Behavior.Embeddable == nil || d.Behavior.Syncable == nil {
		return errors.New("the declaration's behavior must set embeddable and syncable explicitly")
	}
	if d.NodeTypes == nil {
		return errors.New("the declaration names no node_types; declare every node type this collector emits, " +
			"or an empty slice to declare that it emits none")
	}
	if d.EdgeTypes == nil {
		return errors.New("the declaration names no edge_types; declare every edge type this collector emits, or an empty slice")
	}
	for _, pair := range []struct {
		label string
		types []string
	}{{"node_types", d.NodeTypes}, {"edge_types", d.EdgeTypes}} {
		seen := make(map[string]struct{}, len(pair.types))
		for _, t := range pair.types {
			if strings.TrimSpace(t) == "" {
				return fmt.Errorf("the declaration's %s carries an empty type name", pair.label)
			}
			if _, dup := seen[t]; dup {
				return fmt.Errorf("the declaration's %s names %q twice", pair.label, t)
			}
			seen[t] = struct{}{}
		}
	}
	return nil
}
