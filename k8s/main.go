// SPDX-License-Identifier: Apache-2.0

// Command k8s is a Kubernetes collector for the knowledge graph. Run against a
// knowledge client, it registers its graph type and sends one collection of a
// cluster's objects and the relationships between them, then exits.
//
// It reads a cluster and never writes to one: every API call it makes is a
// list.
//
// CREDENTIALS COME FROM THE ENVIRONMENT, NOT FROM THE PARAMS. The params name
// at most a kubeconfig context; the credential is resolved by the standard
// Kubernetes rules from the environment the program runs in. See README.md and
// client.go.
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "k8s", Summary: "Kubernetes resource inventory"}, &k8sCollector{sources: defaultCredentialSources()}))
}
