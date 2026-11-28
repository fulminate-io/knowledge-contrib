// SPDX-License-Identifier: Apache-2.0

package collect

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/fulminate-io/knowledge-contrib/framework"
	"github.com/fulminate-io/knowledge-contrib/framework/frameworktest"
)

// schema_test.go — THE PARAMS SUB-SCHEMA THIS COLLECTOR ADVERTISES.
//
// It is read off the ADVERTISED DOCUMENT, through a real MCP session, rather
// than off the Go struct. The framework infers the schema from the params type,
// so what this collector means to advertise and what it advertises are two
// different things until one of them is read; a row that checked the struct's
// tags would pass on an inference that dropped a field.

// advertisedParams returns the `params` sub-schema this collector advertises,
// decoded from the tool the framework builds.
func advertisedParams(t *testing.T) map[string]any {
	t.Helper()

	// THE SCHEMA IS READ THROUGH THE PROTOCOL, from a real MCP session against
	// a real server serving this collector. Reading it off the Go struct would
	// assert what this collector MEANS to advertise; a tool listing is what the
	// knowledge client actually receives and validates a collect against.
	handler, srv, err := framework.NewHTTPHandler[Params](&Collector{})
	if err != nil {
		t.Fatalf("NewHTTPHandler: %v", err)
	}
	defer frameworktest.DrainServerSessions(srv)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "loki-collector-suite", Version: "v1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatalf("connecting to the collector: %v", err)
	}
	defer session.Close()

	list, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("listing tools: %v", err)
	}
	tool := toolByName(t, list.Tools, ToolName)

	raw, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatalf("marshaling the advertised input schema: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decoding the advertised input schema: %v", err)
	}
	props, ok := doc["properties"].(map[string]any)
	if !ok {
		t.Fatalf("the advertised input schema declares no properties: %s", raw)
	}
	params, ok := props["params"].(map[string]any)
	if !ok {
		t.Fatalf("the advertised input schema declares no params object: %s", raw)
	}
	return params
}

func paramProperty(t *testing.T, params map[string]any, name string) map[string]any {
	t.Helper()
	props, ok := params["properties"].(map[string]any)
	if !ok {
		t.Fatalf("the params schema declares no properties: %v", params)
	}
	prop, ok := props[name].(map[string]any)
	if !ok {
		t.Fatalf("the params schema declares no %q property; it declares %v", name, keysOf(props))
	}
	return prop
}

func requiredParams(t *testing.T, params map[string]any) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	raw, ok := params["required"]
	if !ok {
		return out
	}
	list, ok := raw.([]any)
	if !ok {
		t.Fatalf("the params schema's required list is %T, want an array", raw)
	}
	for _, v := range list {
		out[v.(string)] = true
	}
	return out
}

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestTheAdvertisedParamsDeclareEveryInput reads the advertised params object
// once and checks each property: the ticket's three named inputs (the address,
// the LogQL selector and both bounds of the time window) by type and whether
// they are required, and every remaining filter by carrying a type, so a field
// silently dropped from the inference is a failure rather than a parameter an
// operator sets and finds ignored. The selector is deliberately OPTIONAL: an
// empty selector falls back to the structured fields and then to every
// namespaced stream.
func TestTheAdvertisedParamsDeclareEveryInput(t *testing.T) {
	params := advertisedParams(t)
	if params["type"] != "object" {
		t.Fatalf("the params schema is typed %v, want object", params["type"])
	}
	required := requiredParams(t, params)
	for _, row := range []struct {
		name      string
		wantType  string // "" means any type, but one must be declared
		required  string // "yes", "no", or "" when either is right
		described bool
	}{
		{name: "address", wantType: "string", required: "yes", described: true},
		{name: "selector", wantType: "string", required: "no"},
		{name: "start", wantType: "string", required: "yes"},
		{name: "end", wantType: "string", required: "yes"},
		{name: "source"},
		{name: "field_filters"},
		{name: "text_filter"},
		{name: "severity_min"},
		{name: "raw_query"},
	} {
		prop := paramProperty(t, params, row.name)
		switch {
		case prop["type"] == nil:
			t.Errorf("%s carries no type", row.name)
		case row.wantType != "" && prop["type"] != row.wantType:
			t.Errorf("%s is typed %v, want %s", row.name, prop["type"], row.wantType)
		}
		switch {
		case row.required == "yes" && !required[row.name]:
			t.Errorf("%s is not required; the required list is %v", row.name, params["required"])
		case row.required == "no" && required[row.name]:
			t.Errorf("%s is required; an empty %s has a defined meaning, so it must be optional", row.name, row.name)
		}
		if desc, _ := prop["description"].(string); row.described && desc == "" {
			t.Errorf("%s carries no description; the description is what an operator reads in a tool listing", row.name)
		}
	}
}
