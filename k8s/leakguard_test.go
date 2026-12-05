// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// leakguard_test.go — LEAK-a: the package-level goroutine-leak gate, and the
// switch that runs this test binary as the collector program.
//
// THE PER-TEST SYMPTOM IS NOTHING AT ALL, which is why this has to be a
// package-level gate rather than an assertion someone remembers to write: a
// leaked goroutine does not fail the test that leaked it, it fails whatever
// runs after it, or nothing at all until the leak becomes a resource
// exhaustion in a long-lived collector process.
//
// THIS MODULE HOLDS client-go REST transports and an exec credential plugin
// that spawns a child process on the person's behalf. Each outlives the call
// that started it if it is not closed.
//
// THE ALLOWLIST IS EMPTY. A collector needing an entry names the goroutine and
// says why its lifetime legitimately exceeds the test that started it. This
// module needs no entry: nothing in its closure starts a goroutine from an init.
func TestMain(m *testing.M) {
	// The program arm comes first and exits with the program's status, so a
	// child run as the collector runs neither the suite nor the leak gate.
	if os.Getenv(programModeEnv) == "1" {
		os.Exit(runAsProgram())
	}
	collectortest.VerifyNoGoroutineLeaks(m)
}
