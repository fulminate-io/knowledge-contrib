// SPDX-License-Identifier: Apache-2.0

package awswalk

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/framework/frameworktest"
)

// main_test.go — the goroutine-leak gate.
//
// THE GOLEAK ALLOWLIST IS EMPTY, taken from frameworktest so this module gets the
// same gate every other package in the workspace has by one line. It matters here
// specifically: the account walk is a bounded-concurrency fan-out over forty
// service walks, and a walk that abandons a goroutine on a cancelled context or
// an erroring service leaks silently — the per-test symptom is nothing at all,
// and the failure lands on whatever runs next or on a long-lived collector
// process weeks later.
//
// AN ENTRY ADDED TO THAT ALLOWLIST LATER MUST NAME THE GOROUTINE and say why its
// lifetime legitimately exceeds the test that started it. This package needs
// none.

func TestMain(m *testing.M) {
	frameworktest.VerifyNoGoroutineLeaks(m)
}
