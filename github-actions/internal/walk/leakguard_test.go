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
// THE ALLOWLIST IS EMPTY and stays that way unless a specific goroutine is named
// with the reason its lifetime legitimately exceeds the test that started it.
// This module's own fan-out has no such goroutine: it closes its work channel and
// waits, on every path including cancellation.
func TestMain(m *testing.M) {
	// The program arm comes first and exits with the program's status, so a
	// child run as the collector runs neither the suite nor the leak gate.
	if mode := os.Getenv(programModeEnv); mode != "" {
		os.Exit(runAsProgram(mode))
	}
	collectortest.VerifyNoGoroutineLeaks(m)
}
