// SPDX-License-Identifier: Apache-2.0

package azure

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/fulminate-io/knowledge-contrib/framework"
)

// stdio_test.go — the collector AS A PROCESS: a real child serving MCP over
// stdin and stdout, driven by a real client.
//
// WHY NOT IN PROCESS. What an operator installs is a binary a daemon spawns and
// talks to over a pipe, and three of the properties that matter are properties
// of that arrangement rather than of any function: the tool is advertised at
// all, its input schema is the one the client validates against, and a call
// that violates it is refused BEFORE the walk runs. A test calling Walk
// directly observes none of them.

// dialChild spawns the test binary in its serving mode and returns a connected
// MCP session.
func dialChild(t *testing.T) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := childContext(t)
	t.Cleanup(cancel)

	cmd := exec.CommandContext(ctx, testBinary(t))
	stackChild(cmd)
	cmd.Env = []string{childModeEnv + "=" + childModeServe}
	cmd.Stderr = os.Stderr
	// THE CHILD RUNS OUTSIDE THE WORKSPACE. It is not isolation for its own
	// sake: the workspace's cache-blindness census asks whether a spawned
	// child reads anything a cache key should have covered, and a child whose
	// working directory is a scratch tree cannot resolve a workspace-relative
	// path at all. A child that needed one would fail here rather than pass
	// quietly against bytes no key sees.
	cmd.Dir = t.TempDir()

	client := mcp.NewClient(&mcp.Implementation{Name: "azure-collector-test", Version: "v1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connecting to the collector over stdio: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// TestStdio_AdvertisesOneCollectToolWithTheContractsInputShape lists the
// serving child's tools and checks the collect tool's advertised input: the
// contract's shape (a description, the collect id alone required, a params
// object), and this module's own half of it (every key the walk reads
// declared, none required, and no property that reads as a credential, which
// would invite an operator to put a secret in a collect call).
func TestStdio_AdvertisesOneCollectToolWithTheContractsInputShape(t *testing.T) {
	session := dialChild(t)

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("listing tools: %v", err)
	}
	tool := toolByName(t, tools.Tools, framework.DefaultToolName)
	if tool.Description == "" {
		t.Error("the tool has no description, so an operator reading a tool listing learns nothing")
	}

	schema := decodeSchema(t, tool.InputSchema)
	required, _ := schema["required"].([]any)
	if len(required) != 1 || required[0] != "id" {
		t.Errorf("the advertised input requires %v; the contract requires the collect id alone, and any other required key refuses every collect that omits it", required)
	}
	props, _ := schema["properties"].(map[string]any)
	if _, ok := props["id"]; !ok {
		t.Error("the advertised input declares no id, which is what names the subscription")
	}
	params, ok := props["params"].(map[string]any)
	if !ok {
		t.Fatalf("the advertised input declares no params object: %v", props)
	}
	if params["type"] != "object" {
		t.Errorf("params is advertised as %v rather than an object", params["type"])
	}

	paramProps, _ := params["properties"].(map[string]any)
	for _, want := range []string{"subscription_id", "max_concurrency"} {
		if _, ok := paramProps[want]; !ok {
			t.Errorf("the params schema does not declare %q, which the walk reads", want)
		}
	}
	if req, ok := params["required"]; ok {
		if list, _ := req.([]any); len(list) > 0 {
			t.Errorf("the params schema marks %v required, which refuses every collect that omits them", list)
		}
	}
	for key := range paramProps {
		for _, credentialish := range []string{"secret", "password", "token", "credential", "key", "certificate"} {
			if strings.Contains(strings.ToLower(key), credentialish) {
				t.Errorf("the params schema declares %q, which reads as a credential; credentials reach this collector "+
					"only through its environment", key)
			}
		}
	}
}

// TestStdio_CollectAnswersOverTheProtocol. The end-to-end arm: a call over the
// pipe reaches the walk and its result comes back as the contract envelope.
func TestStdio_CollectAnswersOverTheProtocol(t *testing.T) {
	session := dialChild(t)

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      framework.DefaultToolName,
		Arguments: map[string]any{"id": "sub-1"},
	})
	if err != nil {
		t.Fatalf("calling collect: %v", err)
	}
	if res.IsError {
		t.Fatalf("the collect was refused: %v", res.Content)
	}

	envelope := decodeEnvelope(t, res)
	if envelope.WalkComplete != true {
		t.Error("a walk with no failure did not assert completeness over the wire")
	}
	if len(envelope.Nodes) != 1 || envelope.Nodes[0].ID != vmID {
		t.Errorf("the walk's node did not survive the wire: %v", envelope.Nodes)
	}
	if envelope.Nodes[0].Type != nodeTypeCloudResource {
		t.Errorf("the node's type crossed the wire as %q", envelope.Nodes[0].Type)
	}
	if envelope.Nodes[0].Metadata[metaResourceType] != rtVM {
		t.Errorf("the Azure resource type did not survive as metadata: %v", envelope.Nodes[0].Metadata)
	}
	if len(envelope.Edges) != 1 || envelope.Edges[0].Type != edgeUsesSubnet {
		t.Errorf("the walk's edge did not survive the wire: %v", envelope.Edges)
	}
}

// refusal is the shape in which the serving child answers one call.
type refusal int

const (
	// accepted is a successful result.
	accepted refusal = iota
	// refusedByResult is a result carrying IsError.
	refusedByResult
	// refusedByProtocol is a JSON-RPC invalid-params error naming the tool.
	refusedByProtocol
)

// TestStdio_ABadCallIsRefusedInItsOwnShape makes one call per row over one
// serving child and requires the shape that row's refusal takes, so a child
// that crashed, or a call that hung until the test's deadline, fails the row
// instead of passing as a refusal. A params key the schema does not admit, a
// params value of the wrong type and an empty collect id are refused before the
// walk with an error result: a misspelled key would otherwise run a walk the
// operator did not ask for, a string bound is a configuration error and not
// something to coerce, and an empty id names no graph instance. A tool the
// provider does not advertise, the arm an operator hits when an entry's `tool`
// is wrong, is refused by the protocol. The correctly spelled key is the
// known positive for the schema row: it is admitted through the same path.
func TestStdio_ABadCallIsRefusedInItsOwnShape(t *testing.T) {
	session := dialChild(t)
	ctx, cancel := childContext(t)
	defer cancel()
	for _, tc := range []struct {
		name string
		tool string
		args map[string]any
		want refusal
		why  string
	}{
		{
			name: "params key the schema does not admit", tool: framework.DefaultToolName,
			args: map[string]any{"id": "sub-1", "params": map[string]any{"subscriptionid": "typo"}},
			want: refusedByResult, why: "a params object carrying a key the schema does not admit was accepted",
		},
		{
			name: "params key the schema admits", tool: framework.DefaultToolName,
			args: map[string]any{"id": "sub-1", "params": map[string]any{"subscription_id": "sub-2"}},
			want: accepted, why: "the correctly spelled key was refused too, so the schema refusal proves nothing",
		},
		{
			name: "params value of the wrong type", tool: framework.DefaultToolName,
			args: map[string]any{"id": "sub-1", "params": map[string]any{"max_concurrency": "many"}},
			want: refusedByResult, why: "a params value of the wrong type was coerced rather than refused",
		},
		{
			name: "empty collect id", tool: framework.DefaultToolName,
			args: map[string]any{"id": ""},
			want: refusedByResult, why: "a collect naming no graph instance succeeded",
		},
		{
			name: "tool the provider does not advertise", tool: "collect_everything",
			args: map[string]any{"id": "sub-1"},
			want: refusedByProtocol, why: "a tool this provider does not advertise was served",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			switch tc.want {
			case accepted:
				if err != nil {
					t.Fatalf("calling %s: %v", tc.tool, err)
				}
				if res.IsError {
					t.Fatalf("%s: %v", tc.why, res.Content)
				}
			case refusedByResult:
				if err != nil {
					t.Fatalf("the call failed at the protocol (%v) where the collector refuses with an error result; "+
						"a crashed or hung child fails the same way", err)
				}
				if !res.IsError {
					t.Fatalf("%s: %v", tc.why, res.Content)
				}
			case refusedByProtocol:
				var wire *jsonrpc.Error
				if !errors.As(err, &wire) {
					t.Fatalf("%s, or failed some other way: got result %v and error %v, want a JSON-RPC error",
						tc.why, res, err)
				}
				if wire.Code != jsonrpc.CodeInvalidParams || !strings.Contains(wire.Message, tc.tool) {
					t.Errorf("the refusal is code %d %q, want invalid params naming %q", wire.Code, wire.Message, tc.tool)
				}
			}
		})
	}
}

// decodeSchema renders an advertised schema as a plain document, whatever
// concrete shape the SDK carried it as.
func decodeSchema(t *testing.T, schema any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(schema)
	if err != nil {
		t.Fatalf("re-encoding the advertised schema: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decoding the advertised schema: %v", err)
	}
	return doc
}

// contractEnvelope is the contract's output shape, decoded from a call result.
type contractEnvelope struct {
	Nodes        []framework.Node `json:"nodes"`
	Edges        []framework.Edge `json:"edges"`
	WalkComplete bool             `json:"walk_complete"`
}

func decodeEnvelope(t *testing.T, res *mcp.CallToolResult) contractEnvelope {
	t.Helper()
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("re-encoding the call's structured content: %v", err)
	}
	var envelope contractEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("decoding the contract envelope: %v", err)
	}
	return envelope
}
