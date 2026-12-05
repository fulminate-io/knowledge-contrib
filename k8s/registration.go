// SPDX-License-Identifier: Apache-2.0

package main

import "github.com/fulminate-io/knowledge-contrib/common/collectorclient"

// registration.go — THE BEHAVIOR AND THE FOREIGN CONTEXT THIS COLLECTOR'S
// REGISTRATION CARRIES, read by Describe and sent as its graph's settings.
//
// THE BEHAVIOR NAMES ITS FIELDS. A graph registered without the indexing opt-in
// is collected, stored and walkable but never enters the text index, so the
// fields to index are named rather than left to a default.

// behavior is the indexing opt-in this collector's graph needs.
type behavior struct {
	Embeddable bool
	Syncable   bool
	// The two field lists name WHAT to index: keyword search reads a node's
	// symbol name and its body, and the embedding reads its summary.
	BM25Fields  []string
	EmbedFields []string
}

// declaredBehavior is the opt-in this collector's registration carries.
func declaredBehavior() behavior {
	return behavior{
		Embeddable:  true,
		Syncable:    true,
		BM25Fields:  []string{"symbol_name", "content"},
		EmbedFields: []string{"summary"},
	}
}

// azureNodeTypeCloudResource is the node type the AZURE collector emits, spelled
// here because that module is a separate Go module this one cannot import.
//
// IT IS DELIBERATELY NOT nodeTypeCloudResource, THIS COLLECTOR'S OWN CONSTANT,
// even though the two strings are equal today. They are facts about different
// collectors: one is what this walk writes, the other is what the azure walk
// writes and what this declaration must ask for. Sharing the constant would make
// an azure-side rename invisible here — the declaration would keep naming this
// collector's own spelling and keep selecting nothing.
//
// The azure collector emits ONE node type and puts the Azure resource kind in
// the `resource_type` metadata key; the client's fill filters by exact string
// equality, so a declaration naming any other type selects zero nodes,
// cloudIdentitiesByClientID indexes an empty set, and no WORKLOAD_IDENTITY edge
// to azure is emitted.
const azureNodeTypeCloudResource = "cloud-resource"

// declaredForeignContext is the foreign-graph context this collector declares it
// needs, keyed by graph family.
//
// IT IS A DECLARATION, NOT A REQUEST FOR ACCESS. The collector never reads
// another graph; the client fills exactly what is declared here into the
// context BeginCollect answers, and anything undeclared is never supplied.
//
// THE TWO ENTRIES ARE EXACTLY THE INPUTS THE FOUR LINKAGE SHAPES NEED, and no
// more — see linkage.go. Two of the four shapes need nothing at all.
//
// THE FAMILY IS THE MAP KEY AND THE REASON IS NOT SENT. The reason each entry
// carries stays on the value for a reviewer and for the census, tagged
// `json:"-"` on the shared type.
func declaredForeignContext() collectorclient.ForeignContextDeclaration {
	return collectorclient.ForeignContextDeclaration{
		collectorclient.FamilyCode: {
			NodeTypes: []string{"file"},
			// The file node's ID AND PATH AND BODY, not its name: the DEPLOYS edge
			// runs FROM the chart file node and the chart name is parsed out of the
			// body, so a declaration carrying names alone could not produce the
			// edge's source endpoint at all.
			NodeFields:    []string{"id", "file_path", "content"},
			PathBasenames: []string{"Chart.yaml", "Chart.yml"},
			Reason: "DEPLOYS: the chart name is parsed out of the file BODY and the edge " +
				"is emitted FROM the file node's id, so the name alone is not enough.",
		},
		familyAzure: {
			NodeTypes:    []string{azureNodeTypeCloudResource},
			NodeFields:   []string{"id"},
			MetadataKeys: []string{"client_id"},
			Reason: "WORKLOAD_IDENTITY (Azure only): an azure.workload.identity/client-id " +
				"annotation is a bare UUID that names nothing on its own. It names the " +
				"AZURE family specifically — the shape it resolves against is a managed " +
				"identity — rather than a cloud-wide family, which no longer exists: the " +
				"client supplies registered graph types, and the azure collector is the one " +
				"that produces managed identities. The IRSA and GCP shapes need no foreign " +
				"context and none is declared for them.",
		},
	}
}
