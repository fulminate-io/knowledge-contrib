// SPDX-License-Identifier: Apache-2.0

package walk

import "testing"

// TestAnOmittedBoundResolvesToTheDefault reads the value concurrency() returns
// for an omitted bound and for an in-range one. The walk cannot show it: fanOut
// clamps any bound to the five enumerations it runs.
func TestAnOmittedBoundResolvesToTheDefault(t *testing.T) {
	three := 3
	for _, arm := range []struct {
		name   string
		params Params
		want   int
	}{
		{name: "omitted", params: Params{}, want: DefaultConcurrency},
		{name: "in-range", params: Params{MaxConcurrency: &three}, want: 3},
	} {
		got, err := arm.params.concurrency()
		if err != nil {
			t.Errorf("%s: the bound was refused: %v", arm.name, err)
			continue
		}
		if got != arm.want {
			t.Errorf("%s: the bound resolved to %d, want %d", arm.name, got, arm.want)
		}
	}
}
