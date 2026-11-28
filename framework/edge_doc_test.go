// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestEdgeStructCarriesEveryEdgePropertyTheContractDeclares is what makes this
// module's Edge track the contract instead of merely resembling it.
//
// THE GAP IT CLOSES, named because it was measured: this module already
// byte-compares its embedded contract COPY against the client's file, and
// already compares its ADVERTISED schema against that copy — but nothing
// compared the Go struct a collector author actually writes to either of them.
// A field added to the schema and forgotten on the struct left every existing
// gate green while the field it declared was unwritable from this framework.
//
// It is derived from the schema rather than listing fields, so a property added
// later joins this gate by being declared.
func TestEdgeStructCarriesEveryEdgePropertyTheContractDeclares(t *testing.T) {
	var schema struct {
		Properties struct {
			Edges struct {
				Items struct {
					Properties map[string]json.RawMessage `json:"properties"`
				} `json:"items"`
			} `json:"edges"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(OutputContractJSON(), &schema); err != nil {
		t.Fatalf("decoding the embedded output contract: %v", err)
	}
	declared := schema.Properties.Edges.Items.Properties
	if len(declared) == 0 {
		t.Fatal("the contract declares no edge properties; this gate would pass vacuously")
	}

	tags := map[string]bool{}
	for f := range reflect.TypeFor[Edge]().Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name != "" && name != "-" {
			tags[name] = true
		}
	}

	for property := range declared {
		if !tags[property] {
			t.Errorf("the contract declares the edge property %q and framework.Edge has no field with that json tag, "+
				"so a collector written on this framework cannot emit it", property)
		}
	}
	// THE REVERSE DIRECTION IS DELIBERATELY NOT ASSERTED, and saying so is the
	// point: the contract schema is a FLOOR, not an enumeration. It declares the
	// three required endpoints plus target_graph and leaves weight, confidence,
	// method and evidence undeclared, because a provider is free to be stricter
	// than the contract and the client validates unknown keys against the Go
	// envelope rather than against the schema. A symmetric assertion here would
	// red on four fields that have always been correct.
}
