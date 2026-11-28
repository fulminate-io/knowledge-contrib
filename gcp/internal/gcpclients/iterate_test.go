// SPDX-License-Identifier: Apache-2.0

package gcpclients

import (
	"errors"
	"strings"
	"testing"

	computepb "cloud.google.com/go/compute/apiv1/computepb"
	"google.golang.org/api/iterator"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/collect"
)

// iterate_test.go — THE DRAINING SEAM, which is where this module decides what a
// PARTIAL answer from the provider means.
//
// The package was shipped untested on the ground that what it holds is "a loop
// that copies an iterator into a slice". That was wrong, and the two defects it
// hid say why: the loop also decides whether a scope the provider could not read
// makes the walk incomplete, and whether a detail read that failed is an error.
// Neither decision needs a credential or a network to test — every function here
// takes its input as a function parameter.
//
// The tests are IN-PACKAGE because the draining helpers are unexported. What is
// genuinely untestable offline is only the client construction, which opens real
// connections.

// pageIter is a canned iterator: it yields its items and then reports done, and
// it can carry a page signal that changes as pages turn.
type pageIter[T any] struct {
	items   []T
	err     error // returned instead of Done, after the items run out
	at      int
	pages   [][]string // the partial-read signal visible at each item index
	current []string
}

func (p *pageIter[T]) next() (T, error) {
	var zero T
	if p.at < len(p.items) {
		if p.at < len(p.pages) {
			p.current = p.pages[p.at]
		}
		item := p.items[p.at]
		p.at++
		return item, nil
	}
	if p.err != nil {
		return zero, p.err
	}
	return zero, iterator.Done
}

func (p *pageIter[T]) signal() []string { return p.current }

// TestDrain covers each arm of the draining seam over a canned iterator. A drain
// returns every item it read, in order, beside any error: an aggregated list
// commonly fails on a later page, and discarding the earlier pages would turn a
// partial answer into no answer. A page that reports a scope the provider could
// not read makes the whole drain a partial read naming the scope, once each and
// in sorted order, so two runs of an unchanged project produce the same reason; a
// page carrying no signal drains clean, the same-run control that keeps an
// always-partial drain from passing. With a page signal AND a hard failure the
// failure wins, as the stronger statement, and the partial scopes are still named.
func TestDrain(t *testing.T) {
	boom := errors.New("transport failure")
	for _, row := range []struct {
		name         string
		iter         *pageIter[string]
		withSignal   bool
		wantItems    string
		wantErr      bool
		wantIs       []error
		wantContains []string
		wantOnce     string
	}{
		{
			name:      "an iterator read to completion",
			iter:      &pageIter[string]{items: []string{"a", "b", "c"}},
			wantItems: "a,b,c",
		},
		{
			name:      "an iterator that fails keeps what it read",
			iter:      &pageIter[string]{items: []string{"a", "b"}, err: boom},
			wantItems: "a,b", wantErr: true, wantIs: []error{boom},
		},
		{
			name:       "a page naming an unread scope is a partial read",
			iter:       &pageIter[string]{items: []string{"a", "b"}, pages: [][]string{nil, {"europe-west1"}}},
			withSignal: true,
			wantItems:  "a,b", wantErr: true, wantIs: []error{collect.ErrPartial}, wantContains: []string{"europe-west1"},
		},
		{
			name:       "no signal on any page is not partial",
			iter:       &pageIter[string]{items: []string{"a", "b"}, pages: [][]string{nil, nil}},
			withSignal: true,
			wantItems:  "a,b",
		},
		{
			name: "the scopes named are deduped and sorted",
			iter: &pageIter[string]{
				items: []string{"a", "b", "c"},
				pages: [][]string{{"europe-west1"}, {"europe-west1"}, {"asia-east1", "europe-west1"}},
			},
			withSignal: true,
			wantItems:  "a,b,c", wantErr: true, wantContains: []string{"asia-east1, europe-west1"}, wantOnce: "europe-west1",
		},
		{
			name:       "a failure and the partial scopes seen before it",
			iter:       &pageIter[string]{items: []string{"a"}, err: boom, pages: [][]string{{"europe-west1"}}},
			withSignal: true,
			wantItems:  "a", wantErr: true, wantIs: []error{boom}, wantContains: []string{"europe-west1"},
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			var signal scopeSignal
			if row.withSignal {
				signal = row.iter.signal
			}
			got, err := drain(row.iter.next, signal)
			if !row.wantErr && err != nil {
				t.Fatalf("drain reported %v, want a clean drain", err)
			}
			if row.wantErr && err == nil {
				t.Fatal("drain reported no error; a page reporting an unread scope that drains clean lets the walk " +
					"assert COMPLETE having never seen that scope, and the next full-replace collect would delete it")
			}
			for _, target := range row.wantIs {
				if !errors.Is(err, target) {
					t.Fatalf("drain: got %v, want it to match %v", err, target)
				}
			}
			for _, want := range row.wantContains {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the error does not name %q: %v", want, err)
				}
			}
			if row.wantOnce != "" {
				if got := strings.Count(err.Error(), row.wantOnce); got != 1 {
					t.Errorf("the scope is named %d times, want 1: %v", got, err)
				}
			}
			if strings.Join(got, ",") != row.wantItems {
				t.Errorf("drain returned %v, want the items it read, %s", got, row.wantItems)
			}
		})
	}
}

// --------------------------------------------------------------- drainScoped

type scopedPair struct {
	key   string
	items []string
	code  string
}

// scopedIter yields pairs and then reports err, or iterator.Done when err is nil.
func scopedIter(err error, pairs ...scopedPair) func() (scopedPair, error) {
	at := 0
	return func() (scopedPair, error) {
		if at < len(pairs) {
			p := pairs[at]
			at++
			return p, nil
		}
		if err != nil {
			return scopedPair{}, err
		}
		return scopedPair{}, iterator.Done
	}
}

func scopeOf(p scopedPair) ([]string, string) {
	if warningIsPartialRead(p.code) {
		return p.items, p.key
	}
	return p.items, ""
}

// TestDrainScoped: an aggregated list reports an unreachable zone as a WARNING
// on that zone's entry rather than as an error, and drainScoped reports it as a
// partial read naming the scope rather than skipping it, while every other
// scope's items are kept. With every scope reachable the drain is clean, the
// same-run control that shows the signal decides. An iterator that fails keeps
// the scopes it already read beside its own error.
func TestDrainScoped(t *testing.T) {
	boom := errors.New("transport failure")
	for _, row := range []struct {
		name         string
		next         func() (scopedPair, error)
		wantItems    string
		wantIs       error
		wantContains string
	}{
		{
			name: "an unreachable scope is reported, not skipped",
			next: scopedIter(nil,
				scopedPair{key: "zones/us-central1-a", items: []string{"vm-1"}},
				scopedPair{key: "zones/europe-west1-b", code: "UNREACHABLE"},
				scopedPair{key: "zones/asia-east1-a", items: []string{"vm-2"}},
			),
			wantItems: "vm-1,vm-2", wantIs: collect.ErrPartial, wantContains: "zones/europe-west1-b",
		},
		{
			name: "every scope reachable is clean",
			next: scopedIter(nil,
				scopedPair{key: "zones/us-central1-a", items: []string{"vm-1"}},
				scopedPair{key: "zones/asia-east1-a", items: []string{"vm-2"}},
			),
			wantItems: "vm-1,vm-2",
		},
		{
			name:      "an iterator that fails keeps what it read",
			next:      scopedIter(boom, scopedPair{key: "zones/us-central1-a", items: []string{"vm-1"}}),
			wantItems: "vm-1", wantIs: boom,
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := drainScoped(row.next, scopeOf)
			switch {
			case row.wantIs == nil && err != nil:
				t.Fatalf("a fully reachable aggregated list reported %v", err)
			case row.wantIs != nil && err == nil:
				t.Fatal("an UNREACHABLE scope drained clean; the walk would assert COMPLETE having never " +
					"seen that zone, and the next full-replace collect would delete its resources")
			case row.wantIs != nil && !errors.Is(err, row.wantIs):
				t.Fatalf("drainScoped: got %v, want it to match %v", err, row.wantIs)
			}
			if row.wantContains != "" && !strings.Contains(err.Error(), row.wantContains) {
				t.Errorf("the error does not name the unreachable scope: %v", err)
			}
			if strings.Join(got, ",") != row.wantItems {
				t.Errorf("drainScoped returned %v, want the reachable scopes' items %s", got, row.wantItems)
			}
		})
	}
}

// ------------------------------------------------------- warningIsPartialRead

// TestComputeWarningScopesReadsTheCodeAndTheScopeData: of the provider's
// warning codes only UNREACHABLE and PARTIAL_SUCCESS mean part of the answer is
// missing, and a warning carrying one reports the scope in its data, or the code
// alone when it carries no scope datum. A nil warning and each routine code report
// nothing.
func TestComputeWarningScopesReadsTheCodeAndTheScopeData(t *testing.T) {
	scopes := computeWarningScopes(&computepb.Warning{
		Code: new("UNREACHABLE"),
		Data: []*computepb.Data{{Key: new("scope"), Value: new("zones/europe-west1-b")}},
	})
	if len(scopes) != 1 || scopes[0] != "zones/europe-west1-b" {
		t.Errorf("the scope carried in the warning data was not read: %v", scopes)
	}

	for _, code := range []string{"UNREACHABLE", "PARTIAL_SUCCESS"} {
		if scopes := computeWarningScopes(&computepb.Warning{Code: new(code)}); len(scopes) != 1 || scopes[0] != code {
			t.Errorf("%q is a partial-read code with no scope datum and reported %v, want the code itself", code, scopes)
		}
	}

	if got := computeWarningScopes(nil); got != nil {
		t.Errorf("a nil warning reported %v", got)
	}
	for _, code := range []string{
		"", "NO_RESULTS_ON_PAGE", "DEPRECATED_RESOURCE_USED", "LARGE_DEPLOYMENT_WARNING",
		"NOT_CRITICAL_ERROR", "CLEANUP_FAILED", "UNDEFINED_CODE",
	} {
		if got := computeWarningScopes(&computepb.Warning{Code: new(code)}); got != nil {
			t.Errorf("%q is a routine warning and was treated as data loss: %v", code, got)
		}
	}
}

// ------------------------------------------------------------------ closeAll

// TestCloseAllReportsEveryFailureAndSkipsNilClosers: closeAll skips nil closers,
// reports every close failure, and returns nil when every closer succeeds.
func TestCloseAllReportsEveryFailureAndSkipsNilClosers(t *testing.T) {
	first := errors.New("first client")
	second := errors.New("second client")
	err := closeAll([]func() error{
		func() error { return nil },
		nil,
		func() error { return first },
		func() error { return second },
	})
	if err == nil {
		t.Fatal("closeAll swallowed two close failures")
	}
	if !errors.Is(err, first) || !errors.Is(err, second) {
		t.Errorf("closeAll lost one of the failures: %v", err)
	}

	if err := closeAll([]func() error{func() error { return nil }, nil}); err != nil {
		t.Errorf("closeAll on clean closers returned %v", err)
	}
}
