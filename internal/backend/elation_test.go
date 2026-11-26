package backend

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"hsractionsequence/internal/axissearch"
	"hsractionsequence/internal/elation"
)

func TestNativeElationSearchReplay(t *testing.T) {
	service := New(DataPaths{})
	profiles := make([]elation.Profile, 0, 4)
	for i, cid := range []string{"1506", "1501", "1503", "1511"} {
		energy := [...]float64{0, 85, 90, 0}[i]
		profiles = append(profiles, elation.Profile{CID: cid, Eidolon: 2, BaseSpeed: 100, Speed: [...]float64{173.2, 165.3, 157.4, 169.5}[i],
			Attack: 3050, Defense: 3000, CritRate: .5, CritDamage: 1, EffectRes: .13, InitialEnergy: &energy,
			EnergyRegen: [...]float64{0, .244, .194, 0}[i], DamageBonus: [...]float64{0, 0, 0, .6}[i],
			LightCone: [...]int{23057, 23053, 23055, 23065}[i], Refinement: 1})
	}
	config := elation.Scenario{Profiles: profiles, Resistance: .2, Box: elation.BoxConfig{Model: "uniform"}}
	teamName := elation.TeamName
	policy := elation.Policy{WolfUltMinScore: 60, WolfUltRushWindow: 35, SparxieJackpots: 1}
	type replay struct {
		Policy elation.Policy `json:"policy"`
		Seed   uint32         `json:"seed"`
	}
	type search struct {
		axissearch.Options
		Policies []elation.Policy `json:"policies"`
	}
	type testResult struct {
		elation.Result
		Policy elation.Policy `json:"policy"`
	}
	call := func(mode string, value any) testResult {
		t.Helper()
		input, err := json.Marshal(map[string]any{"team": teamName, "config": config, mode: value})
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := service.Simulate(bytes.NewReader(input), nil, &out); err != nil {
			t.Fatal(err)
		}
		var result testResult
		if err := json.Unmarshal(out.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(out.Bytes(), []byte(`"p10"`)) {
			t.Fatal("P10 was displayed")
		}
		return result
	}
	reference := call("replay", replay{Policy: policy, Seed: 1})
	if math.Abs(reference.Total-45930185.023) > 0.02 {
		t.Fatalf("TS reference mismatch: %.10f", reference.Total)
	}
	other := policy
	other.SparxieJackpots = 2
	report := call("search", search{Options: axissearch.Options{Seed: 13, SearchSamples: 20, ReportSamples: 100}, Policies: []elation.Policy{policy, other}})
	d := report.Distribution
	if d == nil || !(d.P90 > d.P50 && d.P50 > 0) || d.P90 != report.Total {
		t.Fatalf("invalid random search report: %+v", d)
	}
	r := call("replay", replay{Policy: report.Policy, Seed: d.SampleSeed})
	if r.Total != d.P90 || !reflect.DeepEqual(r.Rows, report.Rows) {
		t.Fatal("reported P90 was not reproducible")
	}

	teamName = elation.YaoTeamName
	profiles[1].CID, profiles[1].Eidolon, profiles[1].LightCone, profiles[1].DamageBonus = "1502", 0, 23054, .4
	config.EnemySpeed, config.AhaBaseSpeedRule = 205, "starInParty"
	config.Box = elation.BoxConfig{Model: "resourceDependentV1", BeanTail: .1, SPTail: .25}
	policy = elation.Policy{WolfUltMinScore: 140, WolfUltRushWindow: 35}
	reference = call("replay", replay{Policy: policy, Seed: 41})
	if math.Abs(reference.Total-45074204.20) > .01 {
		t.Fatalf("Yao TS reference mismatch: %.10f", reference.Total)
	}
	var fixedMoments int
	for _, row := range reference.Rows {
		if row.Skill == "互动" {
			t.Fatal("Sparxie action leaked into Yao lineup")
		}
		if row.Detail == "额外时刻，计入20笑点" {
			fixedMoments++
		}
	}
	if fixedMoments == 0 {
		t.Fatal("Yao Q did not trigger a fixed-joke Aha Moment")
	}
	other = policy
	other.WolfUltBeforeAha, other.YaoUltTiming = true, "score240"
	report = call("search", search{Options: axissearch.Options{Seed: 93, SearchSamples: 20, ReportSamples: 100}, Policies: []elation.Policy{policy, other}})
	d = report.Distribution
	if d == nil || d.P90 != report.Total {
		t.Fatalf("invalid Yao distribution: %+v", d)
	}
	r = call("replay", replay{Policy: report.Policy, Seed: d.SampleSeed})
	if r.Total != d.P90 || !reflect.DeepEqual(r.Rows, report.Rows) {
		t.Fatal("Yao P90 was not reproducible")
	}
}
