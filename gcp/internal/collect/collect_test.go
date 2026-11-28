// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/collect"
	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpgraph"
)

// collect_test.go — the three arms every one of the forty enumerations shares,
// asserted once at the seam they share rather than forty times.

func okConverter(_ string, item string) (gcpgraph.Result, error) {
	return gcpgraph.Result{Resources: []gcpgraph.Resource{
		{ID: item, ResourceType: gcpgraph.ResourceTypeDisk, Name: item},
	}}, nil
}

// How Run classifies what the lister returned, the empty page and the denial
// arm among them, is one table in denied_test.go,
// TestRunClassifiesEveryListOutcome.

// A malformed API value ERRORS rather than emitting a partial node. A node with
// an id and nothing else is indistinguishable from a resource that genuinely has
// no detail, so the walk says so instead.
func TestSubcollectorReturnsAConverterError(t *testing.T) {
	sub := collect.New("test-enum",
		func(context.Context, string) ([]string, error) { return []string{"a", "bad"}, nil },
		func(_ string, item string) (gcpgraph.Result, error) {
			if item == "bad" {
				return gcpgraph.Result{}, errors.New("no name in the response")
			}
			return okConverter("", item)
		})
	_, err := sub.Run(t.Context(), "proj-a")
	if err == nil {
		t.Fatal("a malformed item was skipped silently")
	}
	if !strings.Contains(err.Error(), "item 1") {
		t.Errorf("error %q does not locate the item it could not convert", err)
	}
}
