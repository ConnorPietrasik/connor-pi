// SPDX-FileCopyrightText: Copyright Hewlett Packard Enterprise Development LP
// SPDX-License-Identifier: MIT

//go:build !unix

package main

// processCPU reports no process CPU time: this platform has no getrusage, so the traced and timed runs record none.
func processCPU() float64 { return 0 }
