// SPDX-FileCopyrightText: Copyright Hewlett Packard Enterprise Development LP
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// copyFile streams: copying a 64 MiB fixture allocates a bounded buffer at most, never the file, so a measured run's peak
// resident set does not grow with the fixture's size. The copy is byte-identical, including data at the end of the file.
func TestCopyFileDoesNotHoldTheFixtureInMemory(t *testing.T) {
	const size = 64 << 20
	dir := t.TempDir()
	from, to := filepath.Join(dir, "fixture.sqlite"), filepath.Join(dir, "copy.sqlite")
	f, err := os.Create(from)
	if err != nil {
		t.Fatal(err)
	}
	head, tail := []byte("SQLite format 3\x00"), []byte("last page")
	if _, err := f.Write(head); err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt(tail, size-int64(len(tail))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, bytes.Repeat([]byte{1}, size+4096), 0o644); err != nil { // a longer stale copy is truncated
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := copyFile(from, to); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
		t.Fatalf("copying a %d MiB file allocated %d KiB; the copy must stream", size>>20, grew>>10)
	}
	got, err := os.ReadFile(to)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != size || !bytes.HasPrefix(got, head) || !bytes.HasSuffix(got, tail) || bytes.ContainsRune(got[len(head):size-len(tail)], 1) {
		t.Fatalf("copy of %d bytes is not the fixture (%d bytes)", size, len(got))
	}
}

// summaryText is bench.mjs's SUMMARY byte for byte (sha256 of the JavaScript string's UTF-8), and BENCH_WORKLOAD accepts
// exactly bench.mjs's values.
func TestSummaryTextAndWorkloadOf(t *testing.T) {
	if sum := sha256.Sum256([]byte(summaryText)); hex.EncodeToString(sum[:]) != "44ee05b51d3f650065b262aa79230e047fb304a4207bb6ad1b1ef1ecabe22cab" || len(summaryText) != summaryChars {
		t.Fatalf("summaryText: %d bytes, sha256 %x", len(summaryText), sum)
	}
	for v, want := range map[string]string{"": workloadStandard, "standard": workloadStandard, "summary": workloadSummary, "summary-blocking": workloadSummaryBlocking} {
		if got, err := workloadOf(v); err != nil || got != want {
			t.Errorf("workloadOf(%q) = %q, %v; want %q", v, got, err, want)
		}
	}
	for _, v := range []string{"Summary", "stress", " summary", "summary "} {
		if _, err := workloadOf(v); err == nil {
			t.Errorf("workloadOf(%q) accepted", v)
		}
	}
}
