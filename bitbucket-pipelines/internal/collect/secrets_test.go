// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/bbgraph"
)

// secrets_test.go — NO VARIABLE VALUE REACHES ANYTHING THIS COLLECTOR PRODUCES.
//
// The graph a collect lands in is indexed, replicated, embedded and searchable,
// so a value reaching it would be a credential in a searchable store. The
// fixture's variables carry values in their recorded responses precisely so this
// can be measured rather than asserted: the decoder declares no field for one,
// so the drop happens at DECODE and there is no point in the module at which the
// value exists as a Go string.

// plantedValues are the values the fixture's recorded responses carry. None of
// them may appear anywhere in what a collect produces.
var plantedValues = []string{
	"workspace-secret-value-should-never-be-stored",
	"repository-secret-value-should-never-be-stored",
	"workspace-scoped-deploy-key",
	"repository-scoped-deploy-key",
	"environment-scoped-deploy-key",
}

// TestNoVariableValueAppearsAnywhereInTheEmittedEnvelope is the allowlist row,
// asserted as ONE SUBSTRING SCAN over the marshaled envelope rather than as a
// per-field check.
//
// A PER-FIELD CHECK COVERS THE FIELDS SOMEONE REMEMBERED. The scan covers every
// node field, every metadata value, every content document, every summary and
// every edge — including a field added later that nobody thought to check.
func TestNoVariableValueAppearsAnywhereInTheEmittedEnvelope(t *testing.T) {
	nodes, edges, err := bbgraph.Build(walkTheFixture(t))
	if err != nil {
		t.Fatalf("building the fixture walk: %v", err)
	}
	envelope := marshal(t, nodes) + marshal(t, edges)

	for _, planted := range plantedValues {
		// EVERY ENCODING THE OBJECT COULD CARRY IT IN. The envelope is JSON, so a
		// value could arrive raw, JSON-escaped, or base64 if some field ever
		// carried bytes; all three spellings are searched.
		for _, spelling := range encodings(t, planted) {
			if strings.Contains(envelope, spelling) {
				t.Errorf("the value %q reached the emitted envelope, as %q", planted, spelling)
			}
		}
	}

	// THE KNOWN POSITIVE. The variables themselves ARE in the envelope, by name,
	// so this is a scan over a result that carries the variables rather than one
	// that carries nothing.
	for _, want := range []string{"WORKSPACE_TOKEN", "API_KEY", "DEPLOY_KEY"} {
		if !strings.Contains(envelope, want) {
			t.Errorf("the variable %q is missing from the envelope, so the absence of its value "+
				"proves nothing", want)
		}
	}
}

// TestTheVariableContentCarriesOnlyItsKeyScopeAndSecuredFlag reads a variable
// node's stored content document, the marshaled detail struct, and requires
// exactly three keys: the key, the scope and the secured flag. A detail struct
// that had grown a value field would show a fourth here. The decoder itself is a
// separate struct, which TestNoDecoderInThisModuleDeclaresAValueField observes.
func TestTheVariableContentCarriesOnlyItsKeyScopeAndSecuredFlag(t *testing.T) {
	got := walkTheFixture(t)
	variable, ok := resourceByID(got, "bitbucket:acme/Variable/repository/api/API_KEY")
	if !ok {
		t.Fatal("no variable node to inspect")
	}

	var content map[string]json.RawMessage
	if err := json.Unmarshal([]byte(variable.Content), &content); err != nil {
		t.Fatalf("the variable's content does not decode: %v", err)
	}
	for key := range content {
		switch key {
		case "key", "scope", "secured":
		default:
			t.Errorf("a variable node's content carries the key %q; the whole of what it may "+
				"store is the key, the scope and the secured flag", key)
		}
	}
	if len(content) != 3 {
		t.Errorf("a variable node's content carries %d keys, want exactly 3: %v",
			len(content), content)
	}
}

// TestTheVariableNodesMetadataIsTheAllowlistAndNothingElse.
func TestTheVariableNodesMetadataIsTheAllowlistAndNothingElse(t *testing.T) {
	got := walkTheFixture(t)
	allowed := map[string]bool{
		"workspace": true, "key": true, "scope": true, "secured": true,
		"repo": true, "environment": true,
	}
	var checked int
	for _, res := range got.Resources {
		if res.ResourceType != bbgraph.ResourceTypeVariable {
			continue
		}
		checked++
		for key := range res.Metadata {
			if !allowed[key] {
				t.Errorf("the variable node %q carries the metadata key %q, which is outside the "+
					"allowlist", res.ID, key)
			}
		}
	}
	if checked == 0 {
		t.Fatal("the walk emitted no variable nodes; the assertion above means nothing")
	}
}

// encodings is every spelling a value could reach a JSON document or a log line
// in: raw, JSON-escaped, and base64.
func encodings(t *testing.T, value string) []string {
	t.Helper()
	escaped, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("escaping %q: %v", value, err)
	}
	return []string{
		value,
		strings.Trim(string(escaped), `"`),
		base64.StdEncoding.EncodeToString([]byte(value)),
	}
}
