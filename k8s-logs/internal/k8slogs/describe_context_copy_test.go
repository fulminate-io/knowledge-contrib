// SPDX-License-Identifier: Apache-2.0

package k8slogs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDescribedForeignContext_MatchesTheClientsCheckedInCopy compares the
// foreign-graph context Describe renders with testdata/k8s-logs-context.json,
// the document the client's collectorconfig package loads through its own
// testdata symlink to this file. A change to the render, or to the document,
// without the other fails here.
func TestDescribedForeignContext_MatchesTheClientsCheckedInCopy(t *testing.T) {
	rendered, err := json.Marshal((&Collector{}).Describe().Context)
	require.NoError(t, err)
	checkedIn, err := os.ReadFile(filepath.Join("testdata", "k8s-logs-context.json"))
	require.NoError(t, err)
	assert.JSONEq(t, string(checkedIn), string(rendered),
		"the rendered context and the document the client loads must be the same document")
}
