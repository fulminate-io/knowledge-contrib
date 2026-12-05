// SPDX-License-Identifier: Apache-2.0

// Command notion is a knowledge collector for Notion. Run against a knowledge
// client, it registers its graph type and sends one collection of the pages
// with their block text, the databases and data sources with their entries,
// and the unresolved comments it read through the Notion API with the token in
// NOTION_API_KEY, then exits.
//
// Every call it makes to Notion is a read (a data source query and a search
// are POSTs that read).
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/notion/internal/walk"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "notion", Summary: "Notion pages, databases and comments"}, walk.Collector{}))
}
