//go:build !pig_strip_mistral_conversations

package ai

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

// Every streaming parser must settle on any corrupted, truncated or spliced stream: no panic, no hang, and a stop reason other than
// pending. The seeds are valid streams of each API; mutateSSE damages them with a fixed pseudo-random sequence.
func mutateSSE(r *rand.Rand, s string) string {
	b := []byte(s)
	for range 1 + r.Intn(4) {
		if len(b) == 0 {
			break
		}
		switch r.Intn(5) {
		case 0:
			b = b[:r.Intn(len(b))]
		case 1:
			i := r.Intn(len(b))
			b[i] = byte(r.Intn(256))
		case 2:
			i := r.Intn(len(b))
			b = append(b[:i], b[min(len(b), i+1+r.Intn(8)):]...)
		case 3:
			i := r.Intn(len(b))
			j := r.Intn(len(b))
			b = append(b[:i], append([]byte(string(b[j:min(len(b), j+r.Intn(30))])), b[i:]...)...)
		case 4:
			b = []byte(strings.Replace(string(b), `"`, `\"`, 1+r.Intn(2)))
		}
	}
	return string(b)
}

func fuzzParse(t *testing.T, name, seed string, seedNum int64, n int, run func(in string) *AssistantMessage) {
	r := rand.New(rand.NewSource(seedNum))
	for i := range n {
		in := mutateSSE(r, seed)
		done := make(chan string, 1)
		go func() {
			defer func() {
				if e := recover(); e != nil {
					done <- fmt.Sprint("PANIC ", e)
				}
			}()
			m := run(in)
			if m.StopReason == "" || m.StopReason == StopReasonPending {
				done <- "PENDING " + string(m.StopReason)
				return
			}
			done <- ""
		}()
		select {
		case res := <-done:
			if res != "" {
				t.Errorf("%s iter %d: %s\n%q", name, i, res, in)
				return
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s iter %d HANG %q", name, i, in)
		}
	}
}
