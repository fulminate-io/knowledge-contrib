// SPDX-License-Identifier: Apache-2.0

package awswalk

import (
	"os"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// main_test.go — the goroutine-leak gate, and the program mode
// TestTheProgramSendsItsWalkToTheService re-executes this test binary in.
//
// THE GOLEAK ALLOWLIST IS EMPTY, taken from collectortest so this module gets the
// same gate every other collector package has by one line. It matters here
// specifically: the account walk is a bounded-concurrency fan-out over forty
// service walks, and a walk that abandons a goroutine on a cancelled context or
// an erroring service leaks silently — the per-test symptom is nothing at all,
// and the failure lands on whatever runs next.
//
// AN ENTRY ADDED TO THAT ALLOWLIST LATER MUST NAME THE GOROUTINE and say why its
// lifetime legitimately exceeds the test that started it. This package needs
// none.

// programModeEnv switches this test binary into the collector program, its walk
// reading the fixture account.
const programModeEnv = "AWS_COLLECTOR_WALK_PROGRAM_MODE"

func TestMain(m *testing.M) {
	if os.Getenv(programModeEnv) == "1" {
		os.Exit(collectorclient.Main(collectorclient.Spec{Name: "aws", Summary: "AWS resource inventory"},
			newTestCollector(fixtureClients())))
	}
	collectortest.VerifyNoGoroutineLeaks(m)
}
