// SPDX-License-Identifier: Apache-2.0

// Command gcp is a knowledge collector for Google Cloud. Run against a
// knowledge client, it registers its graph type and sends one collection of the
// resources of the project named in its params and their relationships, then
// exits.
//
// It authenticates only through Application Default Credentials, read from its
// own environment, and takes no credential on its command line. Every call it
// makes to Google Cloud is a read.
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpclients"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/walk"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "gcp", Summary: "GCP resource inventory"}, walk.Collector{Enumerations: gcpclients.Enumerations}))
}
