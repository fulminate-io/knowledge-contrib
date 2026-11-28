// SPDX-License-Identifier: Apache-2.0

package collect

import (
	"errors"
	"strings"
	"testing"
)

// render_internal_test.go — A RESOURCE WHOSE DETAIL CANNOT BE RENDERED IS
// REFUSED, NOT FLATTENED.
//
// WHY THIS IS AN INTERNAL TEST AND WHY THE ARM IS UNREACHABLE FROM OUTSIDE.
// Every value the six converters marshal today is one of this package's own API
// structs — strings, bools, ints and structs of those — and encoding/json cannot
// fail on any of them, so no recorded response, no injected status and no
// fixture can drive a converter into this arm. What can drive it is a CHANGE: a
// marshaled type gaining a channel, a function, a cyclic pointer or a
// json.Marshaler of its own. That change produces neither a compile error nor a
// red test elsewhere; it produces a node with an EMPTY content, in production,
// on a collect that reported success.
//
// So the arm is exercised where it can be: at the one function every converter
// renders through, with a value json genuinely cannot marshal.

// unmarshalable is a value encoding/json refuses. A channel is the shortest one
// and needs no cooperation from a Marshaler.
type unmarshalable struct {
	Ch chan int `json:"ch"`
}

// TestRenderContentRefusesWhatJSONRefusesAndRecordsIt covers renderContent's two
// arms. A value json cannot marshal is refused and recorded: accepting it would
// emit a node whose content is the empty string, which downstream is
// indistinguishable from a resource the provider said nothing about, and an
// unrecorded refusal would leave the walk asserting it saw everything. It is the
// partial class, because the provider answered and this collector could not
// carry what it answered, and the reason names the resource so an operator can
// go and look at it. An ordinary detail struct is accepted as the document a
// node carries and records nothing, so the refusal is of what json refuses
// rather than of everything.
func TestRenderContentRefusesWhatJSONRefusesAndRecordsIt(t *testing.T) {
	for _, tc := range []struct {
		name        string
		subject     string
		value       any
		wantOK      bool
		wantContent string
	}{
		{name: "unmarshalable", subject: "acme/api pipeline default", value: unmarshalable{}, wantOK: false, wantContent: ""},
		{name: "a variable detail", subject: "acme/api", value: variableDetail{Key: "API_KEY", Scope: scopeRepository, Secured: true},
			wantOK: true, wantContent: `{"key":"API_KEY","scope":"repository","secured":true}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var failures reads
			content, ok := renderContent(&failures, tc.subject, tc.value)
			if ok != tc.wantOK {
				t.Fatalf("renderContent accepted the value: %v, want %v", ok, tc.wantOK)
			}
			if content != tc.wantContent {
				t.Errorf("the rendered content is %q, want %q", content, tc.wantContent)
			}
			err := failures.err("bitbucket-variables")
			if tc.wantOK {
				if err != nil {
					t.Errorf("a successful render recorded a failure: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("the refusal was not recorded, so the walk would still assert it saw everything")
			}
			if !errors.Is(err, ErrPartial) {
				t.Errorf("a render failure was not classified as a partial read: %v", err)
			}
			if errors.Is(err, ErrDenied) || errors.Is(err, ErrRateLimited) {
				t.Errorf("a render failure was classified as a refusal or a rate limit: %v", err)
			}
			for _, want := range []string{tc.subject, "rendering its detail"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the reason does not name %q: %v", want, err)
				}
			}
		})
	}
}
