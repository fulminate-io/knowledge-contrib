// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protojson"

	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
)

// settingsOf is the registration settings of declaration d: behavior.syncable
// and the field lists as declared, behavior.embeddable true when embeddable is
// and unset otherwise, the node-type overrides field for field, the vocabulary,
// and one context request per declared family. It refuses an invalid
// declaration.
func settingsOf(d Declaration, embeddable bool) (*knowledgev1.CollectorGraphSettings, error) {
	if err := d.validate(); err != nil {
		return nil, err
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
// refusing an unknown field by name.
func settingsFromFile(raw []byte) (*knowledgev1.CollectorGraphSettings, error) {
	s := &knowledgev1.CollectorGraphSettings{}
	if err := protojson.Unmarshal(raw, s); err != nil {
		return nil, fmt.Errorf("the settings file is not the protobuf JSON of CollectorGraphSettings: %w", err)
	}
	return s, nil
}
