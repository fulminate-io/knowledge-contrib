// SPDX-License-Identifier: Apache-2.0

package bbgraph_test

import (
	"testing"

	"github.com/fulminate-io/knowledge-contrib/bitbucket-pipelines/internal/bbgraph"
)

// ids_test.go — every id helper, asserted against a LITERAL.
//
// A HELPER THAT SUPPLIED ITS OWN ANSWER KEY WOULD PROVE NOTHING. Every edge in
// this graph is joined on a string one of these built, so a helper that drifted
// from its partner would produce an edge naming nothing while every per-
// converter test still passed. These expectations are transcribed from the
// source provider's own spellings rather than computed.
func TestEveryIDHelperProducesTheSourceProvidersSpelling(t *testing.T) {
	for _, row := range []struct {
		what string
		got  string
		want string
	}{
		{what: "workspace", got: bbgraph.WorkspaceID("acme"),
			want: "bitbucket:acme/Workspace/acme"},
		{what: "repository", got: bbgraph.RepositoryID("acme", "api"),
			want: "bitbucket:acme/Repository/api"},
		{what: "pipeline", got: bbgraph.PipelineID("acme", "api", "branches/trunk"),
			want: "bitbucket:acme/Pipeline/api/branches/trunk"},
		{what: "pipeline run", got: bbgraph.PipelineRunID("acme", "api", "{run-1}"),
			want: "bitbucket:acme/PipelineRun/api/{run-1}"},
		{what: "runner", got: bbgraph.RunnerID("acme", "{runner-1}"),
			want: "bitbucket:acme/Runner/{runner-1}"},
		{what: "label", got: bbgraph.LabelID("acme", "self-hosted"),
			want: "bitbucket:acme/Label/self-hosted"},
		{what: "environment", got: bbgraph.EnvironmentID("acme", "api", "production"),
			want: "bitbucket:acme/Environment/api/production"},
		{what: "approval gate", got: bbgraph.ApprovalGateID("acme", "api", "production"),
			want: "bitbucket:acme/ApprovalGate/api/production"},
		{what: "workspace variable", got: bbgraph.WorkspaceVariableID("acme", "TOKEN"),
			want: "bitbucket:acme/Variable/workspace/TOKEN"},
		{what: "repository variable", got: bbgraph.RepositoryVariableID("acme", "api", "TOKEN"),
			want: "bitbucket:acme/Variable/repository/api/TOKEN"},
		// The deployment variable id says env where the variable's scope
		// metadata says deployment.
		{what: "deployment variable", got: bbgraph.DeploymentVariableID("acme", "api", "production", "TOKEN"),
			want: "bitbucket:acme/Variable/env/api/production/TOKEN"},
	} {
		if row.got != row.want {
			t.Errorf("the %s id is %q, want %q", row.what, row.got, row.want)
		}
	}
}
