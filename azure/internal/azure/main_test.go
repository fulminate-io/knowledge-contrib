// SPDX-License-Identifier: Apache-2.0

package azure

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"

	"github.com/fulminate-io/knowledge-contrib/framework"
	"github.com/fulminate-io/knowledge-contrib/framework/frameworktest"
)

// main_test.go — the goroutine-leak gate, and the CHILD-PROCESS MODE this
// package's process-level tests re-exec into.
//
// WHY A CHILD PROCESS AT ALL. Whether this collector's served tool answers over
// stdin and stdout is a property of a PROCESS rather than of a function, and it
// cannot be observed in the test's own process, whose stdio is the test
// runner's. So the test binary re-execs ITSELF with a controlled environment,
// which is the same shape the client's own provider tests use, and it is a real
// child process for the same reason.
//
// THE GATE HAS AN EMPTY ALLOWLIST. A leaked goroutine does not fail the test
// that leaked it; it fails whatever runs after it, or nothing at all until it
// becomes a resource exhaustion in a long-lived collector. An entry is added
// only when a measured failure names the goroutine and its lifetime is
// justified in writing; none has been needed.

// childModeEnv names the variable that puts a re-exec into a child mode. It is
// read ONLY by the test binary: nothing in the collector reads it, so a
// collector built from this module has no such mode.
const childModeEnv = "AZURE_COLLECTOR_TEST_CHILD_MODE"

// childModeServe is the child mode that serves the collector over stdio, so
// the parent can drive it as a real MCP provider.
const childModeServe = "serve"

func TestMain(m *testing.M) {
	if os.Getenv(childModeEnv) == childModeServe {
		runServeChild()
		return
	}
	frameworktest.VerifyNoGoroutineLeaks(m)
}

// runServeChild serves this collector over stdio with a walk that needs no
// Azure subscription: the subject is the PROCESS and its protocol, not the
// Azure API.
func runServeChild() {
	collector := &Collector{
		newCredential: func(context.Context) (azcore.TokenCredential, error) { return fakeCredential{}, nil },
		buildSubs: func(azcore.TokenCredential, string) []subCollector {
			return []subCollector{staticSub{name: "child-walk", result: childWalkResult()}}
		},
	}
	if err := framework.ServeStdio(context.Background(), collector); err != nil {
		fmt.Fprintf(os.Stderr, "child: %v\n", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// childWalkResult is the walk the serving child performs: one resource and one
// relationship, enough for the parent to tell this provider's answer from an
// empty one.
func childWalkResult() subResult {
	return subResult{
		resources: []resource{{
			id:           vmID,
			name:         "vm1",
			resourceType: rtVM,
			region:       "westeurope",
			metadata:     map[string]string{"vmSize": "Standard_D2s_v3"},
		}},
		edges: []edge{{from: vmID, to: subnetID, relation: edgeUsesSubnet}},
	}
}

// staticSub is a subcollector that returns a fixed result, or a fixed error.
type staticSub struct {
	name   string
	result subResult
	err    error
}

func (s staticSub) Name() string { return s.name }

func (s staticSub) Collect(context.Context) (subResult, error) { return s.result, s.err }

// testBinary resolves this test binary's own path, for the re-execs below.
//
// IT IS os.Executable RATHER THAN os.Args[0], which is the sibling framework
// module's idiom and is the correct one twice over: os.Args[0] is whatever the
// caller typed, which need not be a path at all, and a taint analysis reads it
// as attacker-influenced input to a command.
func testBinary(t *testing.T) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("resolving this test binary: %v", err)
	}
	return self
}
