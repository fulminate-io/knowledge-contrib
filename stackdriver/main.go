// SPDX-License-Identifier: Apache-2.0

// Command stackdriver is the knowledge collector for Google Cloud Logging,
// formerly Stackdriver. Run against a knowledge client, it registers its graph
// type and sends one collection of a project's log entries as a graph of log
// streams, clustered templates, compressed entry chunks and shared labels, then
// exits.
//
// WHAT IT IS NOT: a second caller of the knowledge client's own log pipeline.
// That pipeline lives under cmd/knowledge/internal and is unimportable from
// here by construction; this module reimplements the produce path so a collector
// is a program an operator can run, read and replace rather than a branch
// inside the daemon. Where a derivation here matches that pipeline's, it matches
// because the EMITTED GRAPH has to reconcile: the ids, the metadata keys and the
// edge types are a contract with whatever reads the graph back.
//
// CREDENTIALS COME ONLY FROM APPLICATION DEFAULT CREDENTIALS. There is no
// service-account path parameter and no inline credential parameter. See
// client.go for what a missing one reports.
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "stackdriver", Summary: "Cloud Logging log graphs"}, New()))
}
