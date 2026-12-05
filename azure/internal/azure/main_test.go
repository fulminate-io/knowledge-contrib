// SPDX-License-Identifier: Apache-2.0

package azure

import (
	"context"
	"os"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// main_test.go — the goroutine-leak gate, and the CHILD-PROCESS MODES this
// package's program tests re-exec into.
//
// WHY A CHILD PROCESS AT ALL. Whether this collector's program registers its
// graph, sends its walk and exits with the right status is a property of a
// PROCESS rather than of a function: collectorclient.Main reads os.Args and the
// process environment and ends in os.Exit. So the test binary re-execs ITSELF
// with a controlled environment and runs the program there.
//
// THE GATE HAS AN EMPTY ALLOWLIST. A leaked goroutine does not fail the test
// that leaked it; it fails whatever runs after it. An entry is added only when a
// measured failure names the goroutine and its lifetime is justified in writing;
// none has been needed.

// childModeEnv names the variable that puts a re-exec into a child mode. It is
// read ONLY by the test binary: nothing in the collector reads it, so a
// collector built from this module has no such mode.
const childModeEnv = "AZURE_COLLECTOR_TEST_CHILD_MODE"

const (
	// childModeProgram runs the collector program with a walk that needs no
	// Azure subscription: the subject is the program and what it sends, not the
	// Azure API.
	childModeProgram = "program"
	// childModeProgramGraph runs the collector program with the Entra groups
	// subcollector alone, reading Microsoft Graph at the URL in graphURLEnv.
	childModeProgramGraph = "program-graph"
)

// graphURLEnv carries the fake Microsoft Graph's address to a
// childModeProgramGraph child.
const graphURLEnv = "AZURE_COLLECTOR_TEST_GRAPH_URL"

func TestMain(m *testing.M) {
	switch os.Getenv(childModeEnv) {
	case childModeProgram:
		os.Exit(runProgramChild(func(azcore.TokenCredential, string) []subCollector {
			return []subCollector{staticSub{name: "child-walk", result: childWalkResult()}}
		}))
	case childModeProgramGraph:
		os.Exit(runProgramChild(func(cred azcore.TokenCredential, _ string) []subCollector {
			return []subCollector{&aadGroupSub{
				subBase: subBase{name: nameAADGroups, cred: cred},
				baseURL: os.Getenv(graphURLEnv) + "/groups",
			}}
		}))
	}
	collectortest.VerifyNoGoroutineLeaks(m)
}

// runProgramChild runs the collector program over this process's arguments and
// environment with a credential that needs no Azure and the subcollectors build
// returns, and answers its exit status.
func runProgramChild(build func(cred azcore.TokenCredential, subscriptionID string) []subCollector) int {
	collector := &Collector{
		newCredential: func(context.Context) (azcore.TokenCredential, error) { return fakeCredential{}, nil },
		buildSubs:     build,
	}
	return collectorclient.Main(collectorclient.Spec{Name: "azure", Summary: "Azure resource inventory"}, collector)
}

// childWalkResult is the walk the program child performs: one resource and one
// relationship, enough for the parent to tell this collector's collection from
// an empty one.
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
// IT IS os.Executable RATHER THAN os.Args[0]: os.Args[0] is whatever the caller
// typed, which need not be a path at all, and a taint analysis reads it as
// attacker-influenced input to a command.
func testBinary(t *testing.T) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("resolving this test binary: %v", err)
	}
	return self
}
