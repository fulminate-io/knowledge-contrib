// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	gogithub "github.com/google/go-github/v68/github"

	"github.com/fulminate-io/knowledge-contrib/github-actions/internal/ghgraph"
)

// secrets_test.go — WHAT A SECRET NODE MAY CARRY, and why the provider can hand
// this collector no value to carry.

// TestASecretNodeCarriesExactlyThreeDetailFieldsAndThreeMetadataKeys is the
// allowlist itself, named field by field.
//
// THE LIST IS WRITTEN OUT rather than derived from the struct: a field added to
// the detail type would then silently join the allowlist, which is exactly the
// change this row exists to catch.
func TestASecretNodeCarriesExactlyThreeDetailFieldsAndThreeMetadataKeys(t *testing.T) {
	got := walkTheFixtureOrganization(t)
	nodes, _, err := ghgraph.Build(got)
	if err != nil {
		t.Fatalf("building the fixture walk: %v", err)
	}

	checked := 0
	for _, node := range nodes {
		if node.Metadata["resource_type"] != ghgraph.ResourceTypeSecret {
			continue
		}
		checked++

		var detail map[string]any
		if err := json.Unmarshal([]byte(node.Content), &detail); err != nil {
			t.Fatalf("decoding the detail of %q: %v", node.ID, err)
		}
		for key := range detail {
			if key != "name" && key != "scope" && key != "visibility" {
				t.Errorf("the secret node %q carries the detail field %q, which is outside the "+
					"allowlist of name, scope and visibility", node.ID, key)
			}
		}
		for key := range node.Metadata {
			switch key {
			case "org", "scope", "repo", "resource_type", "provider":
			default:
				t.Errorf("the secret node %q carries the metadata key %q, which is outside the "+
					"allowlist", node.ID, key)
			}
		}
	}
	if checked != 4 {
		t.Errorf("the walk emitted %d secret nodes, want 4 — one at the organization, two at the "+
			"repository and one at the environment", checked)
	}
}

// TestTheProviderExposesNoSecretValueToRead is the upstream half of the same
// property. It is not a claim about this collector: it is the reason the claim
// above can be true at all. It reads the fields of the SDK's own secret type and
// requires none whose JSON name folds to a value key, so an SDK version that added
// one reds here whether or not the field is omitted when empty.
func TestTheProviderExposesNoSecretValueToRead(t *testing.T) {
	// THE KNOWN POSITIVE, through the same matcher in the same run: a field
	// written the way the SDK writes its optional fields is found.
	type plantedSecret struct {
		Name  string `json:"name"`
		Value string `json:"value,omitempty"`
	}
	if got := valueFields(reflect.TypeFor[plantedSecret]()); len(got) != 1 {
		t.Fatalf("the matcher found %v in a type carrying one omitempty value field; its verdict on "+
			"the provider's type would mean nothing", got)
	}

	if got := valueFields(reflect.TypeFor[gogithub.Secret]()); len(got) != 0 {
		t.Errorf("the provider's secret type carries the value field(s) %v", got)
	}
}

// valueFields is every field of a struct type whose JSON name, its json tag's
// name or else its own name, folds to "value" or "encrypted_value". A field
// tagged json:"-" is never encoded and does not count.
func valueFields(typ reflect.Type) []string {
	var out []string
	for field := range typ.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		switch name {
		case "-":
			continue
		case "":
			name = field.Name
		}
		if strings.EqualFold(name, "value") || strings.EqualFold(name, "encrypted_value") {
			out = append(out, field.Name)
		}
	}
	return out
}
