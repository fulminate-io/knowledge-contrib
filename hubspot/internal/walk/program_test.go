// SPDX-License-Identifier: Apache-2.0

package walk_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"

	"github.com/fulminate-io/knowledge-contrib/hubspot/internal/hubapi"
	"github.com/fulminate-io/knowledge-contrib/hubspot/internal/walk"
)

// programModeEnv switches this test binary into the collector program, its
// walk reading the fixture at the URL in fixtureURLEnv.
const (
	programModeEnv = "HUBSPOT_COLLECTOR_WALK_PROGRAM_MODE"
	fixtureURLEnv  = "HUBSPOT_COLLECTOR_WALK_FIXTURE_URL"
)

func TestMain(m *testing.M) {
	if os.Getenv(programModeEnv) == "1" {
		base := os.Getenv(fixtureURLEnv)
		collector := walk.Collector{Client: func(token string) *hubapi.Client {
			return hubapi.NewAt(base, http.DefaultClient, token)
		}}
		os.Exit(collectorclient.Main(collectorclient.Spec{Name: "hubspot", Summary: "HubSpot CRM records and their associations"}, collector))
	}
	os.Exit(m.Run())
}

// runProgram runs the collector program with --graph-name acme and params,
// its walk reading fixture f and its collection sent to svc, and returns its
// exit status and what it wrote to stderr.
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
	cmd := exec.Command(self, "--graph-name", "acme", "--params", params)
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
	if !errors.As(runErr, &exit) {
		t.Fatalf("running the program: %v\nstdout: %s\nstderr: %s", runErr, out, errOut)
	}
	return exit.ExitCode(), string(errOut)
}

// TestTheProgramSendsItsWalkToTheService runs the collector program against a
// collector service with the records, list and search of the corpus, the
// search's filter groups included: it exits 0, and the one finished, complete
// collection of hubspot/acme holds the corpus's 16 nodes and no row carries the
// token.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	f := newFixture(t, corpus())
	svc := collectortest.NewService(t)
	params, err := json.Marshal(map[string]any{
		"companies": []string{"101"},
		"contacts":  []string{"201"},
		"deals":     []string{"301"},
		"lists":     []string{"7"},
		"searches": []any{map[string]any{"object_type": "contacts", "filter_groups": []any{map[string]any{"filters": []any{
			map[string]any{"propertyName": "lifecyclestage", "operator": "EQ", "value": "customer"}}}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if code, errOut := runProgram(t, f, svc, string(params)); code != 0 {
		t.Fatalf("the program exited %d: %s", code, errOut)
	}

	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || !cols[0].Complete || cols[0].GraphType != "hubspot" || cols[0].GraphName != "acme" {
		t.Fatalf("collections = %+v, want one finished complete collection of hubspot/acme", cols)
	}
	if len(cols[0].Nodes) != 16 {
		t.Errorf("the collection holds %d nodes, want the corpus's 16: 2 companies, 6 contacts, a deal, 6 engagement and ticket records and a list", len(cols[0].Nodes))
	}
	for _, n := range cols[0].Nodes {
		if strings.Contains(n.String(), fixtureToken) {
			t.Errorf("node %s carries the token", n.GetId())
		}
	}
	for _, e := range cols[0].Edges {
		if strings.Contains(e.String(), fixtureToken) {
			t.Errorf("edge %s -> %s carries the token", e.GetFromId(), e.GetToId())
		}
	}
}

// TestAFiveHundredBodyCutInsideACharacterEndsAsAnIncompleteCollection runs the
// program with list 7's second membership page answering 502 with a body that
// is not HubSpot's error object and whose 4096-byte cut ends inside the
// two-byte é: it exits 0, and the one finished collection is incomplete, holds
// the member read before the failure, and its reason names the 502 and carries
// the cut byte as \xc3 with no U+FFFD.
func TestAFiveHundredBodyCutInsideACharacterEndsAsAnIncompleteCollection(t *testing.T) {
	body := strings.Repeat("x", 4095) + "é" + "tail"
	routes := withRoute(membersKey("CAE"), answer{status: http.StatusBadGateway, body: body})
	routes[readKey("contacts", "102")] = []answer{ok(batch(record("102", map[string]string{"firstname": "Grace"})))}
	f := newFixture(t, routes)
	svc := collectortest.NewService(t)
	if code, errOut := runProgram(t, f, svc, `{"companies": ["101"], "lists": ["7"]}`); code != 0 {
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
		kept = kept || n.GetId() == "hubspot:contacts:102"
	}
	if !kept {
		t.Errorf("the collection does not hold hubspot:contacts:102, the list member read before the 502")
	}
}
