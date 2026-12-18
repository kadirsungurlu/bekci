package metrics

import (
	"encoding/json"
	"testing"
)

func TestSwarmFrom(t *testing.T) {
	raw := `[
	 {"Spec":{"Name":"web","Mode":{"Replicated":{"Replicas":3}}},"ServiceStatus":{"RunningTasks":1,"DesiredTasks":3}},
	 {"Spec":{"Name":"agent","Mode":{"Global":{}}},"ServiceStatus":{"RunningTasks":4,"DesiredTasks":4}},
	 {"Spec":{"Name":"migrate","Mode":{"ReplicatedJob":{}}},"ServiceStatus":{"RunningTasks":0,"DesiredTasks":1}},
	 {"Spec":{"Name":"old","Mode":{"Replicated":{}}}}
	]`
	var list []swarmListItem
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		t.Fatal(err)
	}
	got := swarmFrom(list)
	if len(got) != 2 || got[0].Name != "agent" || got[0].Mode != "global" || got[0].Missing() != 0 {
		t.Fatalf("%+v", got)
	}
	if got[1].Name != "web" || got[1].Desired != 3 || got[1].Running != 1 || got[1].Missing() != 2 {
		t.Fatalf("%+v", got[1])
	}
	s := Sample{Stats: &Stats{Swarm: &[]SwarmService{{Name: " x ", Desired: -1, Running: -2}, {Name: ""}}}}
	s.Sanitize()
	if l := *s.Stats.Swarm; len(l) != 1 || l[0].Name != "x" || l[0].Desired != 0 || l[0].Running != 0 {
		t.Fatalf("sanitize %+v", l)
	}
}
