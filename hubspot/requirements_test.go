// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
)

// requirements_test.go — the HubSpot collector ticket's requirement rows that
// the program states: the types its registration declares, the params a
// collect takes, and what a collect naming no target or carrying no token
// answers. The program each row runs is this test binary running the module's
// own main(), so a row names no package or type of the module.

// reqChildEnv switches this test binary into the collector program.
const reqChildEnv = "KNOWLEDGE_HUBSPOT_REQUIREMENTS_CHILD"

func init() {
	if os.Getenv(reqChildEnv) == "1" {
		main()
	}
}

// reqResult is one run of the program.
type reqResult struct {
	code           int
	stdout, stderr string
}

// reqRun runs the program with args and exactly the environment given here
// plus PATH and every proxy variable pointed at a closed local port, its
// output captured to files.
func reqRun(t *testing.T, env []string, args ...string) reqResult {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("resolving the test binary: %v", err)
	}
	dir := t.TempDir()
	stdoutPath, stderrPath := filepath.Join(dir, "stdout"), filepath.Join(dir, "stderr")
	stdout, err := os.Create(stdoutPath)
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := os.Create(stderrPath)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, args...)
	cmd.Env = append([]string{
		reqChildEnv + "=1",
		"PATH=" + os.Getenv("PATH"),
		"HTTPS_PROXY=http://127.0.0.1:9",
		"HTTP_PROXY=http://127.0.0.1:9",
		"https_proxy=http://127.0.0.1:9",
		"http_proxy=http://127.0.0.1:9",
	}, env...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = stdout, stderr
	runErr := cmd.Run()
	_ = stdout.Close()
	_ = stderr.Close()
	out, _ := os.ReadFile(stdoutPath)
	errOut, _ := os.ReadFile(stderrPath)
	code := 0
	if runErr != nil {
		var exit *exec.ExitError
		if !errors.As(runErr, &exit) {
			t.Fatalf("running the program: %v", runErr)
		}
		code = exit.ExitCode()
	}
	return reqResult{code: code, stdout: string(out), stderr: string(errOut)}
}

// reqService is a collector service and the two variables that point the
// program at it.
func reqService(t *testing.T) (*collectortest.Service, []string) {
	t.Helper()
	svc := collectortest.NewService(t)
	return svc, []string{"KNOWLEDGE_CLIENT_URL=" + svc.URL, "KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token}
}

// reqTypesMatch reports whether any declared type matches the pattern.
func reqTypesMatch(types []string, pattern string) bool {
	return slices.ContainsFunc(types, regexp.MustCompile(pattern).MatchString)
}

// TestRequirement3_TheRegistrationDeclaresTheRecordsAndTheirAssociations is
// requirement 3: the collector's registration declares the contacts,
// companies, deals, tickets and engagements it emits, and their associations.
func TestRequirement3_TheRegistrationDeclaresTheRecordsAndTheirAssociations(t *testing.T) {
	got := reqRun(t, nil, "--print-settings")
	settings := &knowledgev1.CollectorGraphSettings{}
	if got.code != 0 {
		t.Fatalf("--print-settings exited %d: %s", got.code, got.stderr)
	}
	if err := protojson.Unmarshal([]byte(got.stdout), settings); err != nil {
		t.Fatalf("decoding the printed settings: %v\n%s", err, got.stdout)
	}
	nodeTypes, edgeTypes := settings.GetVocabulary().GetNodeTypes(), settings.GetVocabulary().GetEdgeTypes()
	for _, want := range []struct{ noun, pattern string }{
		{noun: "contacts", pattern: `(?i)contact`},
		{noun: "companies", pattern: `(?i)compan`},
		{noun: "deals", pattern: `(?i)deal`},
		{noun: "tickets", pattern: `(?i)ticket`},
		{noun: "calls", pattern: `(?i)call`},
		{noun: "emails", pattern: `(?i)email`},
		{noun: "meetings", pattern: `(?i)meeting`},
		{noun: "notes", pattern: `(?i)note`},
		{noun: "tasks", pattern: `(?i)task`},
	} {
		if !reqTypesMatch(nodeTypes, want.pattern) {
			t.Errorf("the registration declares no node type for %s: node_types %v", want.noun, nodeTypes)
		}
	}
	if len(edgeTypes) == 0 {
		t.Errorf("the registration declares no edge type, so the associations between records are not declared")
	}
}

// TestRequirement1_TheTargetIsCompaniesContactsDealsOrLists is requirement 1's
// selection: params naming companies, contacts, deals or lists reach the walk,
// which then refuses the collect for its missing token rather than for its
// params.
func TestRequirement1_TheTargetIsCompaniesContactsDealsOrLists(t *testing.T) {
	for _, params := range []string{
		`{"companies": ["1234567890"]}`,
		`{"contacts": ["1234567890"]}`,
		`{"deals": ["1234567890"]}`,
		`{"lists": ["1234567890"]}`,
	} {
		_, env := reqService(t)
		got := reqRun(t, env, "--graph-name", "requirements", "--params", params)
		if got.code != 1 || !strings.Contains(got.stderr, "HUBSPOT_ACCESS_TOKEN") {
			t.Errorf("params %s: exit %d, stderr %q; want the walk to refuse the collect for HUBSPOT_ACCESS_TOKEN", params, got.code, got.stderr)
		}
	}
}

// TestRequirement1_ACollectNamingNoTargetIsRefused is requirement 1's refusal:
// a collect that names no company, contact, deal, ticket, list or search is
// refused naming the params it needs, and nothing is collected.
func TestRequirement1_ACollectNamingNoTargetIsRefused(t *testing.T) {
	targets := []string{"params.companies", "params.contacts", "params.deals", "params.tickets", "params.lists", "params.searches"}
	for _, params := range []string{
		`{}`,
		`{"companies": []}`,
		`{"contacts": []}`,
		`{"deals": []}`,
		`{"tickets": []}`,
		`{"lists": []}`,
		`{"searches": []}`,
		`{"companies": [], "contacts": [], "deals": [], "tickets": [], "lists": [], "searches": []}`,
	} {
		svc, env := reqService(t)
		got := reqRun(t, append(env, "HUBSPOT_ACCESS_TOKEN=requirements-placeholder-not-a-token"), "--graph-name", "requirements", "--params", params)
		if got.code != 1 {
			t.Errorf("params %s: a collect naming no target exited %d, want 1: %s", params, got.code, got.stderr)
		}
		for _, target := range targets {
			if !strings.Contains(got.stderr, target) {
				t.Errorf("params %s: the refusal does not name %s: %s", params, target, got.stderr)
			}
		}
		if cols := svc.Collections(); len(cols) != 1 || cols[0].Finished {
			t.Errorf("params %s: collections %+v, want one that was not finished", params, cols)
		}
	}
}
