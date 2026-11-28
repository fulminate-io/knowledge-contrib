// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/fulminate-io/knowledge-contrib/framework"
	"github.com/fulminate-io/knowledge-contrib/framework/frameworktest"
	"github.com/fulminate-io/knowledge-contrib/loki/internal/collect"
)

// main_test.go — the STDIO arm.
//
// THE PROVIDER UNDER TEST IS A REAL CHILD PROCESS speaking JSON-RPC over its own
// pipes, and it is THIS TEST BINARY re-executed: TestMain reads one switch
// variable and, when it is set, serves a collector through the framework's own
// ServeStdio entry point instead of running tests. That is the same entry point
// main() calls — census_test.go asserts the two are the same call — so the arm
// exercises the shipped path rather than an approximation of it, with no
// compile step and no module scaffolding in a temporary directory.
//
// STDOUT IS THE PROTOCOL STREAM: the child writes nothing to it but JSON-RPC,
// and every diagnostic goes to stderr.

const (
	// childModeEnv switches this binary from "run tests" to "be a collector".
	childModeEnv = "KN_LOKI_COLLECTOR_TEST_MODE"
	// childNoiseEnv makes the child write a line to STDERR before serving, so a
	// clean-stdout assertion is distinguishable from a child that wrote nothing
	// at all.
	childNoiseEnv = "KN_LOKI_COLLECTOR_TEST_STDERR_NOISE"

	childModeReal = "real"
)

// TestMain runs this package's tests under an EMPTY goleak allowlist, or serves
// a collector when the switch is set.
func TestMain(m *testing.M) {
	if os.Getenv(childModeEnv) == childModeReal {
		serveChild(&collect.Collector{})
	}
	frameworktest.VerifyNoGoroutineLeaks(m)
}

func serveChild(c framework.Collector[collect.Params]) {
	if os.Getenv(childNoiseEnv) != "" {
		fmt.Fprintln(os.Stderr, "knowledge-collector-loki: a diagnostic on stderr, where diagnostics go")
	}
	if err := framework.ServeStdio(context.Background(), c); err != nil {
		fmt.Fprintf(os.Stderr, "knowledge-collector-loki: %v\n", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// child spawns this test binary as a collector with EXACTLY the environment
// supplied, and returns a connected MCP session.
//
// THE CHILD'S ENVIRONMENT IS THE SUPPLIED MAP AND NOTHING ELSE, which is the
// config-file contract's own rule: the entry's env block is the child's whole
// environment, the daemon copies nothing from its own and adds nothing.
func child(t *testing.T, env map[string]string) *mcp.ClientSession {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("locating this test binary: %v", err)
	}
	cmd := exec.Command(self)
	cmd.Env = []string{childModeEnv + "=" + childModeReal}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Stderr = os.Stderr

	// THE CHILD'S WORKING DIRECTORY IS OUTSIDE THIS WORKSPACE, for two reasons
	// that happen to want the same thing.
	//
	// It is what the daemon does: a spawned collector's working directory is a
	// temporary one, so a collector that resolved a relative path would fail in
	// production and must fail here too.
	//
	// And it makes this spawn's cache disposition true by construction rather
	// than by measurement. The go tool records what the TEST PROCESS opened; a
	// child's opens are never the test's, so anything the child read would sit
	// outside this package's cache key. This child cannot read a workspace file
	// at all: its cwd resolves nowhere near one, and the only files the
	// collector's own code opens are the paths its environment names, which no
	// case here sets to a workspace path.
	cmd.Dir = t.TempDir()

	client := mcp.NewClient(&mcp.Implementation{Name: "loki-collector-suite", Version: "v1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connecting to the child collector: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// TestTheStdioChildAdvertisesTheToolAndAnswersACall is the stdio arm end to
// end: a real child process, the real transport, a real Loki behind it.
func TestTheStdioChildAdvertisesTheToolAndAnswersACall(t *testing.T) {
	end := time.Date(2026, 9, 7, 13, 0, 0, 0, time.UTC)
	loki := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "success",
			"data": map[string]any{"result": []map[string]any{{
				"stream": map[string]string{"app": "checkout", "instance": "host-3"},
				"values": [][]string{{strconv.FormatInt(end.UnixNano(), 10), "disk pressure detected"}},
			}}},
		})
	}))
	defer loki.Close()

	session := child(t, map[string]string{childNoiseEnv: "1"})

	list, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("listing tools: %v", err)
	}
	_ = toolByName(t, list.Tools, collect.ToolName)

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: collect.ToolName,
		Arguments: map[string]any{
			"id": "my-collect-id",
			"params": map[string]any{
				"address": loki.URL,
				"start":   "2026-09-07T12:00:00Z",
				"end":     "2026-09-07T13:00:01Z",
			},
		},
	})
	if err != nil {
		t.Fatalf("calling the tool: %v", err)
	}
	if res.IsError {
		t.Fatalf("the tool call failed: %s", resultText(res))
	}

	envelope := structuredContent(t, res)
	nodes, _ := envelope["nodes"].([]any)
	edges, _ := envelope["edges"].([]any)
	if len(nodes) == 0 || len(edges) == 0 {
		t.Fatalf("the result carries %d nodes and %d edges", len(nodes), len(edges))
	}
	if complete, ok := envelope["walk_complete"].(bool); !ok || !complete {
		t.Fatalf("walk_complete = %v, want true", envelope["walk_complete"])
	}

	// THE FRAMING SURVIVED A RUN THAT ALSO WROTE TO STDERR, which is what makes
	// "stdout carried only JSON-RPC" a real observation rather than "the child
	// wrote nothing at all". The child wrote its diagnostic because
	// childNoiseEnv was set above, and the session still completed a handshake,
	// a listing and a call.
	types := map[string]int{}
	for _, raw := range nodes {
		n, _ := raw.(map[string]any)
		types[fmt.Sprint(n["type"])]++
	}
	for _, want := range []string{"log-template", "log-stream", "log-chunk", "log-label"} {
		if types[want] == 0 {
			t.Fatalf("the result carries no %s node; it carries %v", want, types)
		}
	}
}

// TestAWalkFailureIsAToolErrorNotAnEmptySuccess. A collect that could not read
// its source must reach the client as a refused call: an empty successful
// result would assert a walk that found nothing, and with the deletion phase
// enabled that empties the graph.
func TestAWalkFailureIsAToolErrorNotAnEmptySuccess(t *testing.T) {
	session := child(t, nil)
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: collect.ToolName,
		Arguments: map[string]any{
			"id":     "my-collect-id",
			"params": map[string]any{"address": "not-a-url", "start": "2026-09-07T12:00:00Z", "end": "2026-09-07T13:00:00Z"},
		},
	})
	if err != nil {
		t.Fatalf("calling the tool: %v", err)
	}
	if !res.IsError {
		t.Fatalf("a walk against an invalid address returned a successful result: %s", resultText(res))
	}
	if !strings.Contains(resultText(res), "scheme") {
		t.Fatalf("the error does not say what was wrong with the address: %s", resultText(res))
	}
}

// TestParamsThatDoNotSatisfyTheAdvertisedSchemaAreRefusedBeforeTheWalk. The
// generic tool handler validates the arguments against the schema this
// collector advertised, so a missing required param never reaches the walk.
func TestParamsThatDoNotSatisfyTheAdvertisedSchemaAreRefusedBeforeTheWalk(t *testing.T) {
	session := child(t, nil)
	for _, name := range []string{"address", "start", "end"} {
		t.Run("without "+name, func(t *testing.T) {
			params := map[string]any{"address": "http://localhost:1", "start": "2026-09-07T12:00:00Z", "end": "2026-09-07T13:00:00Z"}
			delete(params, name)
			res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
				Name:      collect.ToolName,
				Arguments: map[string]any{"id": "x", "params": params},
			})
			if err != nil {
				t.Fatalf("calling the tool: %v", err)
			}
			if !res.IsError {
				t.Fatalf("params missing %q were accepted: %s", name, resultText(res))
			}
			if !strings.Contains(resultText(res), name) {
				t.Fatalf("the refusal does not name the missing param %q: %s", name, resultText(res))
			}
		})
	}
}

func structuredContent(t *testing.T, res *mcp.CallToolResult) map[string]any {
	t.Helper()
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshaling the structured content: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decoding the structured content: %v", err)
	}
	return out
}

func resultText(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			b.WriteString(text.Text)
		}
	}
	return b.String()
}
