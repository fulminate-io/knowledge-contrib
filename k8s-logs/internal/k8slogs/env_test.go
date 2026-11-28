// SPDX-License-Identifier: Apache-2.0

package k8slogs

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// env_test.go — the per-target-OS environment table and the example config
// entry it produces.
//
// THE TABLE IS A FUNCTION OF A PARAMETER, NOT OF runtime.GOOS, and that is
// exactly what makes the Windows row assertable here: no venue in this
// repository runs Go tests on Windows, so a runtime.GOOS branch would be a row
// that passes everywhere by never running its subject.

// TestEnvTablePerTargetOS asserts the exact entry for every target OS, out of
// cluster and in cluster, on one runner. An exact list fails on any added name:
// each name env.go leaves off is a recorded decision with its cost, and adding
// one silently widens what an operator's entry hands this process. In cluster
// adds exactly the two service names, and only when asked for.
func TestEnvTablePerTargetOS(t *testing.T) {
	outOfCluster := []string{EnvHome, EnvKubeconfig, EnvPath}
	windows := []string{EnvHome, EnvHomeDrive, EnvHomePath, EnvKubeconfig, EnvPath, EnvSystemRoot, EnvUserProfile}
	inCluster := []string{EnvHome, EnvKubeconfig, EnvKubernetesServiceHost, EnvKubernetesServicePort, EnvPath}
	windowsInCluster := []string{
		EnvHome, EnvHomeDrive, EnvHomePath, EnvKubeconfig, EnvKubernetesServiceHost, EnvKubernetesServicePort,
		EnvPath, EnvSystemRoot, EnvUserProfile,
	}
	for _, tc := range []struct {
		targetOS  string
		inCluster bool
		want      []string
	}{
		{targetOS: OSLinux, inCluster: false, want: outOfCluster},
		{targetOS: OSDarwin, inCluster: false, want: outOfCluster},
		{targetOS: OSWindows, inCluster: false, want: windows},
		{targetOS: OSLinux, inCluster: true, want: inCluster},
		{targetOS: OSDarwin, inCluster: true, want: inCluster},
		{targetOS: OSWindows, inCluster: true, want: windowsInCluster},
	} {
		t.Run(fmt.Sprintf("%s/in-cluster=%v", tc.targetOS, tc.inCluster), func(t *testing.T) {
			got, err := EnvNames(tc.targetOS, tc.inCluster)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("the %s entry (in cluster: %v) lists %v, want %v. Each omission in env.go is a recorded "+
					"decision with its cost", tc.targetOS, tc.inCluster, got, tc.want)
			}
		})
	}
}

// TestUnknownTargetOSIsRefused — bad input errors.
func TestUnknownTargetOSIsRefused(t *testing.T) {
	if _, err := EnvNames("plan9", false); err == nil {
		t.Fatal("an unknown target OS was accepted; the table is defined for three")
	}
	if _, err := ExampleEntry("plan9", false, "k8s-logs"); err == nil {
		t.Fatal("an example entry was rendered for an unknown target OS")
	}
	if _, err := ExampleEntry(OSLinux, false, ""); err == nil {
		t.Fatal("an example entry was rendered with no command")
	}
}

// TestExampleEntryHasTheShapeTheLoaderRequires — the shape, the transport's own
// fields and nothing of the other transport's, and every env value a reference
// rather than a literal.
//
// THE LOADER ITSELF RUNS AT TICKET 14, and none of it runs here. This asserts
// the shape the loader's refusal set defines, restated in this test because the
// loader lives in a module this one cannot import — so the name says "has the
// shape the loader requires" rather than "is the entry the loader accepts",
// which would claim an acceptance nothing in this suite observes.
func TestExampleEntryHasTheShapeTheLoaderRequires(t *testing.T) {
	raw, err := ExampleEntry(OSLinux, false, "/home/you/.knowledge/bin/knowledge-collector-k8s-logs")
	if err != nil {
		t.Fatal(err)
	}

	var doc struct {
		Collectors map[string]struct {
			Type      string            `json:"type"`
			Command   string            `json:"command"`
			Tool      string            `json:"tool"`
			URL       string            `json:"url"`
			Headers   map[string]string `json:"headers"`
			Env       map[string]string `json:"env"`
			Behavior  map[string]any    `json:"behavior"`
			NodeTypes map[string]any    `json:"node_types"`
		} `json:"collectors"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatalf("the example entry is not valid JSON: %v\n%s", err, raw)
	}
	entry, ok := doc.Collectors[GraphFamily]
	if !ok {
		t.Fatalf("the example entry is not named %q; the entry NAME is the graph family", GraphFamily)
	}
	if entry.Type != "stdio" {
		t.Errorf("entry type is %q, want stdio", entry.Type)
	}
	if entry.Command == "" || entry.Tool != ToolName {
		t.Errorf("entry command is %q and tool is %q, want a command and %q", entry.Command, entry.Tool, ToolName)
	}
	if entry.URL != "" || len(entry.Headers) != 0 {
		t.Errorf("the stdio entry carries the http transport's fields; the loader refuses that entry")
	}

	names, err := EnvNames(OSLinux, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(entry.Env) != len(names) {
		t.Fatalf("the env block lists %d names, the table lists %d", len(entry.Env), len(names))
	}
	for _, n := range names {
		value, present := entry.Env[n]
		if !present {
			t.Errorf("the env block does not list %s", n)
			continue
		}
		// NO VALUE IS A BARE ${VAR}, and that is the load-bearing half: a
		// reference the serving process cannot resolve refuses the WHOLE scoped
		// config file, so an example teaching that shape costs an operator every
		// other collector in the scope, not just this one.
		if value == "${"+n+"}" {
			t.Errorf("env[%s] is the bare reference %q; one unresolvable reference makes the whole "+
				"collectors.json unreadable, taking every collector in that scope with it", n, value)
		}
		if strings.HasPrefix(value, "${") && !strings.HasSuffix(value, ":-}") {
			t.Errorf("env[%s] is the reference %q with no default; the example's fallback shape carries :-", n, value)
		}
	}
	// AND HOME IS A REAL PATH, not a reference of either spelling. An empty home
	// is the one value this collector documents as failing where an absent one
	// succeeds, and ${HOME:-} resolves to exactly that under a service-managed
	// daemon, whose own environment holds PATH and nothing else.
	home := entry.Env[EnvHome]
	if !strings.HasPrefix(home, "/") {
		t.Errorf("env[%s] is %q; the example shows a real home directory, because an EMPTY one fails "+
			"where an absent one succeeds", EnvHome, home)
	}
}

// TestExampleEnvValueDefaultsAnUnknownName exercises the helper's FALLBACK,
// which no rendered entry reaches.
//
// WHY IT IS TESTED HERE RATHER THAN THROUGH THE ENTRY. Every name EnvNames
// returns has a literal in the switch, so the assertions over a rendered entry
// never evaluate a reference and the fallback is unobserved by all of them. The
// input that reaches it is a name this module does not read YET: the first
// variable a later change adds arrives here before anyone writes its example,
// and whatever this returns is what the generated README then ships. A bare
// ${VAR} there would refuse the whole scoped config file for every collector an
// operator has registered, so the `:-` is the safety net for a change nobody has
// made yet, and this is the only place it can be seen working.
func TestExampleEnvValueDefaultsAnUnknownName(t *testing.T) {
	const added = "KN_A_NAME_ADDED_LATER"
	if got, want := exampleEnvValue(added), "${"+added+":-}"; got != want {
		t.Fatalf("the fallback for an undecided name is %q, want %q; it must carry :- so it cannot "+
			"refuse the whole scoped file", got, want)
	}
	// THE CONTROL: a name this collector DOES read never reaches the fallback,
	// so the case above is about the undecided name rather than about every name.
	for _, n := range []string{EnvHome, EnvKubeconfig, EnvPath} {
		if got := exampleEnvValue(n); strings.HasPrefix(got, "${") {
			t.Errorf("%s is a name this collector reads and its example must be a literal, got %q", n, got)
		}
	}
}

// TestBehaviorDeclaresBothAndExcludesChunkContent. Embeddable gates the
// vectors; syncable gates SYNC, which is a separate mechanism the search fields
// do not reach.
func TestBehaviorDeclaresBothAndExcludesChunkContent(t *testing.T) {
	raw, err := ExampleEntry(OSLinux, false, "k8s-logs")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Collectors map[string]struct {
			Behavior struct {
				Syncable    *bool    `json:"syncable"`
				Embeddable  *bool    `json:"embeddable"`
				BM25Fields  []string `json:"bm25_fields"`
				EmbedFields []string `json:"embed_fields"`
			} `json:"behavior"`
			NodeTypes map[string]struct {
				Embeddable *bool    `json:"embeddable"`
				BM25Fields []string `json:"bm25_fields"`
			} `json:"node_types"`
		} `json:"collectors"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	b := doc.Collectors[GraphFamily].Behavior

	for name, got := range map[string]*bool{
		"syncable": b.Syncable, "embeddable": b.Embeddable,
	} {
		if got == nil || !*got {
			t.Errorf("behavior.%s is %v; without it the graph is collected and then never "+
				"enters the index or the sync path", name, got)
		}
	}

	for name, fields := range map[string][]string{
		"bm25_fields": b.BM25Fields, "embed_fields": b.EmbedFields,
	} {
		if len(fields) == 0 {
			t.Errorf("behavior.%s is empty", name)
		}
		if slices.Contains(fields, "content") {
			t.Errorf("behavior.%s names `content` graph-wide. A chunk node's content is the COMPRESSED "+
				"payload, so naming it here embeds and indexes compressed bytes for the graph's "+
				"largest node type", name)
		}
	}

	chunk, ok := doc.Collectors[GraphFamily].NodeTypes["log-chunk"]
	if !ok {
		t.Fatal("the entry declares no log-chunk override; a chunk carries no readable text at all")
	}
	if chunk.Embeddable == nil || *chunk.Embeddable {
		t.Error("the log-chunk override does not turn embedding off")
	}
	if slices.Contains(chunk.BM25Fields, "content") {
		t.Error("the log-chunk override still indexes content")
	}
}

// TestDescribeEnvNames is the README's own rendering, checked so the guide and
// the code cannot drift.
func TestDescribeEnvNames(t *testing.T) {
	got, err := DescribeEnvNames(OSLinux, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := "HOME, KUBECONFIG, PATH"; got != want {
		t.Fatalf("DescribeEnvNames = %q, want %q", got, want)
	}
	if _, err := DescribeEnvNames("plan9", false); err == nil {
		t.Fatal("an unknown target OS was described")
	}
	if strings.Contains(got, "${") {
		t.Fatal("the description carries value references; it names NAMES")
	}
}
