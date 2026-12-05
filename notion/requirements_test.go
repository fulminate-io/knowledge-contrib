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

// requirements_test.go — the Notion collector ticket's requirement rows that
// the program states: the types its registration declares, the params a
// collect takes, and what a collect naming no target or carrying no token
// answers. The program each row runs is this test binary running the module's
// own main(), so a row names no package or type of the module.

// reqChildEnv switches this test binary into the collector program.
const reqChildEnv = "KNOWLEDGE_NOTION_REQUIREMENTS_CHILD"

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

// reqPlaceholderPage is a well-formed Notion id that names no page or
// database.
const reqPlaceholderPage = "0123456789abcdef0123456789abcdef"

// TestRequirement3_TheRegistrationDeclaresPagesDatabasesAndComments is
// requirement 3: the collector's registration declares the pages, databases
// and comments it emits, and the relations between them.
func TestRequirement3_TheRegistrationDeclaresPagesDatabasesAndComments(t *testing.T) {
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
		{noun: "pages", pattern: `(?i)page`},
		{noun: "databases", pattern: `(?i)database|data_?source`},
		{noun: "comments", pattern: `(?i)comment`},
	} {
		if !reqTypesMatch(nodeTypes, want.pattern) {
			t.Errorf("the registration declares no node type for %s: node_types %v", want.noun, nodeTypes)
		}
	}
	if len(edgeTypes) == 0 {
		t.Errorf("the registration declares no edge type, so the relations between pages, databases, entries and comments are not declared")
	}
}

// TestRequirement1_TheTargetIsPagesWithOptionalDescendantsOrDatabases is
// requirement 1's selection: params naming pages, with or without their
// descendants, or databases reach the walk, which then refuses the collect for
// its missing token rather than for its params.
func TestRequirement1_TheTargetIsPagesWithOptionalDescendantsOrDatabases(t *testing.T) {
	for _, params := range []string{
		`{"pages": ["` + reqPlaceholderPage + `"]}`,
		`{"pages": ["` + reqPlaceholderPage + `"], "descendants": true}`,
		`{"databases": ["` + reqPlaceholderPage + `"]}`,
	} {
		_, env := reqService(t)
		got := reqRun(t, env, "--graph-name", "requirements", "--params", params)
		if got.code != 1 || !strings.Contains(got.stderr, "NOTION_API_KEY") {
			t.Errorf("params %s: exit %d, stderr %q; want the walk to refuse the collect for NOTION_API_KEY", params, got.code, got.stderr)
		}
	}
}

// TestRequirement1_ACollectNamingNoTargetIsRefused is requirement 1's refusal:
// a collect that names no page, database, data source or title search is
// refused naming the params it needs, and nothing is collected.
func TestRequirement1_ACollectNamingNoTargetIsRefused(t *testing.T) {
	targets := []string{"params.pages", "params.databases", "params.data_sources", "params.title_search"}
	for _, params := range []string{
		`{}`,
		`{"pages": []}`,
		`{"databases": []}`,
		`{"data_sources": []}`,
		`{"title_search": []}`,
		`{"pages": [], "databases": [], "data_sources": [], "title_search": []}`,
	} {
		svc, env := reqService(t)
		got := reqRun(t, append(env, "NOTION_API_KEY=requirements-placeholder-not-a-token"), "--graph-name", "requirements", "--params", params)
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
