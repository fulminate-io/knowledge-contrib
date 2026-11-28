// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"
	"time"
)

// chunk_test.go — the window alignment a re-collect rides, the chunk id, the
// entry-bounded times, and the entry block.

// TestWindowIsAlignedToTheUTCEpoch is the property that makes a chunk id stable
// across two collects whose requested ranges differ. An implementation that
// floors relative to the requested range or the first entry passes every other
// cell here.
func TestWindowIsAlignedToTheUTCEpoch(t *testing.T) {
	// 12:07:02 floors to 12:05:00, which is a multiple of five minutes from
	// the epoch and unrelated to any entry or request.
	ts := time.Date(2026, 3, 1, 12, 7, 2, 0, time.UTC)
	want := time.Date(2026, 3, 1, 12, 5, 0, 0, time.UTC)
	if got := windowStart(ts); !got.Equal(want) {
		t.Errorf("windowStart(%s) = %s, want %s", ts, got, want)
	}
	// An instant exactly on a boundary floors to ITSELF, so it belongs to the
	// later bucket rather than the earlier one.
	boundary := time.Date(2026, 3, 1, 12, 10, 0, 0, time.UTC)
	if got := windowStart(boundary); !got.Equal(boundary) {
		t.Errorf("windowStart(%s) = %s, want the boundary itself", boundary, got)
	}
	// One nanosecond earlier belongs to the earlier bucket.
	just := boundary.Add(-time.Nanosecond)
	if got := windowStart(just); !got.Equal(time.Date(2026, 3, 1, 12, 5, 0, 0, time.UTC)) {
		t.Errorf("windowStart(%s) = %s, want the 12:05 bucket", just, got)
	}
}

// TestEntriesOneSecondApartAcrossABoundaryLandInDifferentChunks is the
// observable consequence of the alignment.
func TestEntriesOneSecondApartAcrossABoundaryLandInDifferentChunks(t *testing.T) {
	before := time.Date(2026, 3, 1, 12, 9, 59, 0, time.UTC)
	after := time.Date(2026, 3, 1, 12, 10, 0, 0, time.UTC)
	entries := []LogEntry{{Timestamp: before, Message: "m"}, {Timestamp: after, Message: "m"}}
	chunks, err := assembleChunks(entries, []string{"s", "s"}, []string{"t", "t"})
	if err != nil {
		t.Fatalf("assembleChunks: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("two entries straddling a window boundary produced %d chunks, want 2", len(chunks))
	}
	if chunks[0].ID == chunks[1].ID {
		t.Error("the two chunks share an id")
	}
}

// TestChunkContentIsTheEntryBlock is the one value the parity golden cannot
// carry, because this collector deliberately emits entry text where the
// built-in emits a compressed block. It is asserted directly instead, against a
// hand-written expectation.
func TestChunkContentIsTheEntryBlock(t *testing.T) {
	later := time.Date(2026, 3, 1, 12, 7, 2, 0, time.UTC)
	earlier := time.Date(2026, 3, 1, 12, 6, 14, 0, time.UTC)
	// Supplied out of order, so the ascending-order rule is observable.
	entries := []LogEntry{{Timestamp: later, Message: "second"}, {Timestamp: earlier, Message: "first"}}

	const want = `2026-03-01T12:06:14.000000000Z	first
2026-03-01T12:07:02.000000000Z	second
`
	if got := encodeChunkContent(entries); got != want {
		t.Errorf("chunk content =\n%q\nwant\n%q", got, want)
	}
}

// TestChunkAssemblySkipsEntriesWithNoTemplate covers the entry that clustered
// nowhere: it contributes no chunk rather than a chunk pointing at a template
// with no node.
func TestChunkAssemblySkipsEntriesWithNoTemplate(t *testing.T) {
	entries := []LogEntry{{Timestamp: time.Unix(1, 0).UTC(), Message: ""}}
	chunks, err := assembleChunks(entries, []string{"s"}, []string{""})
	if err != nil {
		t.Fatalf("assembleChunks: %v", err)
	}
	if len(chunks) != 0 {
		t.Errorf("assembleChunks(entry with no template) = %d chunks for an entry with no template, want none", len(chunks))
	}
}

// TestChunkAssemblyRefusesMismatchedParallelSlices is the internal-consistency
// arm: a length mismatch is a programming error and is refused rather than
// silently truncating the walk.
func TestChunkAssemblyRefusesMismatchedParallelSlices(t *testing.T) {
	entries := []LogEntry{{Timestamp: time.Unix(1, 0).UTC()}, {Timestamp: time.Unix(2, 0).UTC()}}
	if _, err := assembleChunks(entries, []string{"s"}, []string{"t", "t"}); err == nil {
		t.Fatal("a stream-id slice shorter than the entry slice was accepted")
	}
}
