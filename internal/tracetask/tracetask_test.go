package tracetask

import (
	"slices"
	"testing"
)

func discover(selected ...string) Step { return Step{Kind: "discover", SelectedServices: selected} }
func invoke(service string) Step       { return Step{Kind: "invoke", Service: service} }

var schema = Step{Kind: "schema"}

func TestSplit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		steps []Step
		want  []int
	}{
		{"empty", nil, nil},
		{"one intent with many invokes", []Step{discover("github"), invoke("github"), invoke("github"), invoke("github")}, []int{0}},
		{"discover after invoke starts a task", []Step{discover("notion"), invoke("notion"), discover("notion"), invoke("notion")}, []int{0, 2}},
		{"consecutive discovers are one search", []Step{discover(), discover("roster"), schema, discover("roster"), invoke("roster")}, []int{0}},
		{"schema stays with its task", []Step{discover("roster"), schema, invoke("roster"), schema, invoke("roster")}, []int{0}},
		{"invoke on an undiscovered service starts a task", []Step{discover("roster"), invoke("roster"), invoke("github"), invoke("github")}, []int{0, 2}},
		{"invoke on any selected service stays", []Step{discover("roster", "github.prod"), invoke("roster"), invoke("github.prod")}, []int{0}},
		{"turn opening with remembered invokes", []Step{invoke("github"), invoke("github"), invoke("roster"), discover("linear"), invoke("linear")}, []int{0, 2, 3}},
		{"unseen service after an unmatched discover starts a task", []Step{discover(), invoke("github"), invoke("github")}, []int{0, 1}},
		{"returning to a service seen in the turn stays", []Step{
			discover("linear"), discover("roster"), invoke("linear"), invoke("roster"),
			discover("linear"), invoke("linear"), invoke("roster"), invoke("linear"), invoke("roster"),
		}, []int{0, 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Split(tc.steps); !slices.Equal(got, tc.want) {
				t.Fatalf("Split() = %v, want %v", got, tc.want)
			}
		})
	}
}
