// SPDX-License-Identifier: Apache-2.0

// Command cloudwatch is the AWS CloudWatch Logs knowledge collector. Run against
// a knowledge client, it registers its graph type and sends one collection of
// the log graph it built from the log groups it read with the AWS default
// credential chain, then exits.
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "cloudwatch", Summary: "CloudWatch log graphs"}, New()))
}
