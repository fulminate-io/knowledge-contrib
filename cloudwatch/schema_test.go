// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// schema_test.go — what this collector's own advertised parameters declare, and
// what its configuration entry says.
//
// THE SCHEMA IS READ BACK FROM THE RUNNING PROVIDER, never from a checked-in
// copy of it: what a client validates against is what the provider advertised
// over the wire, and a copy in this package could agree with a schema the
// provider does not serve.

// TestAdvertisedParamsDeclareTheLogGroupsAndTheWindow is R2's params row: the
// tool's own sub-schema names the source and the time range, and marks required
// exactly what the collector cannot run without.
func TestAdvertisedParamsDeclareTheLogGroupsAndTheWindow(t *testing.T) {
	params := advertisedParams(t)

	props, ok := params["properties"].(map[string]any)
	if !ok {
		t.Fatalf("the advertised params sub-schema declares no properties: %s", mustJSON(t, params))
	}
	for _, want := range []string{"log_groups", "start_time", "end_time"} {
		if _, declared := props[want]; !declared {
			t.Errorf("the advertised params sub-schema declares no %q property: %s", want, mustJSON(t, props))
		}
	}

	required, ok := params["required"].([]any)
	if !ok || len(required) == 0 {
		t.Fatalf("the advertised params sub-schema marks nothing required; a collector that cannot run "+
			"without a log group must say so: %s", mustJSON(t, params))
	}
	if !slices.Contains(required, any("log_groups")) {
		t.Errorf("the advertised params required list is %v, want it to carry log_groups", required)
	}
	// The control that keeps the assertion above from being about the envelope
	// rather than this collector's sub-schema: the ENVELOPE's own required list
	// is exactly the collect id, and params is not on it.
	envelopeRequired := advertisedInput(t)["required"].([]any)
	if len(envelopeRequired) != 1 || envelopeRequired[0] != "id" {
		t.Errorf("the advertised envelope requires %v, want exactly [id]", envelopeRequired)
	}
}

// TestTheLiveProviderRefusesBadParamsThenNamesTheCredentialChain drives one
// real child whose environment block leaves it no credential. A collect naming
// no log group is refused naming the missing key, because the client validates
// against the advertised schema; one naming max_entries 0 is refused by this
// collector naming the parameter and telling the caller to omit the key, so the
// schema and the decoding kept the zero-versus-absent distinction across the
// seam. The same collect with a log group and no bound is the control for both:
// it passes validation and reaches the walk, which fails loud naming the
// credential chain rather than returning an empty successful graph.
func TestTheLiveProviderRefusesBadParamsThenNamesTheCredentialChain(t *testing.T) {
	p := dialStdioProviderWithEnv(t, modeServe, credentialFreeBlock(t))

	res, err := p.call(t, map[string]any{"id": "instance-1", "params": map[string]any{}})
	if err == nil && (res == nil || !res.IsError) {
		t.Fatal("a collect naming no log group was accepted")
	}
	if text := refusalText(res, err); !strings.Contains(text, "log_groups") {
		t.Errorf("the refusal does not name the missing key: %s", text)
	}

	res, err = p.call(t, map[string]any{
		"id":     "instance-1",
		"params": map[string]any{"log_groups": []any{"/g"}, "max_entries": 0},
	})
	if err == nil && (res == nil || !res.IsError) {
		t.Fatalf("a collect naming max_entries 0 was accepted: %v", res)
	}
	text := refusalText(res, err)
	if !strings.Contains(text, "max_entries") {
		t.Errorf("the refusal does not name the parameter: %s", text)
	}
	// The refusal must be THIS collector's, naming the distinction, not a
	// schema type error from the layer above.
	if !strings.Contains(text, "omit the key") {
		t.Errorf("the refusal does not tell the caller what to do instead: %s", text)
	}

	res, err = p.call(t, map[string]any{
		"id":     "instance-1",
		"params": map[string]any{"log_groups": []any{"/g"}},
	})
	if err == nil && (res == nil || !res.IsError) {
		t.Fatalf("a collect with no credential in the child's environment succeeded: %v", res)
	}
	reached := refusalText(res, err)
	for _, refusedKey := range []string{"log_groups", "max_entries"} {
		if strings.Contains(reached, refusedKey) {
			t.Errorf("a collect naming its log group and no bound was still refused for %s: %s", refusedKey, reached)
		}
	}
	for _, want := range []string{"credential", "chain"} {
		if !strings.Contains(strings.ToLower(reached), want) {
			t.Errorf("the walk's refusal does not name %q: %s", want, reached)
		}
	}
	if strings.Contains(reached, "nodes") {
		t.Errorf("the refusal looks like a successful empty result: %s", reached)
	}
}

// TestTheGeneratedEntryIsOneTheDaemonCanStartAndIndex checks the entry
// ExampleEntry generates: both behavior flags (without them the collected graph
// is stored and walkable but has no vectors and does not sync) and bm25_fields
// carrying content (a chunk's entry block is its content); the stdio shape
// naming this tool and the command the caller passed, which is absolute and
// whose basename is the binary the release publishes (the daemon resolves an
// entry's command once against its OWN PATH, which never holds the directory
// collectors are installed into, so a bare command cannot start); and every
// declared environment name on both targets, keyed by the registration name.
func TestTheGeneratedEntryIsOneTheDaemonCanStartAndIndex(t *testing.T) {
	entry := ExampleEntry(TargetPOSIX, exampleCommand)
	if !entry.Behavior.Syncable || !entry.Behavior.Embeddable {
		t.Errorf("behavior = %+v, want both true", entry.Behavior)
	}
	if len(entry.Behavior.BM25Fields) == 0 {
		t.Error("the behavior block names no bm25_fields, so nothing decides which text is indexed")
	}
	if !slices.Contains(entry.Behavior.BM25Fields, "content") {
		t.Errorf("bm25_fields = %v, want it to carry content — a chunk's entry block is its content",
			entry.Behavior.BM25Fields)
	}
	if entry.Type != "stdio" || entry.Command != exampleCommand || entry.Tool != toolName {
		t.Errorf("entry = {type:%q command:%q tool:%q}, want the stdio shape naming this command and tool",
			entry.Type, entry.Command, entry.Tool)
	}
	if !filepath.IsAbs(entry.Command) {
		t.Errorf("the generated entry's command is %q, which is not absolute; the daemon resolves it "+
			"against its own PATH and would never find it", entry.Command)
	}
	if filepath.Base(entry.Command) != binaryName {
		t.Errorf("the entry's command basename is %q, and the release publishes %q",
			filepath.Base(entry.Command), binaryName)
	}
	// THE PARAMETER IS REAL, not decoration: a caller installing to its own
	// directory gets its own path.
	if got := ExampleEntry(TargetPOSIX, "/opt/knowledge/"+binaryName).Command; got != "/opt/knowledge/"+binaryName {
		t.Errorf("the command parameter did not reach the entry: %q", got)
	}

	for _, target := range []TargetOS{TargetPOSIX, TargetWindows} {
		entry := ExampleEntry(target, exampleCommand)
		declared := DeclaredEnv(target)
		if len(entry.Env) != len(declared) {
			t.Errorf("[%s] the entry carries %d environment names, the declaration names %d",
				target, len(entry.Env), len(declared))
		}
		for _, name := range declared {
			if _, present := entry.Env[name]; !present {
				t.Errorf("[%s] the entry does not carry the declared name %s", target, name)
			}
		}
	}
	body, err := ExampleEntryJSON(TargetPOSIX)
	if err != nil {
		t.Fatalf("rendering the entry: %v", err)
	}
	if !strings.Contains(body, `"cloudwatch"`) {
		t.Errorf("the rendered entry is not keyed by the registration name:\n%s", body)
	}
}

// advertisedInput reads the whole advertised input schema back from a running
// provider.
func advertisedInput(t *testing.T) map[string]any {
	t.Helper()
	p := dialStdioProvider(t, modeServe)
	tool := p.advertised(t)
	body, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatalf("marshaling the advertised input schema: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("decoding the advertised input schema: %v", err)
	}
	return doc
}

// advertisedParams reads the params sub-schema out of the advertised input.
func advertisedParams(t *testing.T) map[string]any {
	t.Helper()
	doc := advertisedInput(t)
	props, ok := doc["properties"].(map[string]any)
	if !ok {
		t.Fatalf("the advertised input schema declares no properties: %s", mustJSON(t, doc))
	}
	params, ok := props["params"].(map[string]any)
	if !ok {
		t.Fatalf("the advertised input schema declares no params object: %s", mustJSON(t, props))
	}
	return params
}

// refusalText renders whatever a call came back with, so a refusal can be
// inspected whether it arrived as an error result or as a transport error.
func refusalText(res *mcp.CallToolResult, err error) string {
	if err != nil {
		return err.Error()
	}
	if res == nil {
		return ""
	}
	var b strings.Builder
	for _, c := range res.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			b.WriteString(text.Text)
		}
	}
	return b.String()
}

// mustJSON renders a value for a failure message.
func mustJSON(t *testing.T, v any) string {
	t.Helper()
	body, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatalf("marshaling for the failure message: %v", err)
	}
	return string(body)
}
