// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
	"github.com/fulminate-io/knowledge-contrib/k8s-logs/internal/k8slogs"
	"github.com/fulminate-io/knowledge-contrib/k8s-logs/internal/logpipe"
)

// stdio_test.go — THE PROGRAM, run as a real child process against a recording
// collector service.
//
// THE PROGRAM IS THIS TEST BINARY, RE-EXECED. TestMain reads one switch
// variable and, when it is set, runs the program instead of running tests: the
// module's own main(), or the program over a collector whose Kubernetes client
// talks to a stub apiserver this test starts.
//
// NOTHING HERE CONTACTS ANY DAEMON, SERVER OR CLUSTER. The child's Kubernetes
// endpoint is an httptest server this test starts, the collector service is
// collectortest's, and the child's environment is built from scratch.

// The switch variables the re-exec is driven by.
const (
	programSwitchEnv = "K8S_LOGS_TEST_PROGRAM"
	apiEndpointEnv   = "K8S_LOGS_TEST_API"
)

func TestMain(m *testing.M) {
	switch os.Getenv(programSwitchEnv) {
	case "":
		// The goroutine-leak gate wraps the whole package's run; see
		// leakguard_test.go for what it observes and why it is installed here.
		collectortest.VerifyNoGoroutineLeaks(m)
		return
	case "main":
		main()
	}
	// THE ENDPOINT IS REQUIRED, and the refusal is what makes a claim about this
	// child provable rather than incidental. Without it the collector would fall
	// back to the standard kubeconfig resolution and READ FILES — a kubeconfig,
	// a token, whatever the auth plugin reaches for — and a child's reads are
	// invisible to the parent's test-cache key.
	endpoint := os.Getenv(apiEndpointEnv)
	if endpoint == "" {
		fmt.Fprintf(os.Stderr, "k8s-logs test program: %s is unset; this child runs only against a test endpoint, never against a real kubeconfig\n",
			apiEndpointEnv)
		os.Exit(2)
	}
	collector := &k8slogs.Collector{NewClient: func(string) (kubernetes.Interface, error) {
		return kubernetes.NewForConfig(&rest.Config{Host: endpoint})
	}}
	os.Exit(collectorclient.Main(collectorclient.Spec{Name: "k8s-logs", Summary: "Kubernetes pod log graphs"}, collector))
}

// programRun is one run of the program: its exit status and its output.
type programRun struct {
	code           int
	stdout, stderr string
}

// runProgram runs this test binary as the program with args and exactly env
// as its environment, from a scratch directory, its output captured to files.
func runProgram(t *testing.T, env []string, args ...string) programRun {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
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
	cmd.Env = env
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

// collectAgainst runs the program over the stub apiserver at apiURL against
// svc, with params, into the graph named graphName.
func collectAgainst(t *testing.T, svc *collectortest.Service, apiURL, graphName, params string) programRun {
	t.Helper()
	return runProgram(t, []string{
		programSwitchEnv + "=program",
		apiEndpointEnv + "=" + apiURL,
		"PATH=" + os.Getenv("PATH"),
		"KNOWLEDGE_CLIENT_URL=" + svc.URL,
		"KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token,
	}, "--graph-name", graphName, "--params", params)
}

// registeredFamilies are the context families this collector's registration
// asks for.
var registeredFamilies = []string{"aws", "azure", "gcp", "k8s"}

// collected runs the program over the stub apiserver at apiURL against a
// service holding ctx, which answers at BeginCollect what the registration
// declared of it, and returns the one finished, complete collection of
// k8s-logs/graphName it sent. The registration must ask for exactly
// registeredFamilies.
func collected(t *testing.T, apiURL, graphName, params string, ctx map[string]*knowledgev1.CollectorContextFamily) collectortest.Collection {
	t.Helper()
	svc := collectortest.NewService(t)
	svc.Context = ctx
	got := collectAgainst(t, svc, apiURL, graphName, params)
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
	if len(cols) != 1 || !cols[0].Finished || !cols[0].Complete || cols[0].GraphType != "k8s-logs" || cols[0].GraphName != graphName {
		t.Fatalf("collections = %+v, want one finished, complete collection of k8s-logs/%s; stderr: %s", cols, graphName, got.stderr)
	}
	return cols[0]
}

// awsContext is a context answer holding one aws-family graph.
func awsContext(graph *knowledgev1.CollectorContextGraph) map[string]*knowledgev1.CollectorContextFamily {
	return map[string]*knowledgev1.CollectorContextFamily{"aws": {Graphs: []*knowledgev1.CollectorContextGraph{graph}}}
}

func nodesOfType(c collectortest.Collection, nodeType string) []*knowledgev1.CollectorNode {
	var out []*knowledgev1.CollectorNode
	for _, n := range c.Nodes {
		if n.GetType() == nodeType {
			out = append(out, n)
		}
	}
	return out
}

func edgesOfType(c collectortest.Collection, edgeType string) []*knowledgev1.CollectorEdge {
	var out []*knowledgev1.CollectorEdge
	for _, e := range c.Edges {
		if e.GetType() == edgeType {
			out = append(out, e)
		}
	}
	return out
}

// devParams collects the dev namespace in one-hour chunk windows.
const devParams = `{"namespaces": ["dev"], "chunk_window_seconds": 3600}`

// zstdMagic is the four bytes every zstd frame begins with.
var zstdMagic = []byte{0x28, 0xb5, 0x2f, 0xfd}

// TestTheProgramSendsItsWalkToTheService runs the program over a stub
// apiserver serving one pod with a log, against a service holding the dev
// namespace as a cloud resource: the registration asks for the aws, azure, gcp
// and k8s families, the program exits 0, and the one finished, complete
// collection of k8s-logs/dev-window carries every log node
// type, the proxy for that resource and the EMITTED_BY edge from the namespace
// label to it, and each chunk's content reaches the service as the base64 of a
// zstd frame.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	api := newStubAPI(t)
	c := collected(t, api.URL, "dev-window", devParams, awsContext(&knowledgev1.CollectorContextGraph{
		GraphName: "fulminate-services",
		Nodes: []*knowledgev1.CollectorContextNode{{
			Id: "ns/dev", Type: "k8s_namespace",
			Metadata: map[string]string{"namespace": "dev", "resource_type": "k8s_namespace"},
		}},
	}))

	for _, want := range []string{logpipe.NodeLogTemplate, logpipe.NodeLogStream, logpipe.NodeLogChunk, logpipe.NodeLogLabel} {
		if len(nodesOfType(c, want)) == 0 {
			t.Errorf("the collection carries no %q node", want)
		}
	}
	proxies := nodesOfType(c, logpipe.NodeProxy)
	if len(proxies) != 1 || proxies[0].GetId() != "proxy:cloud:fulminate-services:ns/dev" {
		t.Fatalf("proxy nodes = %v, want the one for the declared namespace; the context did not reach the walk", proxies)
	}
	if proxies[0].GetMetadata()["foreign_id"] != "ns/dev" || proxies[0].GetMetadata()["account"] != "fulminate-services" {
		t.Errorf("the proxy carries foreign_id=%q account=%q",
			proxies[0].GetMetadata()["foreign_id"], proxies[0].GetMetadata()["account"])
	}
	emitted := edgesOfType(c, logpipe.EdgeEmittedBy)
	if len(emitted) != 1 || emitted[0].GetFromId() != "log-label:namespace=dev" {
		t.Fatalf("EMITTED_BY edges = %v, want one from the namespace label node", emitted)
	}

	for _, chunk := range nodesOfType(c, logpipe.NodeLogChunk) {
		if got := chunk.GetMetadata()["content_encoding"]; got != "base64+zstd" {
			t.Errorf("chunk %s content_encoding = %q, want base64+zstd", chunk.GetId(), got)
		}
		frame, err := base64.StdEncoding.DecodeString(chunk.GetContent())
		if err != nil {
			t.Errorf("chunk %s content did not reach the service as standard base64: %v", chunk.GetId(), err)
			continue
		}
		if !bytes.HasPrefix(frame, zstdMagic) {
			t.Errorf("chunk %s content decodes to %d bytes that are not a zstd frame", chunk.GetId(), len(frame))
		}
	}
}

// TestTheProgramRegistersTheLogVocabularyAndTheCloudContext: the module's own
// main() prints, under --print-settings, the settings a run registers: the log
// node types, the log-chunk override that turns embedding off and indexes no
// content, graph-wide field lists without content, and every provider family
// with the all-node-types selector.
func TestTheProgramRegistersTheLogVocabularyAndTheCloudContext(t *testing.T) {
	got := runProgram(t, []string{programSwitchEnv + "=main", "PATH=" + os.Getenv("PATH")}, "--print-settings")
	if got.code != 0 {
		t.Fatalf("--print-settings exited %d: %s", got.code, got.stderr)
	}
	settings := &knowledgev1.CollectorGraphSettings{}
	if err := protojson.Unmarshal([]byte(got.stdout), settings); err != nil {
		t.Fatalf("decoding the printed settings: %v\n%s", err, got.stdout)
	}
	for _, want := range []string{logpipe.NodeLogTemplate, logpipe.NodeLogStream, logpipe.NodeLogChunk, logpipe.NodeLogLabel, logpipe.NodeProxy} {
		if !slices.Contains(settings.GetVocabulary().GetNodeTypes(), want) {
			t.Errorf("the registration declares no %q node type: %v", want, settings.GetVocabulary().GetNodeTypes())
		}
	}
	for name, fields := range map[string][]string{
		"bm25_fields": settings.GetBehavior().GetBm25Fields(), "embed_fields": settings.GetBehavior().GetEmbedFields(),
	} {
		if len(fields) == 0 || slices.Contains(fields, "content") {
			t.Errorf("the registered %s are %v; they must be set and must not name content", name, fields)
		}
	}
	chunk := settings.GetNodeTypes()[logpipe.NodeLogChunk]
	if chunk == nil || chunk.Embeddable == nil || *chunk.Embeddable || slices.Contains(chunk.GetBm25Fields(), "content") {
		t.Errorf("the registered log-chunk override is %v; it must turn embedding off and index no content", chunk)
	}
	for _, family := range []string{"aws", "azure", "gcp", "k8s"} {
		req := settings.GetContext()[family]
		if req == nil || !req.GetAllNodeTypes() {
			t.Errorf("the registration's %q context is %v; it must select every node type", family, req)
		}
	}
}

// TestAnInvalidCollectExitsOneAndFinishesNothing — the walk's refusals end the
// run with exit 1 and no finished collection, never a successful collection
// that found nothing. An empty complete collection would assert that the
// source really is empty, and the client treats a complete collection's absent
// rows as deleted.
func TestAnInvalidCollectExitsOneAndFinishesNothing(t *testing.T) {
	api := newStubAPI(t)
	for _, tc := range []struct{ name, params string }{
		{name: "no namespaces", params: `{}`},
		{name: "an inverted range", params: `{"namespaces": ["dev"], "since": "2026-09-07T11:00:00Z", "until": "2026-09-07T10:00:00Z"}`},
		{name: "a zero bound", params: `{"namespaces": ["dev"], "tail_lines": 0}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := collectortest.NewService(t)
			got := collectAgainst(t, svc, api.URL, "x", tc.params)
			if got.code != 1 {
				t.Fatalf("a refused collect exited %d, want 1: %s", got.code, got.stderr)
			}
			if cols := svc.Collections(); len(cols) != 1 || cols[0].Finished {
				t.Fatalf("collections %+v, want one that was not finished", cols)
			}
		})
	}
}

// newStubAPI is the child's Kubernetes endpoint: one pod in dev with two
// stamped error lines, and one pod in data whose error lands at the same
// instant.
func newStubAPI(t *testing.T) *httptest.Server {
	t.Helper()
	base := time.Date(2026, 9, 7, 10, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/namespaces/data/pods") && strings.HasSuffix(r.URL.Path, "/pods"):
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"apiVersion":"v1","kind":"PodList","items":[{"apiVersion":"v1","kind":"Pod",`+
				`"metadata":{"name":"db-1","namespace":"data"},`+
				`"spec":{"containers":[{"name":"db"}]}}]}`)
		case strings.HasSuffix(r.URL.Path, "/pods"):
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"apiVersion":"v1","kind":"PodList","items":[{"apiVersion":"v1","kind":"Pod",`+
				`"metadata":{"name":"api-1","namespace":"dev"},`+
				`"spec":{"containers":[{"name":"api"}]}}]}`)
		case strings.Contains(r.URL.Path, "/db-1/log"):
			// The SECOND service's error, at the same instant as the first, so
			// the two templates overlap in time across two services — which is
			// what a candidate correlation is.
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprintf(w, "%s [ERROR] refused a connection past the pool limit\n",
				base.Format(time.RFC3339Nano))
		case strings.HasSuffix(r.URL.Path, "/log"):
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprintf(w, "%s [ERROR] connection to database failed for alpha\n%s [ERROR] connection to database failed for beta\n",
				base.Format(time.RFC3339Nano), base.Add(time.Second).Format(time.RFC3339Nano))
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}
