// SPDX-License-Identifier: Apache-2.0

// Command azure is the knowledge collector for an Azure subscription. Run
// against a knowledge client, it registers its graph type and sends one
// collection of the subscription's resources and the relationships between
// them, then exits.
//
// Credentials come from the Azure default credential chain, which reads this
// process's environment and the sign-in of the Azure CLI, Azure Developer CLI
// and Azure PowerShell; see README.md.
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/azure/internal/azure"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "azure", Summary: "Azure resource inventory"}, azure.New()))
}
