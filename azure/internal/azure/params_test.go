// SPDX-License-Identifier: Apache-2.0

package azure

import (
	"context"
	"strings"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"

	"github.com/fulminate-io/knowledge-contrib/framework"
)

// params_test.go — this module's own half of the tool's input, asserted where
// it is actually enforced: on a call over the wire, before the walk runs.

// TestParams_SubscriptionOverrideReachesTheWalk. The key is declared because
// the walk reads it, and this is the row that shows it does.
func TestParams_SubscriptionOverrideReachesTheWalk(t *testing.T) {
	var walked string
	c := &Collector{
		newCredential: func(context.Context) (azcore.TokenCredential, error) { return fakeCredential{}, nil },
		buildSubs: func(_ azcore.TokenCredential, subscriptionID string) []subCollector {
			walked = subscriptionID
			return []subCollector{staticSub{name: "azure-vms"}}
		},
		lookupEnv: func(string) (string, bool) { return "", false },
	}
	if _, err := c.Walk(context.Background(), "from-the-id", Params{SubscriptionID: "from-the-params"}, framework.ForeignContext{}); err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if walked != "from-the-params" {
		t.Errorf("the walk ran against %q; the params key the schema declares was ignored", walked)
	}

	// The control: with no override, the collect id is what is walked.
	if _, err := c.Walk(context.Background(), "from-the-id", Params{}, framework.ForeignContext{}); err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if walked != "from-the-id" {
		t.Errorf("with no override the walk ran against %q rather than the collect id", walked)
	}
}

// TestToolSpec_NamesTheDefaultToolAndDescribesItself. The name is what a config
// entry's `tool` field defaults to, so a collector serving anything else would
// need every operator to override it.
func TestToolSpec_NamesTheDefaultToolAndDescribesItself(t *testing.T) {
	spec := New().Tool()
	if spec.Name != framework.DefaultToolName {
		t.Errorf("the served tool is named %q rather than %q", spec.Name, framework.DefaultToolName)
	}
	if !strings.Contains(strings.ToLower(spec.Description), "azure") {
		t.Errorf("the tool's description does not say what it walks: %q", spec.Description)
	}
}
