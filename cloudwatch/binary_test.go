// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
)

// binary_test.go — THE MODULE'S OWN main(), run as the program.
//
// Every other program run here goes through a collector whose CloudWatch
// client serves recorded pages. These rows run main() itself, with the
// collector value it ships, so a main wired to the wrong collector, or a
// declaration that does not validate, fails here.

// TestTheProgramRegistersTheLogVocabularyAndTheCloudContext: main()'s
// --print-settings exits 0 and prints the settings a run registers, which
// declare the five node types this collector emits and ask for the aws and k8s
// families with the resource_type metadata key and both edge fields.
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
	for _, want := range []string{nodeLogTemplate, nodeLogStream, nodeLogChunk, nodeLogLabel, nodeProxy} {
		if !slices.Contains(nodeTypes, want) {
			t.Errorf("the registration declares no %q node type: %v", want, nodeTypes)
		}
	}
	for _, family := range []string{familyAWS, familyK8s} {
		req := settings.GetContext()[family]
		if req == nil {
			t.Errorf("the registration asks for no %q context, so no proxy or correlation is ever emitted: %v",
				family, settings.GetContext())
			continue
		}
		if !slices.Contains(req.GetMetadataKeys(), metaResourceType) {
			t.Errorf("the %q context asks for metadata keys %v, without %q", family, req.GetMetadataKeys(), metaResourceType)
		}
		if !slices.Contains(req.GetEdgeFields(), "from_id") || !slices.Contains(req.GetEdgeFields(), "to_id") {
			t.Errorf("the %q context asks for edge fields %v, without both endpoints", family, req.GetEdgeFields())
		}
	}
}

// TestTheProgramRefusesBadParamsThenNamesTheCredentialChain runs main() against
// a service with an environment that leaves the AWS credential chain nothing to
// read. A collect naming no log group exits 1 naming the missing key; one naming
// max_entries 0 exits 1 naming the parameter and telling the caller to omit the
// key; the same collect with a log group and no bound reaches the walk, which
// exits 1 naming the credential chain. None of them finishes a collection.
//
// AN EMPTY ENVIRONMENT IS NOT ENOUGH. With HOME absent, the AWS SDK resolves the
// home directory from the user database instead, so on a machine whose operator
// has a shared credentials file the chain would still find it. Naming both
// shared files at paths that do not exist and disabling the EC2 instance
// metadata step leaves the chain nothing to read, and the proxy variables point
// any other request at a closed port.
func TestTheProgramRefusesBadParamsThenNamesTheCredentialChain(t *testing.T) {
	for _, row := range []struct {
		params      string
		wants       []string
		mustNotName []string
	}{
		{params: `{}`, wants: []string{"log_groups"}},
		{params: `{"log_groups": ["/g"], "max_entries": 0}`, wants: []string{"max_entries", "omit the key"}},
		{params: `{"log_groups": ["/g"]}`, wants: []string{"credential", "chain"}, mustNotName: []string{"log_groups", "max_entries"}},
	} {
		svc := collectortest.NewService(t)
		dir := t.TempDir()
		got := runProgram(t, []string{
			programModeEnv + "=" + modeMain,
			"PATH=" + os.Getenv("PATH"),
			"KNOWLEDGE_CLIENT_URL=" + svc.URL,
			"KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token,
			"AWS_SHARED_CREDENTIALS_FILE=" + filepath.Join(dir, "absent-credentials"),
			"AWS_CONFIG_FILE=" + filepath.Join(dir, "absent-config"),
			"AWS_EC2_METADATA_DISABLED=true",
			"HTTPS_PROXY=http://127.0.0.1:9",
			"HTTP_PROXY=http://127.0.0.1:9",
			"https_proxy=http://127.0.0.1:9",
			"http_proxy=http://127.0.0.1:9",
		}, "--graph-name", "requirements", "--params", row.params)
		if got.code != 1 {
			t.Errorf("params %s: exit %d, want 1: %s", row.params, got.code, got.stderr)
		}
		for _, want := range row.wants {
			if !strings.Contains(strings.ToLower(got.stderr), strings.ToLower(want)) {
				t.Errorf("params %s: the refusal does not name %q: %s", row.params, want, got.stderr)
			}
		}
		for _, name := range row.mustNotName {
			if strings.Contains(got.stderr, name) {
				t.Errorf("params %s: a collect naming its log group and no bound was refused for %s: %s",
					row.params, name, got.stderr)
			}
		}
		if cols := svc.Collections(); len(cols) != 1 || cols[0].Finished {
			t.Errorf("params %s: collections %+v, want one that was not finished", row.params, cols)
		}
	}
}
