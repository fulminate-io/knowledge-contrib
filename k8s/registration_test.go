// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// registration_test.go — R2-c: what this collector's declaration carries into
// its registration, read from the declaration Describe returns.
//
// That the indexing opt-in actually REACHES the index is a different
// observation needing a running client and a drained search arm, and it is the
// live confirmation's row rather than this one.

func TestRegistration_BehaviorDeclaresBothFlagsAndItsFieldLists(t *testing.T) {
	b := (&k8sCollector{}).Describe().Behavior

	// A graph registered without the opt-in is collected, stored and walkable
	// and never enters the text index — the search reads zero and keeps reading
	// zero, which looks like nothing at all rather than like a failure. The
	// embeddable value is the suggestion --help prints; syncable is sent.
	require.NotNil(t, b.Embeddable, "embeddable is declared")
	require.NotNil(t, b.Syncable, "syncable is declared")
	assert.True(t, *b.Embeddable, "embeddable")
	assert.True(t, *b.Syncable, "syncable")

	// The two field lists are what to index. An empty one is not a sensible
	// default: it means the flag is on and nothing is indexed.
	assert.NotEmpty(t, b.Bm25Fields, "bm25_fields")
	assert.NotEmpty(t, b.EmbedFields, "embed_fields")

	assert.Contains(t, b.Bm25Fields, "symbol_name",
		"a workload is searched for by name, so the name must be in the keyword index")
}

// TestRegistration_DeclaresExactlyTheForeignContextTheLinkageShapesNeed.
//
// A DECLARATION IS A REQUEST FOR DATA THE CLIENT WILL COPY IN, so a broad one
// costs the operator's privacy and the collect's size for nothing. Two of the
// four linkage shapes need NO foreign input at all, and nothing is declared for
// them.
func TestRegistration_DeclaresExactlyTheForeignContextTheLinkageShapesNeed(t *testing.T) {
	decls := declaredForeignContext()
	require.Len(t, decls, 2, "two declarations: DEPLOYS and the Azure identity shape")

	for family, d := range decls {
		assert.NotEmpty(t, d.Reason, "every declaration says why it is needed")
		assert.Contains(t, []string{collectorclient.FamilyCode, familyAzure}, family,
			"a declaration names `code` or a REGISTERED graph type; the built-in cloud "+
				"family it used to name no longer exists")
	}

	// The DEPLOYS declaration must ask for the file node's ID and BODY, not
	// only its name: the edge runs FROM the chart file node and the chart name
	// is parsed out of the body, so a declaration carrying names alone could
	// not produce the edge's source endpoint at all.
	deploys, ok := decls[collectorclient.FamilyCode]
	require.True(t, ok, "the DEPLOYS declaration is the code-family entry")
	require.NotEmpty(t, deploys.PathBasenames, "and it is the one narrowed by basename")
	assert.Contains(t, deploys.PathBasenames, "Chart.yaml")
	assert.Contains(t, deploys.NodeFields, "id")
	assert.Contains(t, deploys.NodeFields, "content")

	// The Azure identity declaration is the ONLY provider one, because IRSA and
	// GCP compose their targets from the ServiceAccount's own metadata.
	//
	// AND IT NAMES azure RATHER THAN A CLOUD-WIDE FAMILY, which is the substance
	// of the vocabulary change rather than a rename: the shape resolves against a
	// MANAGED IDENTITY, which the azure collector produces, so a broader
	// declaration would pull in aws and gcp resources no shape reads.
	provider := 0
	for family, d := range decls {
		if family == collectorclient.FamilyCode {
			continue
		}
		provider++
		assert.Equal(t, familyAzure, family,
			"the one provider declaration names the azure graph type")
		assert.Equal(t, []string{azureNodeTypeCloudResource}, d.NodeTypes,
			"and the azure collector's own node type, not a retired cloud-wide one")

		// THE EXTERNAL EXPECTATION, and the only one this module can state
		// without importing another module: the declared type is NOT the family
		// name with a suffix. `azure-resource` is what shipped here, it is a
		// string no collector emits, and it is the shape of a type guessed from
		// the asker's own vocabulary rather than read from the producer's. The
		// cross-module census is what holds the string against the azure
		// module's own constant; this reds on the shape.
		assert.NotContains(t, d.NodeTypes, family+"-resource",
			"the %q entry declares the family name with a suffix rather than a type that "+
				"collector emits; that spelling selected zero nodes and lost every "+
				"WORKLOAD_IDENTITY edge", family)
	}
	assert.Equal(t, 1, provider,
		"only the Azure workload-identity shape reads a foreign provider graph; declaring "+
			"provider context for IRSA or GCP would ask for data no shape uses")

	// NO DECLARATION NAMES A RETIRED FAMILY. The client refuses one by name at
	// BeginCollect, so a run declaring it would fail at its first collect.
	for family := range decls {
		assert.NotContains(t, []string{"cloud", "logs"}, family,
			"the %s family is retired; a declaration naming it is refused at collect time", family)
	}
}
