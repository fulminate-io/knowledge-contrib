// SPDX-License-Identifier: Apache-2.0

package correlation

import (
	"fmt"
	"testing"
	"time"
)

// axes_test.go — ONE ARM PER DIVERGENCE AXIS, because these four are the places
// two independent rebuilds of this detector already drifted apart, and they are
// where a future author will drift again. Each arm names its axis and cites the
// parity target's line, so a change that "simplifies" one of them reds against
// the behaviour it is departing from rather than against a preference.
//
// The parity floor is cmd/knowledge/internal/collector/logs at 169fc33a8.

// TestAPairThatCannotConfirmIsStillReturned holds one row per exit of
// scoreCandidatePair that leaves a resolved-service pair unconfirmed: an
// unresolved side, an oracle that declines, and a nil oracle with and without a
// resolver. In every one the pair is RETURNED unconfirmed rather than dropped.
//
// AXIS (b), CANDIDATE ADMISSION, is the first row. pipeline_correlation.go:267-271
// returns the pair UNCONFIRMED when either template's resource is absent;
// admission at :213-241 keys on service resolution only, never on resource
// resolution. The k8s-logs rebuild drops the pair entirely, which is the
// divergence this row exists to keep out of the common detector: dropping it
// loses the candidate a summary would report, and it makes "no dependency
// declared" indistinguishable from "no resource resolved". The other three rows
// keep the parity target's arm names.
//
// A NIL ORACLE AND A NIL RESOLVER ARE MEANINGFUL INPUTS, not bad ones: they are
// the collect that carried no declared cloud context. The resolved_nil_oracle
// row is the only input that reaches the oracle guard with both resources
// resolved, so a detector that called through a nil interface panics there.
func TestAPairThatCannotConfirmIsStillReturned(t *testing.T) {
	base := time.Date(2026, 4, 13, 14, 0, 0, 0, time.UTC)

	for _, row := range []struct {
		name     string
		other    string
		resolver *recordingResolver
		oracle   *recordingOracle
		// wantOracleCalls is how many pairs the oracle is asked about; it is
		// checked only when the row carries an oracle.
		wantOracleCalls int
	}{{
		// Only api resolves. db is a service the declared block never named, so
		// there is no second resource to ask the oracle about.
		name:            "axis_b_an_unresolved_template",
		other:           "db",
		resolver:        newResolver(map[string]string{"api": "arn:api"}),
		oracle:          newOracle([2]string{"arn:api", "arn:db"}),
		wantOracleCalls: 0,
	}, {
		// The oracle knows api↔db, and nothing about api↔worker.
		name:            "WithOracle_Unconfirmed",
		other:           "worker",
		resolver:        newResolver(map[string]string{"api": "arn:api", "worker": "arn:worker"}),
		oracle:          newOracle([2]string{"arn:api", "arn:db"}),
		wantOracleCalls: 1,
	}, {
		name:  "NilOracle",
		other: "db",
	}, {
		name:     "NilOracle_resolved",
		other:    "db",
		resolver: newResolver(map[string]string{"api": "arn:api", "db": "arn:db"}),
	}} {
		t.Run(row.name, func(t *testing.T) {
			api, other := streamFor("api"), streamFor(row.other)
			apiTmpl := templateAt("tpl-api", SeverityError, base, 5*time.Minute)
			otherTmpl := templateAt("tpl-"+row.other, SeverityError, base.Add(time.Minute), 5*time.Minute)
			in := Input{
				Templates: []*Template{apiTmpl, otherTmpl},
				Chunks:    []*Chunk{chunkFor(api, apiTmpl), chunkFor(other, otherTmpl)},
				Streams:   []*Stream{api, other},
				ProxyMap:  map[string]string{"api": "acct:arn:api", row.other: "acct:arn:" + row.other},
			}
			if row.resolver != nil {
				in.Resolver = row.resolver
			}
			if row.oracle != nil {
				in.Oracle = row.oracle
			}
			results, err := FindCorrelations(in)
			if err != nil {
				t.Fatalf("FindCorrelations: %v", err)
			}
			if len(results) != 1 {
				t.Fatalf("the pair must survive as a candidate, got %d results: %+v", len(results), results)
			}
			if results[0].StructurallyConfirmed {
				t.Errorf("a pair that cannot confirm was confirmed: %+v", results[0])
			}
			// AND THE ORACLE IS ASKED ONLY ABOUT A RESOLVED PAIR. Without this the
			// axis (b) row would pass on a detector that asked about a zero-valued
			// resource.
			if row.oracle != nil && row.oracle.calls() != row.wantOracleCalls {
				t.Errorf("the oracle was asked %d time(s), want %d: %+v",
					row.oracle.calls(), row.wantOracleCalls, row.oracle.seen)
			}
		})
	}
}

// TestTheEvidenceResourcesComeFromTheProxyMapAlone runs one resolving, declared
// pair over two proxy maps and checks the result's resource labels and the
// emitted evidence. Both rows are needed: the api-only row alone passes a
// detector that never fills ResourceB, and the both-entries row alone passes one
// that renders the resolved resource instead of the proxy entry, because the two
// agree there.
//
// AXIS (c), THE SOURCE OF THE EVIDENCE RESOURCE LABELS, is the api-only row. The
// built-in fills ResourceA/ResourceB from the proxy map
// (pipeline_correlation.go:260-261), which is built from the LOW-CARDINALITY
// labels (pipeline.go:222-225 over pipeline_proxy.go:70-93), while the service
// name itself comes from the FULL label set (:182-196). So a service whose label
// was classified high-cardinality resolves, confirms, and renders an EMPTY
// resources side. That is the parity behaviour. The k8s-logs rebuild always
// renders the confirming resource, which cannot produce this and is the
// divergence being corrected. The both-entries row keeps the parity target's
// WithOracle_Confirmed name.
func TestTheEvidenceResourcesComeFromTheProxyMapAlone(t *testing.T) {
	base := time.Date(2026, 4, 13, 14, 0, 0, 0, time.UTC)
	api, db := streamFor("api"), streamFor("db")
	// IDENTICAL RANGES, so the co-occurrence score is exactly 1 and the evidence
	// literal below is arithmetic a reader can check rather than a value copied
	// out of a run.
	apiTmpl := templateAt("tpl-api", SeverityError, base, 5*time.Minute)
	dbTmpl := templateAt("tpl-db", SeverityError, base, 5*time.Minute)

	for _, row := range []struct {
		name         string
		proxyMap     map[string]string
		wantA, wantB string
		wantEvidence string
	}{{
		name:         "WithOracle_Confirmed",
		proxyMap:     map[string]string{"api": "acct:arn:api", "db": "acct:arn:db"},
		wantA:        "acct:arn:api",
		wantB:        "acct:arn:db",
		wantEvidence: "services=api,db resources=acct:arn:api,acct:arn:db score=1.000",
	}, {
		// The proxy map names api only: db's service label was high-cardinality,
		// so no proxy entry was built for it — but it still RESOLVES and still
		// confirms.
		name:         "axis_c_a_high_cardinality_service_label",
		proxyMap:     map[string]string{"api": "acct:arn:api"},
		wantA:        "acct:arn:api",
		wantB:        "",
		wantEvidence: "services=api,db resources=acct:arn:api, score=1.000",
	}} {
		t.Run(row.name, func(t *testing.T) {
			oracle := newOracle([2]string{"arn:api", "arn:db"})
			results, err := FindCorrelations(Input{
				Templates: []*Template{apiTmpl, dbTmpl},
				Chunks:    []*Chunk{chunkFor(api, apiTmpl), chunkFor(db, dbTmpl)},
				Streams:   []*Stream{api, db},
				ProxyMap:  row.proxyMap,
				Resolver:  newResolver(map[string]string{"api": "arn:api", "db": "arn:db"}),
				Oracle:    oracle,
			})
			if err != nil {
				t.Fatalf("FindCorrelations: %v", err)
			}
			if len(results) != 1 {
				t.Fatalf("expected 1 correlation, got %d", len(results))
			}
			r := results[0]
			if !r.StructurallyConfirmed {
				t.Fatalf("the pair resolves and is declared, so it confirms: %+v", r)
			}
			if r.ServiceA == r.ServiceB {
				t.Errorf("expected a cross-service correlation, got %s and %s", r.ServiceA, r.ServiceB)
			}
			if oracle.calls() == 0 {
				t.Error("expected HasDependency to be invoked")
			}
			if r.ResourceA != row.wantA || r.ResourceB != row.wantB {
				t.Errorf("resources must come from the proxy map alone: %+v, want %q and %q",
					r, row.wantA, row.wantB)
			}
			// AND THE EMITTED EVIDENCE CARRIES THE PROXY ENTRIES, which is what a
			// consumer reads. The expectation is a literal, not a value read back.
			edges := MaterializeCorrelations(results)
			if len(edges) != 1 {
				t.Fatalf("expected 1 edge, got %d", len(edges))
			}
			if edges[0].Evidence != row.wantEvidence {
				t.Errorf("Evidence = %q, want %q", edges[0].Evidence, row.wantEvidence)
			}
		})
	}
}

// TestAxisD_BothAccountsReachTheOracleUnmodified.
//
// AXIS (d), CROSS-ACCOUNT PAIRS. The detector applies NO account rule of its
// own: pipeline_correlation.go:272 delegates whole to the oracle with both
// ResolvedResource values carrying their Account, and the built-in oracle this
// module was measured against (cloudresolver/dep_checker.go:73-87, read at
// a9171723f400f6f4d58fbe6ca27626fb4874c076, the last commit before the
// cloudresolver package was deleted) was deliberately cross-account through
// transparent proxy traversals. A collector whose own oracle refuses a
// cross-account pair — stackdriver's does, at resolve.go:146-149 — keeps that
// refusal in ITS oracle, which is why nothing about accounts is decided here.
//
// THE ASSERTION IS ON WHAT THE ORACLE WAS HANDED, not on the outcome: an
// outcome-only assertion passes just as well against a detector that dropped the
// Account before asking, which is exactly the k8s-logs divergence.
func TestAxisD_BothAccountsReachTheOracleUnmodified(t *testing.T) {
	base := time.Date(2026, 4, 13, 14, 0, 0, 0, time.UTC)
	api, db := streamFor("api"), streamFor("db")
	apiTmpl := templateAt("tpl-api", SeverityError, base, 5*time.Minute)
	dbTmpl := templateAt("tpl-db", SeverityError, base.Add(time.Minute), 5*time.Minute)

	oracle := newOracle([2]string{"arn:api", "arn:db"})
	results, err := FindCorrelations(Input{
		Templates: []*Template{apiTmpl, dbTmpl},
		Chunks:    []*Chunk{chunkFor(api, apiTmpl), chunkFor(db, dbTmpl)},
		Streams:   []*Stream{api, db},
		ProxyMap:  map[string]string{"api": "prod:arn:api", "db": "staging:arn:db"},
		Resolver: perAccountResolver{byService: map[string]ResolvedResource{
			"api": {Account: "prod", ID: "arn:api"},
			"db":  {Account: "staging", ID: "arn:db"},
		}},
		Oracle: oracle,
	})
	if err != nil {
		t.Fatalf("FindCorrelations: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 correlation, got %d", len(results))
	}
	if len(oracle.seen) != 1 {
		t.Fatalf("expected exactly one oracle question, got %d: %+v", len(oracle.seen), oracle.seen)
	}
	gotA, gotB := oracle.seen[0][0], oracle.seen[0][1]
	wantA := ResolvedResource{Account: "prod", ID: "arn:api"}
	wantB := ResolvedResource{Account: "staging", ID: "arn:db"}
	if gotA != wantA || gotB != wantB {
		t.Errorf("the oracle was handed (%+v, %+v), want (%+v, %+v)", gotA, gotB, wantA, wantB)
	}
	// AND THE DETECTOR APPLIED NO RULE OF ITS OWN: this oracle confirms the pair
	// across two accounts, and the result says so.
	if !results[0].StructurallyConfirmed {
		t.Errorf("the detector refused a cross-account pair its oracle confirmed: %+v", results[0])
	}
}

// TestTheResolverIsAskedOncePerService is the caching half of axis (a)'s input
// contract: two templates in one service make ONE resolution call, and a service
// that misses is not retried per template (pipeline_correlation.go:150-178).
//
// AND THE ORDER, which is the same arm because the same pass produces it. The
// resolution pass visits SORTED template ids rather than walking the map, so the
// resolver is asked in a fixed order and a resolver whose answer depends on what
// it was asked first cannot make one collect differ from the next. SIX SERVICES
// AND FIVE RUNS is what makes that assertion mean something: one run over a map
// walk would land on the sorted order by luck about once in seven hundred, and
// five independent runs make an accidental pass a one-in-1e14 event rather than
// a coin flip.
func TestTheResolverIsAskedOncePerService(t *testing.T) {
	base := time.Date(2026, 4, 13, 14, 0, 0, 0, time.UTC)
	// The stream/template names are chosen so SORTED TEMPLATE ID order and the
	// order the slices are written in disagree: a pass that visited the slice
	// would ask in the written order, and one that walked the map would ask in
	// neither.
	names := []string{"foxtrot", "alpha", "echo", "charlie", "bravo", "delta"}
	var templates []*Template
	var chunks []*Chunk
	var streams []*Stream
	resolved := map[string]string{}
	for i, svc := range names {
		st := streamFor(svc)
		// tpl-0 belongs to foxtrot, tpl-1 to alpha, and so on, so sorted template
		// id order is the order of `names` and not alphabetical by service.
		tmpl := templateAt(fmt.Sprintf("tpl-%d", i), SeverityError, base, 5*time.Minute)
		second := templateAt(fmt.Sprintf("tpl-%d-b", i), SeverityError, base, 5*time.Minute)
		templates = append(templates, tmpl, second)
		chunks = append(chunks, chunkFor(st, tmpl), chunkFor(st, second))
		streams = append(streams, st)
		if svc != "delta" { // delta misses, and must not be retried per template
			resolved[svc] = "arn:" + svc
		}
	}

	for run := 1; run <= 5; run++ {
		resolver := newResolver(resolved)
		if _, err := FindCorrelations(Input{
			Templates: templates,
			Chunks:    chunks,
			Streams:   streams,
			Resolver:  resolver,
			Oracle:    newOracle(),
		}); err != nil {
			t.Fatalf("run %d: FindCorrelations: %v", run, err)
		}
		// TWELVE templates, SIX services: six calls, one per service, including
		// the one that missed.
		if got := len(resolver.asked); got != len(names) {
			t.Fatalf("run %d: the resolver was asked %d times for %d services: %v",
				run, got, len(names), resolver.asked)
		}
		want := append([]string(nil), names...)
		for i := range want {
			if resolver.asked[i] != want[i] {
				t.Fatalf("run %d: resolution order was %v, want %v — the pass visits sorted template ids",
					run, resolver.asked, want)
			}
		}
	}
}
