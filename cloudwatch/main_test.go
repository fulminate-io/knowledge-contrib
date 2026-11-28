// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/fulminate-io/knowledge-contrib/framework"
	"github.com/fulminate-io/knowledge-contrib/framework/frameworktest"
)

// main_test.go — the goroutine-leak gate, and the switch that turns this test
// binary into a real stdio collector.
//
// THE PROVIDER UNDER TEST IS THIS BINARY, RE-EXECED. What the stdio arm has to
// exercise is a real child process speaking JSON-RPC over its own pipes with an
// environment this test controls, and a child that is this binary needs no
// compile step and no temporary module. TestMain checks one switch variable and,
// when it is set, serves a collector instead of running tests.
//
// THE SWITCH VARIABLE IS ITSELF ON THE CHILD'S ENVIRONMENT, which is the
// environment contract demonstrating itself: the child receives exactly the
// names its entry declares, so a switch the entry did not carry would not reach
// the child and the re-exec would silently run the test suite again.
//
// NOTHING BUT JSON-RPC REACHES STDOUT. Stdout is the protocol stream on stdio;
// a stray print corrupts the framing and surfaces as an opaque handshake
// failure rather than as the print it was. The one diagnostic below goes to
// stderr.

// The switch variable and its modes.
const (
	testModeEnv = "KN_CLOUDWATCH_TEST_MODE"
	// modeServe serves the REAL collector, so the advertised schemas and the
	// refusal arms are read off the shipped code path.
	modeServe = "serve"
	// modeRoundTrip serves the SHIPPED collector against recorded pages, so a
	// collect can be driven end to end over the wire with no credential and no
	// network. It is the only mode whose subject is the production Walk.
	modeRoundTrip = "roundtrip"
	// modeCorrelate serves the SHIPPED collector against pages carrying error
	// bursts in TWO services, which is what a correlation needs.
	modeCorrelate = "correlate"
)

// TestMain installs the goroutine-leak gate with an EMPTY allowlist, inherited
// from the framework's own helper so this module takes the gate in one line.
//
// AN ENTRY ADDED TO THAT ALLOWLIST LATER MUST NAME ITS GOROUTINE and say why
// its lifetime legitimately exceeds the test that started it. This package
// needs none: every spawned child is closed by the session cleanup.
func TestMain(m *testing.M) {
	switch os.Getenv(testModeEnv) {
	case modeServe:
		serveOverStdio(New())
	case modeRoundTrip:
		serveOverStdio(roundTripCollector())
	case modeCorrelate:
		serveOverStdio(recordedCollector(correlationEvents()))
	default:
		frameworktest.VerifyNoGoroutineLeaks(m)
	}
}

// serveOverStdio runs a collector on the shipped entry point and never returns.
func serveOverStdio[P any](c framework.Collector[P]) {
	if err := framework.ServeStdio(context.Background(), c); err != nil {
		fmt.Fprintf(os.Stderr, "cloudwatch test provider: %v\n", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// stdioProvider is a live connection to a spawned child collector.
type stdioProvider struct {
	session *mcp.ClientSession
}

// dialStdioProvider spawns this test binary as a stdio collector with the
// DEFAULT environment: the switch variable alone, plus whatever a given test
// adds. Both sides are real — the child runs the framework's shipped entry
// point and the parent is the SDK's own client.
func dialStdioProvider(t *testing.T, mode string) *stdioProvider {
	t.Helper()
	return dialStdioProviderWithEnv(t, mode, nil)
}

// dialStdioProviderWithEnv spawns the child with EXACTLY the given environment
// block plus the switch variable.
//
// THE CHILD'S ENVIRONMENT IS SET WHOLE, never appended to the parent's, because
// that is what an installed collector receives: the configuration entry's env
// block IS the child's complete environment, and a name the block does not
// carry is absent whatever the spawning process holds.
func dialStdioProviderWithEnv(t *testing.T, mode string, block map[string]string) *stdioProvider {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("resolving the test binary: %v", err)
	}
	cmd := exec.Command(self)
	env := []string{testModeEnv + "=" + mode}
	for name, value := range block {
		env = append(env, name+"="+value)
	}
	cmd.Env = env
	cmd.Stderr = os.Stderr
	// THE CHILD RUNS OUTSIDE THE WORKSPACE, which is a control rather than
	// tidiness: the go tool records what the TEST PROCESS opened, never what a
	// child opened, so anything a child read under this workspace would sit
	// outside this package's cache key. Running it from a scratch directory
	// makes any workspace-relative read fail, so the suite passing is evidence
	// that the children read nothing here.
	cmd.Dir = t.TempDir()

	client := mcp.NewClient(&mcp.Implementation{Name: "cloudwatch-suite", Version: "v1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connecting to the spawned collector: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return &stdioProvider{session: session}
}

// advertised returns the child's single advertised tool.
func (p *stdioProvider) advertised(t *testing.T) *mcp.Tool {
	t.Helper()
	list, err := p.session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("listing the collector's tools: %v", err)
	}
	return toolByName(t, list.Tools, toolName)
}

// call invokes the collect tool with raw arguments.
func (p *stdioProvider) call(t *testing.T, args map[string]any) (*mcp.CallToolResult, error) {
	t.Helper()
	return p.session.CallTool(t.Context(), &mcp.CallToolParams{Name: p.advertised(t).Name, Arguments: args})
}
