// SPDX-License-Identifier: Apache-2.0

// Command aws is the AWS collector. Run against a knowledge client, it
// registers its graph type and sends one collection of an AWS account's
// resources and the relationships among them, as cloud-resource nodes carrying
// a resource_type, then exits.
//
// CREDENTIALS COME FROM THE AWS DEFAULT CHAIN and this program takes none of its
// own: no flag and no file of its own carries an AWS credential. The chain reads
// this process's environment and the shared config and credentials files, as
// the AWS CLI does.
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/aws/internal/awswalk"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "aws", Summary: "AWS resource inventory"}, awswalk.New()))
}
