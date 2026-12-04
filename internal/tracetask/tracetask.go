// Package tracetask splits the gateway requests of one agent turn into tasks.
//
// A host turn is one user message, and in long-horizon work it can run for
// hours and hold dozens of gateway requests. A task is the unit a reader
// follows instead: one discover_tools intent and the requests that act on it.
package tracetask

// Step is one gateway request of a turn, in arrival order.
type Step struct {
	Kind             string   // "discover", "schema" or "invoke"
	Service          string   // service an invoke targets
	SelectedServices []string // server IDs of tools a discover returned
}

// Split returns the index of the first step of each task. A new task starts
// when:
//   - a discover follows a task that already invoked something, since the
//     agent is asking for a new capability; discovers with no invoke between
//     them are one search and stay together;
//   - an invoke targets a service the turn has not touched yet, such as a
//     tool the agent remembered from an earlier turn, even right after a
//     discover with no matches. Returning to a service discovered or invoked
//     earlier in the turn keeps the current task: agents interleave services
//     within one investigation, and cutting there leaves a trail of one-call
//     tasks.
//
// Schema lookups stay with the current task. Time gaps never split a task:
// the gap between two gateway requests mixes model reasoning, local tool work
// and user confirmation, which the gateway cannot tell apart.
func Split(steps []Step) []int {
	var starts []int
	var invoked bool          // within the current task
	seen := map[string]bool{} // services discovered or invoked so far in the turn
	for i, step := range steps {
		cut := i == 0
		switch step.Kind {
		case "discover":
			cut = cut || invoked
		case "invoke":
			cut = cut || step.Service != "" && !seen[step.Service]
		}
		if cut {
			starts = append(starts, i)
			invoked = false
		}
		switch step.Kind {
		case "discover":
			for _, id := range step.SelectedServices {
				seen[id] = true
			}
		case "invoke":
			invoked = true
			if step.Service != "" {
				seen[step.Service] = true
			}
		}
	}
	return starts
}
