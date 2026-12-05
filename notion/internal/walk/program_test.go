// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"

	"github.com/fulminate-io/knowledge-contrib/notion/internal/notionapi"
	"github.com/fulminate-io/knowledge-contrib/notion/internal/walk"
)

// programModeEnv switches this test binary into the collector program, its
// walk reading the fixture at the URL in fixtureURLEnv.
const (
	programModeEnv = "NOTION_COLLECTOR_WALK_PROGRAM_MODE"
	fixtureURLEnv  = "NOTION_COLLECTOR_WALK_FIXTURE_URL"
)

func TestMain(m *testing.M) {
	if os.Getenv(programModeEnv) == "1" {
		base := os.Getenv(fixtureURLEnv)
		collector := walk.Collector{Client: func(token string) *notionapi.Client {
			return notionapi.NewAt(base, http.DefaultClient, token)
		}}
		os.Exit(collectorclient.Main(collectorclient.Spec{Name: "notion", Summary: "Notion pages, databases and comments"}, collector))
	}
	os.Exit(m.Run())
}

// runProgram runs the collector program with --graph-name acme and params,
// its walk reading fixture f and its collection sent to svc, and returns its
// exit status and what it wrote to stderr. The program is killed when
// untilTestDeadline's context ends, and the row then fails with what the
// program wrote.
func runProgram(t *testing.T, f *fixture, svc *collectortest.Service, params string) (int, string) {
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
	cmd := exec.CommandContext(untilTestDeadline(t), self, "--graph-name", "acme", "--params", params)
	cmd.Env = []string{
		programModeEnv + "=1",
		fixtureURLEnv + "=" + f.server.URL,
		walk.TokenVariable + "=" + fixtureToken,
		"KNOWLEDGE_CLIENT_URL=" + svc.URL,
		"KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token,
		"PATH=" + os.Getenv("PATH"),
	}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	runErr := cmd.Run()
	_ = stdout.Close()
	_ = stderr.Close()
	out, _ := os.ReadFile(stdoutPath)
	errOut, _ := os.ReadFile(stderrPath)
	if runErr == nil {
		return 0, string(errOut)
	}
	var exit *exec.ExitError
	if !errors.As(runErr, &exit) || exit.ExitCode() < 0 {
		t.Fatalf("running the program: %v\nstdout: %s\nstderr: %s", runErr, out, errOut)
	}
	return exit.ExitCode(), string(errOut)
}

// TestTheProgramSendsItsWalkToTheService runs the collector program against a
// collector service with every target of the corpus, the data source filter
// object included: it exits 0, and the one finished, complete collection of
// notion/acme holds the corpus's 7 page nodes and no row carries the token.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	f := newFixture(t, corpus())
	svc := collectortest.NewService(t)
	params, err := json.Marshal(map[string]any{
		"pages":        []string{pageRoadmap},
		"descendants":  true,
		"databases":    []string{databaseTasks},
		"data_sources": []any{map[string]any{"id": sourceArchive, "filter": map[string]any{"property": "Status", "select": map[string]any{"equals": "Done"}}}},
		"title_search": []string{"roadmap"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if code, errOut := runProgram(t, f, svc, string(params)); code != 0 {
		t.Fatalf("the program exited %d: %s", code, errOut)
	}

	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || !cols[0].Complete || cols[0].GraphType != "notion" || cols[0].GraphName != "acme" {
		t.Fatalf("collections = %+v, want one finished complete collection of notion/acme", cols)
	}
	pages := 0
	for _, n := range cols[0].Nodes {
		if n.GetType() == walk.NodePage {
			pages++
		}
		if strings.Contains(n.String(), fixtureToken) {
			t.Errorf("node %s carries the token", n.GetId())
		}
	}
	if pages != 7 {
		t.Errorf("the collection holds %d page nodes, want the corpus's 7", pages)
	}
	for _, e := range cols[0].Edges {
		if strings.Contains(e.String(), fixtureToken) {
			t.Errorf("edge %s -> %s carries the token", e.GetFromId(), e.GetToId())
		}
	}
}

// TestAFiveHundredBodyCutInsideACharacterEndsAsAnIncompleteCollection runs the
// program with the roadmap page's second block page answering 502 with a body
// that is not Notion's error object and whose 4096-byte cut ends inside the
// two-byte é: it exits 0, and the one finished collection is incomplete, holds
// the roadmap page with the blocks read before the failure, and its reason
// names the 502 and carries the cut byte as \xc3 with no U+FFFD.
func TestAFiveHundredBodyCutInsideACharacterEndsAsAnIncompleteCollection(t *testing.T) {
	body := strings.Repeat("x", 4095) + "é" + "tail"
	f := newFixture(t, withRoute(blocksKey(pageRoadmap, "c2Vjb25kLXBhZ2U"), answer{status: http.StatusBadGateway, body: body}))
	svc := collectortest.NewService(t)
	if code, errOut := runProgram(t, f, svc, `{"pages": ["`+pageRoadmap+`"]}`); code != 0 {
		t.Fatalf("the program exited %d, want 0: %s", code, errOut)
	}

	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || cols[0].Complete {
		t.Fatalf("collections = %+v, want one finished incomplete collection", cols)
	}
	reason := cols[0].IncompleteReason
	if !strings.Contains(reason, "502") || !strings.Contains(reason, `x\xc3`) || strings.ContainsRune(reason, '�') {
		t.Errorf("the incomplete reason %q does not name the 502 with the cut byte written as \\xc3 and no U+FFFD", reason)
	}
	kept := false
	for _, n := range cols[0].Nodes {
		kept = kept || (n.GetId() == "notion:page:"+pageRoadmap && strings.Contains(n.GetContent(), "Lacinato kale"))
	}
	if !kept {
		t.Errorf("the collection does not hold the roadmap page with the first block page's text")
	}
}

// untilTestDeadline returns a context that ends when a tenth of the time left
// before go test's deadline remains, or t.Context when the test has no deadline.
func untilTestDeadline(t *testing.T) context.Context {
	t.Helper()
	deadline, ok := t.Deadline()
	if !ok {
		return t.Context()
	}
	margin := time.Until(deadline) / 10
	ctx, cancel := context.WithDeadline(t.Context(), deadline.Add(-margin))
	t.Cleanup(cancel)
	return ctx
}
