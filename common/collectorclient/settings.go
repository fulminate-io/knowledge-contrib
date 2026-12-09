// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"

	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
)

// settingsOf is the registration settings of declaration d for a run that
// collects into graphType: behavior.syncable and the field lists as declared,
// behavior.embeddable true when embeddable is and unset otherwise, the
// node-type overrides field for field, the vocabulary, and one context request
// per declared family, FamilyOwn's under graphType. It refuses an invalid
// declaration, and one that declares both FamilyOwn and graphType.
func settingsOf(d Declaration, embeddable bool, graphType string) (*knowledgev1.CollectorGraphSettings, error) {
	if err := d.validate(); err != nil {
		return nil, err
	}
	if _, own := d.Context[FamilyOwn]; own {
		if _, named := d.Context[graphType]; named {
			return nil, fmt.Errorf("it asks for the context of graph type %q twice, as FamilyOwn, the graph type this run "+
				"collects into, and by name; run with a --graph-type it does not name", graphType)
		}
	}
	behavior := &knowledgev1.CollectorBehavior{
		Syncable:    d.Behavior.Syncable,
		EmbedFields: d.Behavior.EmbedFields,
		Bm25Fields:  d.Behavior.Bm25Fields,
	}
	if embeddable {
		behavior.Embeddable = new(true)
	}
	s := &knowledgev1.CollectorGraphSettings{
		Behavior: behavior,
		Vocabulary: &knowledgev1.CollectorVocabulary{
			NodeTypes: d.NodeTypes,
			EdgeTypes: d.EdgeTypes,
		},
	}
	if len(d.NodeTypeOverrides) > 0 {
		s.NodeTypes = make(map[string]*knowledgev1.CollectorNodeTypeBehavior, len(d.NodeTypeOverrides))
		for nodeType, o := range d.NodeTypeOverrides {
			s.NodeTypes[nodeType] = &knowledgev1.CollectorNodeTypeBehavior{
				Embeddable:  o.Embeddable,
				EmbedFields: o.EmbedFields,
				Bm25Fields:  o.Bm25Fields,
			}
		}
	}
	if len(d.Context) > 0 {
		s.Context = make(map[string]*knowledgev1.CollectorContextRequest, len(d.Context))
		for family, f := range d.Context {
			if family == FamilyOwn {
				family = graphType
			}
			s.Context[family] = &knowledgev1.CollectorContextRequest{
				NodeTypes:     f.NodeTypes,
				AllNodeTypes:  f.AllNodeTypes,
				NodeFields:    f.NodeFields,
				MetadataKeys:  f.MetadataKeys,
				EdgeFields:    f.EdgeFields,
				PathBasenames: f.PathBasenames,
			}
		}
	}
	return s, nil
}

// settingsFromFile decodes raw, the protobuf JSON of CollectorGraphSettings,
// refusing an unknown field by name. For declaration d naming FamilyOwn it
// refuses settings whose context request for graphType, the graph type the
// run collects into, is absent, naming the graph types they ask for, or does
// not ask for every node type (or for all node types), node field, metadata
// key and edge field d's FamilyOwn request asks for, nor for all node types
// when that request does, naming each one missing.
func settingsFromFile(raw []byte, d Declaration, graphType string) (*knowledgev1.CollectorGraphSettings, error) {
	s := &knowledgev1.CollectorGraphSettings{}
	if err := protojson.Unmarshal(raw, s); err != nil {
		return nil, fmt.Errorf("the settings file is not the protobuf JSON of CollectorGraphSettings: %w", err)
	}
	own, declared := d.Context[FamilyOwn]
	if !declared {
		return s, nil
	}
	req, ok := s.GetContext()[graphType]
	if !ok {
		asked := "no graph type's context"
		if len(s.GetContext()) > 0 {
			asked = fmt.Sprintf("the context of graph types %q", slices.Sorted(maps.Keys(s.GetContext())))
		}
		return nil, fmt.Errorf("the settings file asks for %s and not for that of %q, the graph type this run collects into, "+
			"whose nodes the collector reads; register the settings --print-settings --graph-type %s prints", asked, graphType, graphType)
	}
	var missing []string
	if own.AllNodeTypes && !req.GetAllNodeTypes() {
		missing = append(missing, "all node types")
	}
	for _, want := range []struct {
		what           string
		declared, asks []string
		asksAll        bool
	}{
		{what: "node type", declared: own.NodeTypes, asks: req.GetNodeTypes(), asksAll: req.GetAllNodeTypes()},
		{what: "node field", declared: own.NodeFields, asks: req.GetNodeFields()},
		{what: "metadata key", declared: own.MetadataKeys, asks: req.GetMetadataKeys()},
		{what: "edge field", declared: own.EdgeFields, asks: req.GetEdgeFields()},
	} {
		for _, v := range want.declared {
			if !want.asksAll && !slices.Contains(want.asks, v) {
				missing = append(missing, fmt.Sprintf("%s %q", want.what, v))
			}
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("the settings file's context request for %q, the graph type this run collects into, does not ask for %s, "+
			"which the collector reads from its nodes; register the settings --print-settings --graph-type %s prints, or a request that asks for them",
			graphType, strings.Join(missing, ", "), graphType)
	}
	return s, nil
}
