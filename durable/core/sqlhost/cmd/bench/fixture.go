// SPDX-FileCopyrightText: Copyright Hewlett Packard Enterprise Development LP
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Pi-in-Go/PiG/durable/harness"
)

// seedBatch is the number of turns one seeding batch writes before the store is closed and reopened, as
// durable/interop/bench.mjs seeds.

const seedBatch = 50

// seedRecord is the seed .json: the fingerprint of the last seeding model call's context, the wall time of the
// whole seed, the store's size and the row count of each table.
type seedRecord struct {
	Target      string           `json:"target"`
	Workload    string           `json:"workload,omitempty"`
	Turns       int              `json:"turns"`
	Fingerprint string           `json:"fingerprint"`
	SeedMs      int64            `json:"seedMs"`
	Bytes       int64            `json:"bytes"`
	Tables      map[string]int64 `json:"tables"`
}

// benchOptions are the options of a fixture run: the bench.mjs workload on the real clock, untraced.
func benchOptions(db, workload string, finish func(context.Context, harness.Harness, *script, measured) error) options {
	o := options{db: db, variant: "full", label: "m", tools: measuredTools, workload: workload, finish: finish}
	if summarizes(workload) {
		o.payloadKB = summaryPayloadKB
	}
	return o
}

// labelOf is a seed record's workload: omitted for the standard workload, as bench.mjs omits it.
func labelOf(workload string) string {
	if workload == workloadStandard {
		return ""
	}
	return workload
}

// seedFixture writes DIR/<target>-<size>.sqlite from zero and its .json seed record, in batches of seedBatch turns,
// closing and reopening the store between batches as bench.mjs does.
func seedFixture(ctx context.Context, dir string, size int, target, workload string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	work := filepath.Join(dir, target+"-work.sqlite")
	removeStore(work)
	started := time.Now()
	fp := ""
	for done := 0; done < size; done += seedBatch {
		o := benchOptions(work, workload, func(ctx context.Context, s harness.Harness, sc *script, _ measured) error {
			fp = sc.benchFingerprint()
			return s.Close(ctx)
		})
		o.seedFrom, o.seed = done, min(done+seedBatch, size)
		if err := run(ctx, o); err != nil {
			return fmt.Errorf("seed %d-%d: %w", o.seedFrom, o.seed, err)
		}
	}
	seedMs := time.Since(started).Milliseconds()
	fixture := filepath.Join(dir, fmt.Sprintf("%s-%d.sqlite", target, size))
	removeStore(fixture)
	if err := os.Rename(work, fixture); err != nil {
		return err
	}
	removeStore(work)
	bytes, tables, err := fileStats(ctx, fixture)
	if err != nil {
		return err
	}
	rec, err := json.Marshal(seedRecord{Target: target, Workload: labelOf(workload), Turns: size, Fingerprint: fp, SeedMs: seedMs, Bytes: bytes, Tables: tables})
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "%s\n", rec)
	return os.WriteFile(fixture+".json", rec, 0o644)
}

// fileStats is bench.mjs's bytes (the closed store's file size) and tables (row count per table).
func fileStats(ctx context.Context, path string) (int64, map[string]int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, nil, err
	}
	_, tables, err := storeStats(ctx, path)
	return info.Size(), tables, err
}

func removeStore(path string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(path + suffix) // absent is fine
	}
}

// copyFile streams the fixture to its scratch copy, so the measured process's peak resident set does not include the fixture's
// size (bench.mjs copies with copyFileSync, outside the JS heap).
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }() // read-only: a close error loses nothing
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close() // the copy error is the one to report
		return err
	}
	return out.Close()
}
