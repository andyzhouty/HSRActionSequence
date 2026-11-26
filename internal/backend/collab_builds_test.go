package backend

import (
	"bytes"
	"encoding/json"
	"testing"

	"hsractionsequence/internal/collab"
)

func TestDeterministicBuildBeatsHigherExpectedDamage(t *testing.T) {
	service := New(DataPaths{})
	search := collab.Schedule{Limit: 120, EllenSpeed: 150, AstraSpeed: 155}
	build := collabBuild{ID: "full-crit", Search: search, Config: collab.Config{EnemyCount: 1,
		Ellen: collab.Panel{Attack: 2500, CritRate: 1, CritDamage: 1.8}, Astra: collab.Panel{Attack: 2800, CritRate: 1, CritDamage: 1}}}
	risky := build
	risky.ID = "higher-expected"
	risky.Config.Ellen.Attack, risky.Config.Ellen.CritRate = 4500, .99
	call := func(req request) response {
		t.Helper()
		req.Team = team
		input, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := service.Simulate(bytes.NewReader(input), nil, &out); err != nil {
			t.Fatalf("run: %v", err)
		}
		var response response
		if err := json.Unmarshal(out.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response
	}
	search.AllowExpected = true
	riskyExpected := call(request{Config: risky.Config, Search: &search})
	result := call(request{Builds: []collabBuild{risky, build}})
	if result.BestCandidate != build.ID || result.DamageMode != "deterministic" || len(result.RejectedBuilds) != 1 || result.RejectedBuilds[0] != risky.ID || riskyExpected.Total <= result.Total {
		t.Fatalf("want deterministic build over %.2f expected, got %s %.2f and rejects %v", riskyExpected.Total, result.BestCandidate, result.Total, result.RejectedBuilds)
	}
}
