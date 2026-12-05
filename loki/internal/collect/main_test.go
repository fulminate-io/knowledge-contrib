// SPDX-License-Identifier: Apache-2.0

package collect

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// TestMain installs the collector client's goroutine-leak gate under an EMPTY
// allowlist. This package drives real HTTP requests, which hold goroutines a
// test can leave running.
func TestMain(m *testing.M) { collectortest.VerifyNoGoroutineLeaks(m) }
