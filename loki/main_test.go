// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
	"github.com/fulminate-io/knowledge-contrib/loki/internal/collect"
)

// main_test.go — the PROGRAM arm.
//
// THE PROGRAM UNDER TEST IS THIS TEST BINARY re-executed: TestMain reads one
// switch variable and, when it is set, runs the module's own main() with the
// real collector instead of running tests. The child reads a fake Loki served
// by the test and sends what it built to a recording collector service.

// programModeEnv switches this binary from "run tests" to "be the program".
const programModeEnv = "KN_LOKI_COLLECTOR_PROGRAM_MODE"

// TestMain runs this package's tests under an EMPTY goleak allowlist, or runs
// main() when the switch is set.
func TestMain(m *testing.M) {
	if os.Getenv(programModeEnv) == "main" {
		main()
	}
	collectortest.VerifyNoGoroutineLeaks(m)
}

// programRun is one run of the program: its exit status and its output.
type programRun struct {
	code           int
	stdout, stderr string
}

// runProgram runs main() in a child process against svc with args, from a
// scratch directory, its output captured to files. The child's environment
// holds the switch, PATH and the two collector service variables and nothing
// else, so no LOKI_ variable of the machine running the suite reaches it.
func runProgram(t *testing.T, svc *collectortest.Service, args ...string) programRun {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("locating this test binary: %v", err)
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
	cmd := exec.CommandContext(t.Context(), self, args...)
	cmd.Env = []string{
		programModeEnv + "=main",
		"PATH=" + os.Getenv("PATH"),
		"KNOWLEDGE_CLIENT_URL=" + svc.URL,
		"KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token,
	}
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
	return programRun{code: code, stdout: string(out), stderr: string(errOut)}
}

// windowParams is the params JSON of a collect of address over the one window
// every fake Loki here answers.
func windowParams(address string) string {
	return `{"address": "` + address + `", "start": "2026-09-07T12:00:00Z", "end": "2026-09-07T13:00:01Z"}`
}

// checkoutLoki serves one stream, app=checkout, holding one line.
func checkoutLoki(t *testing.T) *httptest.Server {
	t.Helper()
	end := time.Date(2026, 9, 7, 13, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "success",
			"data": map[string]any{"result": []map[string]any{{
				"stream": map[string]string{"app": "checkout", "instance": "host-3"},
				"values": [][]string{{strconv.FormatInt(end.UnixNano(), 10), "disk pressure detected"}},
			}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

// declaredContext is a context answer holding one graph, acct-1, of the first
// family this module declares, carrying one resource of the node type that
// family's collector emits.
func declaredContext(id, symbolName string) map[string]*knowledgev1.CollectorContextFamily {
	family := collect.DeclaredForeignContext().Families()[0]
	return map[string]*knowledgev1.CollectorContextFamily{family: {Graphs: []*knowledgev1.CollectorContextGraph{{
		GraphName: "acct-1",
		Nodes: []*knowledgev1.CollectorContextNode{{
			Id: id, Type: collect.DeclaredForeignContext()[family].NodeTypes[0], SymbolName: symbolName,
		}},
	}}}}
}

// registeredFamilies are the context families this collector's registration
// asks for.
var registeredFamilies = []string{"aws", "azure", "k8s"}

// collected runs main() against a service holding ctx, which answers at
// BeginCollect what the registration declared of it, and returns the one
// finished, complete collection of loki/my-graph it sent. The registration must
// ask for exactly registeredFamilies.
func collected(t *testing.T, params string, ctx map[string]*knowledgev1.CollectorContextFamily) collectortest.Collection {
	t.Helper()
	svc := collectortest.NewService(t)
	svc.Context = ctx
	got := runProgram(t, svc, "--graph-name", "my-graph", "--params", params)
	if got.code != 0 {
		t.Fatalf("the program exited %d\nstdout: %s\nstderr: %s", got.code, got.stdout, got.stderr)
	}
	regs := svc.Registrations()
	if len(regs) != 1 {
		t.Fatalf("the program made %d Register calls, want 1", len(regs))
	}
	if families := slices.Sorted(maps.Keys(regs[0].GetSettings().GetContext())); !slices.Equal(families, registeredFamilies) {
		t.Errorf("the registration asks for the context families %v, want %v", families, registeredFamilies)
	}
	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || !cols[0].Complete || cols[0].GraphType != "loki" || cols[0].GraphName != "my-graph" {
		t.Fatalf("collections = %+v, want one finished, complete collection of loki/my-graph; stderr: %s", cols, got.stderr)
	}
	return cols[0]
}

func nodesOfType(c collectortest.Collection, want string) []*knowledgev1.CollectorNode {
	var out []*knowledgev1.CollectorNode
	for _, n := range c.Nodes {
		if n.GetType() == want {
			out = append(out, n)
		}
	}
	return out
}

func edgesOfType(c collectortest.Collection, want string) []*knowledgev1.CollectorEdge {
	var out []*knowledgev1.CollectorEdge
	for _, e := range c.Edges {
		if e.GetType() == want {
			out = append(out, e)
		}
	}
	return out
}

// TestTheProgramSendsItsWalkToTheService runs main() against a fake Loki and a
// service holding the resource the stream's app label names: the registration
// asks for the aws, azure and k8s families, the program exits 0, and the one
// finished, complete collection of loki/my-graph carries the log graph, the
// proxy for that resource and the EMITTED_BY edge from the label to it, and
// each chunk's content reaches the service as the base64 of a zstd frame.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	loki := checkoutLoki(t)
	c := collected(t, windowParams(loki.URL), declaredContext("i-0abc123", "checkout"))

	for _, want := range []string{"log-template", "log-stream", "log-chunk", "log-label"} {
		if len(nodesOfType(c, want)) == 0 {
			t.Errorf("the collection carries no %s node", want)
		}
	}
	for _, chunk := range nodesOfType(c, "log-chunk") {
		if got := chunk.GetMetadata()["content_encoding"]; got != "base64+zstd" {
			t.Errorf("chunk %s content_encoding = %q, want base64+zstd", chunk.GetId(), got)
		}
		frame, err := base64.StdEncoding.DecodeString(chunk.GetContent())
		if err != nil {
			t.Errorf("chunk %s content did not reach the service as standard base64: %v", chunk.GetId(), err)
			continue
		}
		if !bytes.HasPrefix(frame, []byte{0x28, 0xb5, 0x2f, 0xfd}) {
			t.Errorf("chunk %s content decodes to %d bytes that are not a zstd frame", chunk.GetId(), len(frame))
		}
	}
	proxies := nodesOfType(c, "proxy")
	if len(proxies) != 1 || proxies[0].GetId() != "proxy:cloud:acct-1:i-0abc123" {
		t.Fatalf("proxy nodes = %v, want the one for the declared resource; the context did not reach the walk", proxies)
	}
	for key, want := range map[string]string{
		"foreign_graph": "cloud", "foreign_id": "i-0abc123", "account": "acct-1", "foreign_type": "log-label",
	} {
		if got := proxies[0].GetMetadata()[key]; got != want {
			t.Errorf("proxy metadata %s = %q, want %q", key, got, want)
		}
	}
	emitted := edgesOfType(c, "EMITTED_BY")
	if len(emitted) != 1 || emitted[0].GetFromId() != "log-label:app=checkout" ||
		emitted[0].GetToId() != "proxy:cloud:acct-1:i-0abc123" {
		t.Fatalf("EMITTED_BY edges = %v, want the one from the label node to the proxy", emitted)
	}
	// IT IS AN OWN-GRAPH EDGE: both endpoints are ids of this collection.
	if emitted[0].GetTargetGraph() != "" || emitted[0].GetSourceGraph() != "" {
		t.Fatalf("EMITTED_BY names a foreign graph (source %q, target %q); the proxy is a node of this collection",
			emitted[0].GetSourceGraph(), emitted[0].GetTargetGraph())
	}
}

// TestTheProgramRegistersTheLogVocabularyAndTheCloudContext: main()'s
// --print-settings prints the settings a run registers, which declare the log
// node types and ask for every family this module declares, each with the
// symbol_name field and the name and service metadata keys.
func TestTheProgramRegistersTheLogVocabularyAndTheCloudContext(t *testing.T) {
	svc := collectortest.NewService(t)
	got := runProgram(t, svc, "--print-settings")
	if got.code != 0 {
		t.Fatalf("--print-settings exited %d: %s", got.code, got.stderr)
	}
	settings := &knowledgev1.CollectorGraphSettings{}
	if err := protojson.Unmarshal([]byte(got.stdout), settings); err != nil {
		t.Fatalf("decoding the printed settings: %v\n%s", err, got.stdout)
	}
	for _, want := range []string{"log-template", "log-stream", "log-chunk", "log-label", "proxy"} {
		if !slices.Contains(settings.GetVocabulary().GetNodeTypes(), want) {
			t.Errorf("the registration declares no %q node type: %v", want, settings.GetVocabulary().GetNodeTypes())
		}
	}
	for _, family := range collect.DeclaredForeignContext().Families() {
		req := settings.GetContext()[family]
		if req == nil {
			t.Errorf("the registration asks for no %q context: %v", family, settings.GetContext())
			continue
		}
		if !slices.Contains(req.GetNodeFields(), "symbol_name") ||
			!slices.Contains(req.GetMetadataKeys(), "name") || !slices.Contains(req.GetMetadataKeys(), "service") {
			t.Errorf("the %q context asks for node fields %v and metadata keys %v, without symbol_name, name and service",
				family, req.GetNodeFields(), req.GetMetadataKeys())
		}
	}
}

// TestAWalkFailureExitsOneAndFinishesNothing. A collect that could not read its
// source exits 1 naming the cause, and no collection is finished: an empty
// finished collection would assert a walk that found nothing and empty the
// graph.
func TestAWalkFailureExitsOneAndFinishesNothing(t *testing.T) {
	svc := collectortest.NewService(t)
	got := runProgram(t, svc, "--graph-name", "my-graph", "--params",
		`{"address": "not-a-url", "start": "2026-09-07T12:00:00Z", "end": "2026-09-07T13:00:00Z"}`)
	if got.code != 1 || !strings.Contains(got.stderr, "scheme") {
		t.Fatalf("a walk against an invalid address exited %d with %q; want 1 naming what is wrong with the address",
			got.code, got.stderr)
	}
	if cols := svc.Collections(); len(cols) != 1 || cols[0].Finished {
		t.Fatalf("collections %+v, want one that was not finished", cols)
	}
}

// TestAMissingParamIsRefusedNamingIt: a collect missing its address, its start
// or its end exits 1 naming the missing param, before any read.
func TestAMissingParamIsRefusedNamingIt(t *testing.T) {
	for _, tc := range []struct{ missing, params, want string }{
		{missing: "address", params: `{"start": "2026-09-07T12:00:00Z", "end": "2026-09-07T13:00:00Z"}`, want: "address"},
		{missing: "start", params: `{"address": "http://localhost:1", "end": "2026-09-07T13:00:00Z"}`, want: "start"},
		{missing: "end", params: `{"address": "http://localhost:1", "start": "2026-09-07T12:00:00Z"}`, want: "end"},
	} {
		t.Run("without "+tc.missing, func(t *testing.T) {
			svc := collectortest.NewService(t)
			got := runProgram(t, svc, "--graph-name", "my-graph", "--params", tc.params)
			if got.code != 1 || !strings.Contains(got.stderr, tc.want) {
				t.Fatalf("params missing %q exited %d with %q; want 1 naming it", tc.missing, got.code, got.stderr)
			}
		})
	}
}
