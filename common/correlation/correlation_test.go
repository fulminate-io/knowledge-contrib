// SPDX-License-Identifier: Apache-2.0

package correlation

import (
	"testing"
	"time"
)

// correlation_test.go — THE PARITY ARMS, derived from the parity target's own
// suite rather than enumerated by hand.
//
// The target is cmd/knowledge/internal/collector/logs at
// 169fc33a8f71d8a94bce0c5604159940f022b64f: ten arms in
// pipeline_correlation_test.go, one in pipeline_test.go and two in
// materialize_proxies_test.go. Its arms are checked here under the target's own
// names, as functions or as table rows: the three temporalOverlap arms are rows
// of TestTemporalOverlap (overlap_test.go), WithOracle_Confirmed is a row of
// TestTheEvidenceResourcesComeFromTheProxyMapAlone and WithOracle_Unconfirmed and
// NilOracle are rows of TestAPairThatCannotConfirmIsStillReturned (axes_test.go).
// SameServicePairsSkipped and NoTemporalOverlap are checked by
// TestFindCorrelations_ConfirmedOverAWholeCollectShape, whose fixture carries a
// same-service pair and an out-of-window template beside the pairs that
// correlate. The fourteenth target arm,
// TestPipeline_Summary_NoCorrelationsSectionWhenEmpty, observes the built-in
// PIPELINE's summary rendering; this module returns a slice and renders no
// summary — each collector renders its own — so there is no behaviour of this
// module for it to observe.

func TestFindCorrelations_NoErrorTemplates(t *testing.T) {
	base := time.Date(2026, 4, 13, 14, 0, 0, 0, time.UTC)
	apiStream, dbStream := streamFor("api"), streamFor("db")
	infoA := templateAt("a", SeverityInfo, base, time.Minute)
	infoB := templateAt("b", SeverityInfo, base, time.Minute)

	results, err := FindCorrelations(Input{
		Templates: []*Template{infoA, infoB},
		Chunks:    []*Chunk{chunkFor(apiStream, infoA), chunkFor(dbStream, infoB)},
		Streams:   []*Stream{apiStream, dbStream},
	})
	if err != nil {
		t.Fatalf("FindCorrelations: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("INFO templates must not correlate, got %d", len(results))
	}
}

func TestServiceFromStream_Precedence(t *testing.T) {
	// service wins over namespace.
	both := &Stream{Labels: map[string]string{FieldService: "svc-wins", FieldNamespace: "ns-lose"}}
	if got := serviceFromStream(both); got != "svc-wins" {
		t.Errorf("service should take precedence, got %q", got)
	}
	// namespace when service is absent, then deployment, then app.
	for _, tc := range []struct {
		labels map[string]string
		want   string
	}{
		{map[string]string{FieldNamespace: "prod"}, "prod"},
		{map[string]string{FieldDeployment: "web"}, "web"},
		{map[string]string{FieldApp: "cart"}, "cart"},
		{map[string]string{FieldNamespace: "prod", FieldDeployment: "web"}, "prod"},
		{map[string]string{FieldDeployment: "web", FieldApp: "cart"}, "web"},
		{map[string]string{"irrelevant": "x"}, ""},
	} {
		if got := serviceFromStream(&Stream{Labels: tc.labels}); got != tc.want {
			t.Errorf("serviceFromStream(%v) = %q, want %q", tc.labels, got, tc.want)
		}
	}
}
