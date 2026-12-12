// SPDX-FileCopyrightText: Copyright Hewlett Packard Enterprise Development LP
// SPDX-License-Identifier: MIT

// Command countgate measures what the Durable core costs on a recorded workload (package counts): bytes allocated, mallocs,
// and the growth of the live set per turn.
//
//	countgate measure --rec FILE --size N   cells of the replays of one recording
//	countgate replay --rec FILE   replay a recording (a trap report's ring), print what it cost
//	countgate flat --rec FILE   the live set after each turn of a long recording through the native core; fails unless it is flat (the Durable 0.5.0 bar)
//	countgate replay-native FILE         replay the recording through the native core, nothing else
//
// Every replay compares each step with the step of the recorded run and stops at the first difference.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/Pi-in-Go/PiG/durable/core/contracttest/counts"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "measure":
		err = measure(os.Args[2:])
	case "replay":
		err = replay(os.Args[2:])
	case "flat":
		err = flat(os.Args[2:])
	case "replay-native":
		err = replayNative(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "countgate:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: countgate measure|replay|flat|replay-native ...")
	os.Exit(2)
}

func measure(args []string) error {
	fs := flag.NewFlagSet("measure", flag.ExitOnError)
	rec := fs.String("rec", "", "recording (bench --record)")
	size := fs.Int("size", 0, "turns of history in the fixture the recording started from")
	out := fs.String("out", "", "report file (default stdout)")
	settle := fs.Int("settle", 0, "warm turns to leave out of the warm phase before it is folded (counts.SettleWarm)")
	_ = fs.Parse(args)
	if *rec == "" || *size <= 0 {
		return fmt.Errorf("measure needs --rec and --size")
	}
	r, err := counts.Load(*rec)
	if err != nil {
		return err
	}
	ivs, err := counts.ReplayNative(r)
	if err != nil {
		return err
	}
	//portlint:allow all count-gate report with no Pi counterpart: counts.mjs parses it, so member order and HTML escaping are not observed
	data, err := json.MarshalIndent(counts.Cells(*size, counts.Phases(counts.SettleWarm(ivs, *settle))), "", "\t")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if *out == "" {
		_, err = os.Stdout.Write(data)
		return err
	}
	return os.WriteFile(*out, data, 0o644)
}

// replay runs a recording through the native core, step by step, and prints what each interval cost.
// It is the deterministic local replay of a trap: a core that traps or panics on the recorded events does it here, under a
// debugger if the caller wants one, and a divergence from a recorded step is reported with its event.
func replay(args []string) error {
	fs := flag.NewFlagSet("replay", flag.ExitOnError)
	rec := fs.String("rec", "", "recording (bench --record, or the host's FlightRecorder.recording())")
	_ = fs.Parse(args)
	if *rec == "" {
		return fmt.Errorf("replay needs --rec")
	}
	r, err := counts.Load(*rec)
	if err != nil {
		return err
	}
	fmt.Printf("%d events\n", len(r.Entries))
	ivs, err := counts.ReplayNative(r)
	if err != nil {
		return err
	}
	fmt.Println("native: replayed")
	//portlint:allow all count-gate report with no Pi counterpart: counts.mjs parses it, so member order and HTML escaping are not observed
	data, err := json.MarshalIndent(counts.Phases(ivs), "", "\t")
	if err != nil {
		return err
	}
	fmt.Printf("%s\n", data)
	return nil
}

// flat replays a recording natively and prints the live set (the heap after a full collection, less the baseline taken before the
// first step) after each turn. The bar is a live set that stops growing: the growth per turn over the second half of the turns is
// 0 bytes, whatever the first turns built (a context window fills, then holds). A short recording cannot show it: the live set of
// five warm turns can fall while a long run keeps climbing.
func flat(args []string) error {
	fs := flag.NewFlagSet("flat", flag.ExitOnError)
	rec := fs.String("rec", "", "a recording of many turns (bench --record --turns N)")
	_ = fs.Parse(args)
	if *rec == "" {
		return fmt.Errorf("flat needs --rec")
	}
	r, err := counts.Load(*rec)
	if err != nil {
		return err
	}
	ivs, err := counts.ReplayNative(r)
	if err != nil {
		return err
	}
	live := counts.LiveCurve(ivs)
	if len(live) < 8 {
		return fmt.Errorf("flat needs at least 8 turns, the recording has %d", len(live))
	}
	for _, i := range []int{0, len(live) / 4, len(live) / 2, 3 * len(live) / 4, len(live) - 1} {
		fmt.Printf("turn %4d  live %d bytes\n", i+1, live[i])
	}
	growth := counts.SteadyGrowth(live)
	fmt.Printf("live-set growth per turn over the last %d turns: %d bytes (the bar is 0)\n", len(live)-1-len(live)/2, growth)
	if growth != 0 {
		return fmt.Errorf("the live set is not flat: %d bytes per turn", growth)
	}
	return nil
}

func replayNative(args []string) error {
	if len(args) != 1 {
		usage()
	}
	r, err := counts.Load(args[0])
	if err != nil {
		return err
	}
	_, err = counts.ReplayNative(r)
	return err
}
