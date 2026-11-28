// SPDX-License-Identifier: Apache-2.0

package collect_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/bbgraph"
)

// resolution_test.go — DOES EVERY EDGE POINT AT SOMETHING?
//
// An edge whose target names no node is not an error anywhere: the contract
// passes a dangling edge through deliberately and the write path resolves no
// endpoint, so nothing downstream notices. What it produces is a relationship no
// traversal can follow and no query returns — a promise in the graph that the
// graph cannot keep.
//
// THE SOURCE PROVIDER LEFT ONE WHOLE CLASS DANGLING BY CONSTRUCTION: every one
// of its USES_SECRET edges named a variable id one segment shorter than any
// variable node it wrote, so no input could make the two equal. This collector
// emits the target in the shape of its own variable ids, which is the recorded
// deviation, and the rows below are what prove it rather than asserting it.

// TestEveryEmittedEdgeResolves is the whole-graph row.
//
// THERE IS NO EXPECTED-DANGLING LIST HERE, and its absence is the measurement:
// this collector's every edge names a node the same walk carries.
func TestEveryEmittedEdgeResolves(t *testing.T) {
	got := walkTheFixture(t)
	nodes := resourceIDs(got)

	if len(got.Relations) == 0 {
		t.Fatal("the fixture walk emitted no edges; the assertion below would mean nothing")
	}
	var unresolved []string
	for _, rel := range got.Relations {
		if _, ok := nodes[rel.ToID]; !ok {
			unresolved = append(unresolved, rel.Type+" -> "+rel.ToID)
		}
		if _, ok := nodes[rel.FromID]; !ok {
			unresolved = append(unresolved, rel.Type+" <- "+rel.FromID)
		}
	}
	if len(unresolved) > 0 {
		t.Errorf("%d edges name an endpoint no node in the same result carries:\n  %s",
			len(unresolved), strings.Join(unresolved, "\n  "))
	}
}

// TestTheUsesSecretTargetTakesTheMostSpecificScope carries all four arms of the
// resolution rule, by LITERAL id.
func TestTheUsesSecretTargetTakesTheMostSpecificScope(t *testing.T) {
	got := walkTheFixture(t)

	const (
		deployPipeline = "bitbucket:acme/Pipeline/api/branches/trunk"
		buildPipeline  = "bitbucket:acme/Pipeline/api/default"
	)

	// ARM 1: DEPLOY_KEY exists at all three scopes and the step names a
	// deployment, so the ENVIRONMENT-scoped variable wins.
	if !hasRelation(got, deployPipeline,
		"bitbucket:acme/Variable/env/api/production/DEPLOY_KEY", bbgraph.EdgeUsesSecret) {
		t.Error("the deployment step's $DEPLOY_KEY did not resolve to the environment-scoped variable")
	}
	// And the two less specific candidates are NOT also targeted: one reference
	// is one edge.
	for _, shadowed := range []string{
		"bitbucket:acme/Variable/repository/api/DEPLOY_KEY",
		"bitbucket:acme/Variable/workspace/DEPLOY_KEY",
	} {
		if hasRelation(got, deployPipeline, shadowed, bbgraph.EdgeUsesSecret) {
			t.Errorf("the deployment step also targeted the shadowed variable %q", shadowed)
		}
	}

	// ARM 2: API_KEY exists at the repository and nowhere more specific, so the
	// REPOSITORY-scoped variable wins — from the deployment step too, which shows
	// the precedence is per REFERENCE and not per step.
	for _, from := range []string{buildPipeline, deployPipeline} {
		if !hasRelation(got, from,
			"bitbucket:acme/Variable/repository/api/API_KEY", bbgraph.EdgeUsesSecret) {
			t.Errorf("%s: $API_KEY did not resolve to the repository-scoped variable", from)
		}
	}

	// ARM 3: WORKSPACE_TOKEN exists only at the workspace.
	if !hasRelation(got, buildPipeline,
		"bitbucket:acme/Variable/workspace/WORKSPACE_TOKEN", bbgraph.EdgeUsesSecret) {
		t.Error("$WORKSPACE_TOKEN did not resolve to the workspace-scoped variable")
	}

	// ARM 4: MISSING_VAR exists nowhere, so NO edge is emitted and the reference
	// is recorded on the pipeline node instead of vanishing.
	for _, rel := range got.Relations {
		if rel.Type == bbgraph.EdgeUsesSecret && strings.HasSuffix(rel.ToID, "/MISSING_VAR") {
			t.Errorf("an unresolvable reference produced the edge %s -> %s", rel.FromID, rel.ToID)
		}
	}
	pipeline, ok := resourceByID(got, buildPipeline)
	if !ok {
		t.Fatalf("the fixture emitted no pipeline node %q", buildPipeline)
	}
	if pipeline.Metadata[bbgraph.UnresolvedRefsKey] != "MISSING_VAR" {
		t.Errorf("the pipeline records %q under %q, want %q — an omitted edge that is also "+
			"unrecorded is invisible, which is the state this key exists to end",
			pipeline.Metadata[bbgraph.UnresolvedRefsKey], bbgraph.UnresolvedRefsKey, "MISSING_VAR")
	}
	// The control for arm 4: a pipeline whose references ALL resolved carries no
	// such key, so the key is not written unconditionally.
	deploy, ok := resourceByID(got, deployPipeline)
	if !ok {
		t.Fatalf("the fixture emitted no pipeline node %q", deployPipeline)
	}
	if _, present := deploy.Metadata[bbgraph.UnresolvedRefsKey]; present {
		t.Errorf("a pipeline whose every reference resolved still carries %q: %q",
			bbgraph.UnresolvedRefsKey, deploy.Metadata[bbgraph.UnresolvedRefsKey])
	}
}

// TestEveryUsesSecretTargetIsAVariableThisWalkEmitted is the property row behind
// the four arms above: whatever the precedence chose, it chose from this walk's
// own variables.
func TestEveryUsesSecretTargetIsAVariableThisWalkEmitted(t *testing.T) {
	got := walkTheFixture(t)
	nodes := resourceIDs(got)

	var seen int
	for _, rel := range got.Relations {
		if rel.Type != bbgraph.EdgeUsesSecret {
			continue
		}
		seen++
		if nodes[rel.ToID] != bbgraph.ResourceTypeVariable {
			t.Errorf("the USES_SECRET edge %s -> %s targets a %q node, want a variable — the "+
				"source provider's target shape was one segment short and matched none",
				rel.FromID, rel.ToID, nodes[rel.ToID])
		}
	}
	if seen == 0 {
		t.Fatal("the fixture walk emitted no USES_SECRET edges; the assertion above means nothing")
	}
}

// TestTheLabelEdgesResolveToOneNodePerDistinctLabel is the label dedup row, and
// it carries the four arms the distinctness rule has.
func TestTheLabelEdgesResolveToOneNodePerDistinctLabel(t *testing.T) {
	got := walkTheFixture(t)

	// ARM 1 and 2: the two named labels the fixture's runners carry are two
	// distinct ids, and the shared one is ONE id however many runners carry it.
	distinct := map[string]bool{}
	for _, res := range got.Resources {
		if res.ResourceType == bbgraph.ResourceTypeLabel {
			distinct[res.ID] = true
		}
	}
	ids := make([]string, 0, len(distinct))
	for id := range distinct {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	want := []string{"bitbucket:acme/Label/linux", "bitbucket:acme/Label/self-hosted"}
	if !slices.Equal(ids, want) {
		t.Errorf("the walk minted the label ids %v, want exactly %v", ids, want)
	}

	// ARM 3: the shared label is reached by runners at BOTH scopes. That is what
	// proves the id carries no repository — a per-runner or per-repository label
	// id would produce a node each and this would pass while the graph carried a
	// label per runner.
	const shared = "bitbucket:acme/Label/self-hosted"
	for _, runner := range []string{
		"bitbucket:acme/Runner/{runner-ws}",
		"bitbucket:acme/Runner/{runner-ws-2}",
		"bitbucket:acme/Runner/{runner-api}",
	} {
		if !hasRelation(got, runner, shared, bbgraph.EdgeHasLabel) {
			t.Errorf("no HAS_LABEL edge from %q to %q", runner, shared)
		}
	}

	// ARM 4: after the builder deduplicates, ONE node stands for the shared label
	// and all three edges into it survive. This is the arm that fails on the
	// source provider's behavior, which minted one resource per (runner, label).
	nodes, edges, err := bbgraph.Build(got)
	if err != nil {
		t.Fatalf("building the fixture walk: %v", err)
	}
	built := 0
	for _, node := range nodes {
		if node.ID == shared {
			built++
		}
	}
	if built != 1 {
		t.Errorf("the built graph carries %d nodes with the id %q, want exactly 1", built, shared)
	}
	into := 0
	for _, edge := range edges {
		if edge.ToID == shared && edge.Type == bbgraph.EdgeHasLabel {
			into++
		}
	}
	if into != 3 {
		t.Errorf("the built graph carries %d HAS_LABEL edges into %q, want 3 — one per runner "+
			"carrying it", into, shared)
	}
}

// TestAnUnresolvableStepTargetIsRecordedAndEmitsNoEdge closes the class the
// whole-graph row above exists for, for both step-target kinds: a deployment
// environment no repository declares and a runs-on label no runner carries.
//
// THE INPUT IS ORDINARY. A step's `deployment` and `runs-on` are names in the
// repository's bitbucket-pipelines.yml; the environments come from the
// deployments config and the labels from the runners, through other
// enumerations. A workspace whose pipeline names a target nobody created there
// is a configuration that exists every day, and no enumeration can supply the
// node.
//
// THE SOURCE PROVIDER EMITS THE EDGE ANYWAY, which produces a relationship no
// traversal can follow. This collector emits none and records the name on the
// pipeline, which is the same shape it takes for a `$VAR` nothing satisfies;
// MINTING the target would assert that a deployment target or a runner class
// exists when the provider says it does not. Each row's known positive is the
// step whose target DOES exist keeping its edge, so a failure here is a
// resolution that failed rather than an emitter that stopped; and a pipeline
// whose every reference resolved carries none of the three keys, so they are
// not written unconditionally.
func TestAnUnresolvableStepTargetIsRecordedAndEmitsNoEdge(t *testing.T) {
	got := walkTheFixture(t)
	const pipeline = "bitbucket:acme/Pipeline/api/custom/nightly"
	node, ok := resourceByID(got, pipeline)
	if !ok {
		t.Fatalf("the fixture emitted no pipeline node %q", pipeline)
	}

	for _, tc := range []struct {
		edgeType       string
		key            string
		missing        string
		notMinted      string
		resolvedFrom   string
		resolvedTarget string
	}{
		{edgeType: bbgraph.EdgeDeploysTo, key: bbgraph.UnresolvedDeploymentsKey, missing: "qa",
			resolvedFrom: "bitbucket:acme/Pipeline/api/branches/trunk", resolvedTarget: "bitbucket:acme/Environment/api/production"},
		{edgeType: bbgraph.EdgeRunsIn, key: bbgraph.UnresolvedRunsOnKey, missing: "gpu-only",
			notMinted:    "bitbucket:acme/Label/gpu-only",
			resolvedFrom: "bitbucket:acme/Pipeline/api/default", resolvedTarget: "bitbucket:acme/Label/self-hosted"},
	} {
		t.Run(tc.edgeType, func(t *testing.T) {
			for _, rel := range got.Relations {
				if rel.Type == tc.edgeType && strings.HasSuffix(rel.ToID, "/"+tc.missing) {
					t.Errorf("an unresolvable %s target produced the edge %s -> %s", tc.edgeType, rel.FromID, rel.ToID)
				}
			}
			if tc.notMinted != "" {
				if _, minted := resourceIDs(got)[tc.notMinted]; minted {
					t.Errorf("%s was minted as a node; that asserts a target the provider says does not exist", tc.notMinted)
				}
			}
			if node.Metadata[tc.key] != tc.missing {
				t.Errorf("the pipeline records %q under %q, want %q — an omitted edge that is also "+
					"unrecorded is invisible", node.Metadata[tc.key], tc.key, tc.missing)
			}
			if !hasRelation(got, tc.resolvedFrom, tc.resolvedTarget, tc.edgeType) {
				t.Errorf("the step whose %s target exists lost its edge %s -> %s",
					tc.edgeType, tc.resolvedFrom, tc.resolvedTarget)
			}
		})
	}

	resolved, ok := resourceByID(got, "bitbucket:acme/Pipeline/api/branches/trunk")
	if !ok {
		t.Fatal("the fixture emitted no branches/trunk pipeline")
	}
	for _, key := range []string{
		bbgraph.UnresolvedRefsKey,
		bbgraph.UnresolvedDeploymentsKey,
		bbgraph.UnresolvedRunsOnKey,
	} {
		if value, present := resolved.Metadata[key]; present {
			t.Errorf("a pipeline whose every reference resolved carries %q: %q", key, value)
		}
	}
}
