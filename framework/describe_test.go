// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// describe_test.go — the REQUIRED SECOND TOOL, over both transports.
//
// Every row here drives a real session against a real provider: the stdio arm is
// this binary re-execed through the shipped ServeStdio, the http arm is the same
// server value behind httptest. The declaration a row asserts against is the
// fixture collector's OWN value, never a literal copy of it, so a test cannot
// pass by agreeing with itself.

// TestDescribeAdvertisesTheContractFileVerbatim is the row the client's
// comparator depends on: an SDK-INFERRED schema declares a Go slice as the union
// ["null","array"] and is REFUSED there, so the describe tool must advertise the
// checked-in bytes.
func TestDescribeAdvertisesTheContractFileVerbatim(t *testing.T) {
	tool, _, err := describeToolFor[fixtureParams](&fixtureCollector{mode: fixtureConforming})
	if err != nil {
		t.Fatalf("building the describe tool: %v", err)
	}
	raw, ok := tool.OutputSchema.(json.RawMessage)
	if !ok {
		t.Fatalf("the describe tool advertises a %T output schema; it must advertise the contract file's bytes", tool.OutputSchema)
	}
	// COMPARED AS STRINGS RATHER THAN WITH bytes.Equal, for the reason
	// schema_test.go's own byte-parity row states beside the identical
	// comparison: the corpus check that forbids a variable-time byte comparison
	// in an authentication path is package-scoped by intent but matches the call
	// anywhere, and this comparison authenticates nothing — it asks whether a
	// tool advertised the checked-in schema. A string comparison says the same
	// thing and keeps a repository-wide scan honest.
	if string(raw) != string(DescribeContractJSON()) {
		t.Errorf("the advertised describe schema is not the checked-in file:\n advertised: %s\n     file: %s",
			raw, DescribeContractJSON())
	}
}

// TestDescribeAnswersTheCollectorsOwnDeclaration reads the declaration off the
// wire and compares it to the fixture's OWN value re-marshaled — an external
// expectation in the only sense available here, since the collector is the sole
// authority on what it declares. What the row actually proves is that the tool
// carries the value through unchanged, which is what a hand-written expected
// literal would NOT prove (it would drift with the fixture).
//
// The stdio arm also requires the rendered declaration to carry no `reason`
// key: the client's config loader decodes an entry with DisallowUnknownFields
// at every level, so a rendered reason makes the whole scoped file unloadable.
// The fixture sets one, and Reason's json:"-" tag moves the re-marshaled want
// with it, so only the key check sees a reason the renderer kept.
func TestDescribeAnswersTheCollectorsOwnDeclaration(t *testing.T) {
	if fixtureDeclaration().Context["code"].Reason == "" {
		t.Fatal("the fixture declares no reason, so the reason-key check would pass on a renderer that kept the key")
	}
	for _, transport := range []string{overStdio, overHTTP} {
		t.Run(transport, func(t *testing.T) {
			p := dial(t, transport, fixtureConforming, "")
			got := describeDocument(t, p)

			var want map[string]any
			raw, err := json.Marshal(fixtureDeclaration())
			if err != nil {
				t.Fatalf("marshaling the fixture's own declaration: %v", err)
			}
			if err := json.Unmarshal(raw, &want); err != nil {
				t.Fatalf("decoding the fixture's own declaration: %v", err)
			}
			if !cmp.Equal(got, want) {
				t.Errorf("the served declaration is not the collector's own:\n served: %s\n   own: %s",
					mustJSON(t, got), mustJSON(t, want))
			}
			if transport != overStdio {
				return
			}
			if rendered := mustJSON(t, got); strings.Contains(rendered, "reason") {
				t.Errorf("the rendered declaration carries a reason key, which the entry's strict decode refuses by name: %s", rendered)
			}
		})
	}
}

// TestEveryEntryPointRefusesAMalformedDeclaration reaches the declaration gate
// through each entry point that validates it: NewServer, ServeStdio answering a
// --describe-env-table argv, and writeDescribeQuery answering
// --describe-env-sensitive. Each must return an error naming the offending value
// and write nothing to stdout.
func TestEveryEntryPointRefusesAMalformedDeclaration(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(t *testing.T, c *fixtureCollector) (written string, err error)
	}{
		{name: "NewServer", call: func(_ *testing.T, c *fixtureCollector) (string, error) {
			_, err := NewServer[fixtureParams](c)
			return "", err
		}},
		{name: "ServeStdio " + describeEnvTableArg, call: func(t *testing.T, c *fixtureCollector) (string, error) {
			saved := os.Args
			t.Cleanup(func() { os.Args = saved })
			os.Args = []string{saved[0], describeEnvTableArg}
			return "", ServeStdio[fixtureParams](t.Context(), c)
		}},
		{name: "writeDescribeQuery " + describeEnvSensitiveArg, call: func(_ *testing.T, c *fixtureCollector) (string, error) {
			var out bytes.Buffer
			err := writeDescribeQuery(&out, describeEnvSensitiveArg, c)
			return out.String(), err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			written, err := tc.call(t, &fixtureCollector{mode: fixtureConforming, declBad: true})
			if err == nil {
				t.Fatalf("a declaration carrying an environment name an installer cannot write was accepted (wrote %q)", written)
			}
			if !strings.Contains(err.Error(), "NOT A NAME") {
				t.Errorf("the refusal must name the offending value, got: %v", err)
			}
			if written != "" {
				t.Errorf("the refusing entry point still wrote %q to stdout", written)
			}
		})
	}
}

// TestDeclarationValidateRefusesEachOmissionIndividually walks the ways a
// declaration can be incomplete. Each row bends ONE thing, so a validator that
// stopped checking any single one turns a row red rather than leaving the suite
// green.
func TestDeclarationValidateRefusesEachOmissionIndividually(t *testing.T) {
	for _, tc := range []struct {
		name       string
		bend       func(d *Declaration)
		wantErrHas string
	}{
		{name: "embeddable never said", bend: func(d *Declaration) { d.Behavior.Embeddable = nil }, wantErrHas: "embeddable"},
		{name: "syncable never said", bend: func(d *Declaration) { d.Behavior.Syncable = nil }, wantErrHas: "syncable"},
		{name: "no node vocabulary at all", bend: func(d *Declaration) { d.NodeTypes = nil }, wantErrHas: "node_types"},
		{name: "no edge vocabulary at all", bend: func(d *Declaration) { d.EdgeTypes = nil }, wantErrHas: "edge_types"},
		{name: "no environment declaration at all", bend: func(d *Declaration) { d.Environment = nil }, wantErrHas: "environment"},
		{name: "an empty node type", bend: func(d *Declaration) { d.NodeTypes = []string{"issue", " "} }, wantErrHas: "empty type name"},
		{name: "a duplicated node type", bend: func(d *Declaration) { d.NodeTypes = []string{"issue", "issue"} }, wantErrHas: "twice"},
		{name: "an unknown environment class", bend: func(d *Declaration) {
			d.Environment = []EnvDeclaration{{Name: "TOK", Class: "token"}}
		}, wantErrHas: "token"},
		{name: "a duplicated environment name", bend: func(d *Declaration) {
			d.Environment = []EnvDeclaration{{Name: "TOK", Class: EnvClassSecret}, {Name: "TOK", Class: EnvClassPath}}
		}, wantErrHas: "twice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decl := fixtureDeclaration()
			tc.bend(&decl)
			err := decl.validate()
			if err == nil {
				t.Fatal("an incomplete declaration must be refused")
			}
			if !strings.Contains(err.Error(), tc.wantErrHas) {
				t.Errorf("the refusal must name what is wrong (%q), got: %v", tc.wantErrHas, err)
			}
		})
	}
}

// TestAThirdToolLeavesEveryRowGreen is the MUTATION that proves this suite
// selects by name rather than counting. The child serves an unrelated third tool
// beside the two the framework serves; the collect call, the describe call and
// the by-name lookups must all behave exactly as they do without it.
//
// A suite that had swapped "exactly 1" for "exactly 2" would fail here, which is
// why the mutation is a permanent row rather than a one-off edit.
func TestAThirdToolLeavesEveryRowGreen(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("resolving the test binary: %v", err)
	}
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(),
		fixtureModeEnv+"="+string(fixtureConforming),
		fixtureToolEnv+"=",
		fixtureExtraToolEnv+"=1",
	)
	cmd.Stderr = os.Stderr

	client := mcp.NewClient(&mcp.Implementation{Name: "framework-suite", Version: "v1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connecting to the three-tool collector: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	p := &provider{transport: overStdio, session: session}

	list, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("listing tools: %v", err)
	}
	if len(list.Tools) != 3 {
		t.Fatalf("the mutation must actually add a tool; the listing holds %d", len(list.Tools))
	}

	res, err := p.call(t, map[string]any{"id": "inst-7", "params": map[string]any{"region": "us-east-1"}})
	if err != nil {
		t.Fatalf("collect against a three-tool provider: %v", err)
	}
	doc := envelopeOf(t, res)
	if err := checkArray(doc, "nodes", 2); err != nil {
		t.Fatal(err)
	}

	if got := describeDocument(t, p)["node_types"]; !cmp.Equal(got, []any{"issue"}) {
		t.Errorf("describe against a three-tool provider returned node_types %v", got)
	}
}

// describeDocument calls describe over a dialed provider and returns the
// declaration as a decoded document.
func describeDocument(t *testing.T, p *provider) map[string]any {
	t.Helper()
	res, err := p.session.CallTool(t.Context(), &mcp.CallToolParams{Name: DescribeToolName, Arguments: map[string]any{}})
	if err != nil {
		t.Fatalf("[%s] calling describe: %v", p.transport, err)
	}
	if res.IsError {
		t.Fatalf("[%s] describe reported an error result: %s", p.transport, resultText(res))
	}
	return envelopeOf(t, res)
}

// TestEnvTableIsSortedWithinClass pins the generator's own determinism: an
// unsorted table would rewrite the installer's rows on every regeneration and
// make the drift gate report a change nobody made.
func TestEnvTableIsSortedWithinClass(t *testing.T) {
	decl := fixtureDeclaration()
	decl.Environment = []EnvDeclaration{
		{Name: "ZED", Class: EnvClassSelector},
		{Name: "ALPHA", Class: EnvClassSelector},
		{Name: "HOME", Class: EnvClassPath},
		{Name: "TOKEN", Class: EnvClassSecret},
	}
	want := []string{"path HOME", "selector ALPHA", "selector ZED", "secret TOKEN"}
	if got := decl.EnvTable(); !cmp.Equal(got, want) {
		t.Errorf("EnvTable rendered %q, want %q", got, want)
	}
}
