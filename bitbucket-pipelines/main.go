// SPDX-License-Identifier: Apache-2.0

// Command bitbucket-pipelines is a knowledge collector for Bitbucket Pipelines.
// Run against a knowledge client, it registers its graph type and sends one
// collection of the Pipelines CI/CD resources of the Bitbucket workspace
// --graph-name names, then exits.
//
// IT READS AND NEVER WRITES. Every call it makes to Bitbucket is a GET, and it
// holds no operation that could change anything in a workspace.
//
// IT AUTHENTICATES ONLY FROM ITS ENVIRONMENT: the Bitbucket username and app
// password are read from BITBUCKET_USERNAME and BITBUCKET_APP_PASSWORD, and no
// flag or param carries either.
//
// IT STORES NO VARIABLE VALUE. The variables it enumerates reach the graph as a
// key, a scope and a secured flag; the decoder declares no field for a value.
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/walk"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "bitbucket-pipelines", Summary: "Bitbucket Pipelines runs"}, walk.Collector{}))
}
