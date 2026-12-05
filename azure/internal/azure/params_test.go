// SPDX-License-Identifier: Apache-2.0

package azure

import (
	"context"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

// params_test.go — this module's params, observed to reach the walk.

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
	}
	if _, err := c.Walk(context.Background(), "from-the-id", Params{SubscriptionID: "from-the-params"}, collectorclient.ForeignContext{}); err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if walked != "from-the-params" {
		t.Errorf("the walk ran against %q; the params key it declares was ignored", walked)
	}

	// The control: with no override, the graph name is what is walked.
	if _, err := c.Walk(context.Background(), "from-the-id", Params{}, collectorclient.ForeignContext{}); err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if walked != "from-the-id" {
		t.Errorf("with no override the walk ran against %q rather than the graph name", walked)
	}
}
