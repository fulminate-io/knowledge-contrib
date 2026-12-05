// SPDX-License-Identifier: Apache-2.0

// Command github-actions is a knowledge collector for GitHub Actions. Run
// against a knowledge client, it registers its graph type and sends one
// collection of the Actions CI/CD resources of the GitHub organization its
// --graph-name names, then exits.
//
// It reads its GitHub token from GITHUB_TOKEN, falling back to GH_TOKEN, and
// takes none on its command line. Every call it makes to GitHub is a list.
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/ghclients"
	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/walk"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "github-actions", Summary: "GitHub Actions runs"}, walk.Collector{API: ghclients.API}))
}
