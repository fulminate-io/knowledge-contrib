// SPDX-License-Identifier: Apache-2.0

// Command hubspot is a knowledge collector for HubSpot. Run against a
// knowledge client, it registers its graph type and sends one collection of
// the companies, contacts, deals, tickets, list members and CRM search hits it
// was given, with every record associated with them, one hop, read through the
// HubSpot API with the token in HUBSPOT_ACCESS_TOKEN, then exits.
//
// Every call it makes to HubSpot is a read (batch reads and searches are POSTs
// that read).
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/hubspot/internal/walk"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "hubspot", Summary: "HubSpot CRM records and their associations"}, walk.Collector{}))
}
