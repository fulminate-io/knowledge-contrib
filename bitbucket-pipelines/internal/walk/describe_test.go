// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/walk"
)

// describe_test.go — THIS MODULE'S DECLARATION, as the settings the program
// registers.

// TestDescribe_IsServable runs the program with --print-settings, which
// validates the declaration and prints the settings a run would register: it
// exits 0, and the printed vocabulary is the declared one.
func TestDescribe_IsServable(t *testing.T) {
	got := runProgram(t, nil, "--print-settings")
	if got.code != 0 {
		t.Fatalf("--print-settings exited %d; this collector's declaration must be valid: %s", got.code, got.stderr)
	}
	settings := &knowledgev1.CollectorGraphSettings{}
	if err := protojson.Unmarshal([]byte(got.stdout), settings); err != nil {
		t.Fatalf("decoding the printed settings: %v\n%s", err, got.stdout)
	}
	decl := walk.Collector{}.Describe()
	if nodeTypes := settings.GetVocabulary().GetNodeTypes(); !slices.Equal(nodeTypes, decl.NodeTypes) {
		t.Errorf("the registered node types are %v, want the declared %v", nodeTypes, decl.NodeTypes)
	}
	if edgeTypes := settings.GetVocabulary().GetEdgeTypes(); !slices.Equal(edgeTypes, decl.EdgeTypes) {
		t.Errorf("the registered edge types are %v, want the declared %v", edgeTypes, decl.EdgeTypes)
	}
}
