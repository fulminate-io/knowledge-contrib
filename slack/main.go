// SPDX-License-Identifier: Apache-2.0

// Command slack is a knowledge collector for Slack. Run against a knowledge
// client, it registers its graph type and sends one collection of the
// channels, messages, thread replies and posting users it read through the
// Slack Web API with the token in SLACK_TOKEN, then exits.
//
// Every call it makes to Slack is a read.
package main

import (
	"os"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"

	"github.com/fulminate-io/knowledge-contrib/slack/internal/walk"
)

func main() {
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "slack", Summary: "Slack channels, threads and message searches"}, walk.Collector{}))
}
