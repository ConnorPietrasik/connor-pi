package cli

import (
	"fmt"
	"slices"
	"testing"
)

type rpcOrderImplementation = struct {
	name  string
	start func(t *testing.T, extraEnv ...string) (*rpcProcess, string)
}

// rpcOrderImplementations are Pi and Pig, and Pig with a sibling extension in the same packed Node process.
func rpcOrderImplementations() []rpcOrderImplementation {
	impls := slices.Clone(rpcShutdownImplementations)
	return append(impls, rpcOrderImplementation{"pig-with-sibling", startRPCShutdownFixtureWithSibling})
}

// The same ordering without an extension: Pi's own listener writes agent_settled in the microtasks after agent_end, so a get_state sent on seeing agent_end is answered after it. The race is between Pig's stdin goroutine and the Session's settle path, so every round repeats it.
func TestRPCCommandAfterAgentEndWithoutExtensionsAnswersAfterAgentSettled(t *testing.T) {
	p := startRPCProcess(t, []string{"PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic"}, "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-session", "--model", "test-faux/faux-1")
	awaitReady(p)
	for round := range 40 {
		p.sendJSON(map[string]any{"id": fmt.Sprintf("p%d", round), "type": "prompt", "message": "hello"})
		p.await("agent_end", func(r rpcRecord) bool { return r["type"] == "agent_end" })
		id := fmt.Sprintf("s%d", round)
		p.sendJSON(map[string]any{"id": id, "type": "get_state"})
		var after []string
		p.await("the get_state response", func(r rpcRecord) bool {
			after = append(after, fmt.Sprint(r["type"]))
			return r["id"] == id
		})
		if want := []string{"agent_settled", "response"}; !slices.Equal(after, want) {
			t.Fatalf("round %d: records after agent_end = %v, want %v\n%s", round, after, want, p.stderr.String())
		}
	}
	p.closeAndWait("after the last round")
}
