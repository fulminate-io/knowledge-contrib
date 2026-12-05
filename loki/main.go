// SPDX-License-Identifier: Apache-2.0

// Command knowledge-collector-loki is a knowledge custom collector for Grafana
// Loki. Run against a knowledge client, it registers its graph type and sends
// one collection of the log graph it built from a Loki window, then exits.
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/loki/internal/collect"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "loki", Summary: "Loki log graphs"}, &collect.Collector{}))
}
