// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// TestRun_TheRemovalsAWalkNamesReachTheServiceAndAreReported: the ids a walk
// names in Result.RemoveNodeIDs are sent with the collection's rows, and the
// run says how many nodes were removed instead of saying nothing was.
func TestRun_TheRemovalsAWalkNamesReachTheServiceAndAreReported(t *testing.T) {
	const reason = "one issue per run"
	svc := collectortest.NewService(t)
	got := runWith(t.Context(), returning(Result{
		Nodes: boardResult().Nodes, RemoveNodeIDs: []string{"GONE-1", "GONE-2"}, Complete: Incomplete(reason),
	}), serviceEnv(svc), "--graph-name", "board")
	if got.code != exitAccepted {
		t.Fatalf("exit %d, want 0; stderr: %s", got.code, got.stderr)
	}
	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || !slices.Equal(cols[0].RemoveNodeIDs, []string{"GONE-1", "GONE-2"}) {
		t.Fatalf("collections = %+v, want one finished collection naming GONE-1 and GONE-2 for removal", cols)
	}
	if strings.Contains(got.stderr, "nothing was removed") || !strings.Contains(got.stderr, "2 nodes it named") {
		t.Errorf("stderr does not say the 2 named nodes were removed, or says nothing was: %s", got.stderr)
	}
}

// TestRun_AResultThatRemovesANodeItSendsIsRefusedBeforeAnythingIsSent: a
// removal naming the id of a node of the same result, and an empty removal
// id, each end the run with exit 1 and no collection finished.
func TestRun_AResultThatRemovesANodeItSendsIsRefusedBeforeAnythingIsSent(t *testing.T) {
	for name, ids := range map[string][]string{"a sent node": {boardResult().Nodes[0].ID}, "an empty id": {""}} {
		t.Run(name, func(t *testing.T) {
			svc := collectortest.NewService(t)
			got := runWith(t.Context(), returning(Result{
				Nodes: boardResult().Nodes, RemoveNodeIDs: ids, Complete: Incomplete("one issue per run"),
			}), serviceEnv(svc), "--graph-name", "board")
			if got.code != exitRefused || !strings.Contains(got.stderr, "RemoveNodeIDs") {
				t.Fatalf("exit %d with %q, want exit %d naming RemoveNodeIDs", got.code, got.stderr, exitRefused)
			}
			if n := finished(svc); n != 0 {
				t.Errorf("%d collections finished, want 0", n)
			}
		})
	}
}
