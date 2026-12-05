// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"os"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// leakguard_test.go — the goroutine-leak gate for the one package in this module
// that starts goroutines, and the switch that runs this test binary as the
// collector program.
//
// THE PER-TEST SYMPTOM OF A LEAK IS NOTHING AT ALL, which is why this is a
// package-level gate rather than an assertion someone remembers to write: a
// leaked worker does not fail the test that leaked it. It fails whatever runs
// after it, or nothing at all until a long-lived collector process exhausts
// something in production.
//
// THIS MODULE'S FAN-OUT HAS A CANCELLATION ARM, and that arm is what this gate
// exists for: a walk cancelled mid-flight closes its work channel and waits, on
// every path, so no worker is left blocked on a channel nobody will write to.
// The walk suite cancels a walk mid-flight in the same run, so the gate has
// something to catch.
//
// THE ALLOWLIST IS EMPTY and stays that way unless a specific goroutine is named
// with the reason its lifetime legitimately exceeds the test that started it.
func TestMain(m *testing.M) {
	// THE PROGRAM ARM COMES FIRST AND NEVER RETURNS: a child started with
	// programModeEnv set runs the collector program and exits with its status.
	if os.Getenv(programModeEnv) == "1" {
		os.Exit(runAsProgram())
	}
	collectortest.VerifyNoGoroutineLeaks(m)
}
