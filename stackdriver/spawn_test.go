// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
)

// spawn_test.go — the program as a person runs it: its registration and the
// refusals its params decode into, through a real child process against a
// collector service.

// TestTheProgramRegistersTheLogVocabularyAndTheCloudContext: the module's own
// main() prints, under --print-settings, the settings a run registers, which
// declare the five node types this collector emits and ask for the aws, azure
// and k8s families with the symbol_name field, the name and service metadata
// keys and both edge fields.
func TestTheProgramRegistersTheLogVocabularyAndTheCloudContext(t *testing.T) {
	got := runProgram(t, []string{programModeEnv + "=" + modeMain, "PATH=" + os.Getenv("PATH")}, "--print-settings")
	if got.code != 0 {
		t.Fatalf("--print-settings exited %d: %s", got.code, got.stderr)
	}
	settings := &knowledgev1.CollectorGraphSettings{}
	if err := protojson.Unmarshal([]byte(got.stdout), settings); err != nil {
		t.Fatalf("decoding the printed settings: %v\n%s", err, got.stdout)
	}
	nodeTypes := settings.GetVocabulary().GetNodeTypes()
	for _, want := range []string{nodeTypeLogTemplate, nodeTypeLogStream, nodeTypeLogChunk, nodeTypeLogLabel, nodeTypeProxy} {
		if !slices.Contains(nodeTypes, want) {
			t.Errorf("the registration declares no %q node type: %v", want, nodeTypes)
		}
	}
	for _, family := range []string{familyAWS, familyAzure, familyK8s} {
		req := settings.GetContext()[family]
		if req == nil {
			t.Errorf("the registration asks for no %q context, so no proxy or correlation is ever emitted: %v",
				family, settings.GetContext())
			continue
		}
		if !slices.Contains(req.GetNodeFields(), "symbol_name") {
			t.Errorf("the %q context asks for node fields %v, without symbol_name", family, req.GetNodeFields())
		}
		for _, key := range []string{metaName, metaService} {
			if !slices.Contains(req.GetMetadataKeys(), key) {
				t.Errorf("the %q context asks for metadata keys %v, without %q", family, req.GetMetadataKeys(), key)
			}
		}
		if !slices.Contains(req.GetEdgeFields(), "from_id") || !slices.Contains(req.GetEdgeFields(), "to_id") {
			t.Errorf("the %q context asks for edge fields %v, without both endpoints", family, req.GetEdgeFields())
		}
	}
}

// TestARunWithNoParamsReachesTheWalk: a run given no --params decodes the zero
// params and reaches the walk, which refuses it on its own terms because this
// collector needs a project: exit 1, naming project, and no collection is
// finished.
func TestARunWithNoParamsReachesTheWalk(t *testing.T) {
	svc := collectortest.NewService(t)
	got := runProgram(t, serviceEnv(modeRecorded, svc), "--graph-name", "fulminate-services")
	if got.code != 1 || !strings.Contains(got.stderr, "project") {
		t.Errorf("a run with no params exited %d with %q; want 1 naming the missing project", got.code, got.stderr)
	}
	if cols := svc.Collections(); len(cols) != 1 || cols[0].Finished {
		t.Errorf("collections %+v, want one that was not finished", cols)
	}
}

// TestTheBoundsThreeInputsBehaveDifferently drives the absent, null, zero,
// negative and positive spellings of max_entries through the program's own
// params decoding, because the distinction between them is a property of the
// DECODE: absent and null are unbounded and collect, zero and negative exit 1
// naming the field, and a positive bound collects.
func TestTheBoundsThreeInputsBehaveDifferently(t *testing.T) {
	for _, tc := range []struct {
		name      string
		params    string
		wantError bool
	}{
		{name: "absent is unbounded", params: `{"project": "p"}`},
		{name: "null reads as absent", params: `{"project": "p", "max_entries": null}`},
		{name: "an explicit zero is refused", params: `{"project": "p", "max_entries": 0}`, wantError: true},
		{name: "a negative is refused", params: `{"project": "p", "max_entries": -1}`, wantError: true},
		{name: "a positive is honored", params: `{"project": "p", "max_entries": 3}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := collectortest.NewService(t)
			got := runProgram(t, serviceEnv(modeRecorded, svc), "--graph-name", "fulminate-services", "--params", tc.params)
			if tc.wantError {
				if got.code != 1 || !strings.Contains(got.stderr, "max_entries") {
					t.Fatalf("exit %d with %q; want 1 naming max_entries", got.code, got.stderr)
				}
				return
			}
			if got.code != 0 {
				t.Fatalf("exit %d with %q; want the collection accepted", got.code, got.stderr)
			}
			if cols := svc.Collections(); len(cols) != 1 || !cols[0].Finished {
				t.Fatalf("collections %+v, want one finished collection", cols)
			}
		})
	}
}
