package collab

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"

	"hsractionsequence/internal/axissearch"
)

func loadScheduleFixture(t testing.TB, path string, enemyCount int) (*Engine, Schedule) {
	t.Helper()
	file, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var request struct {
		Config Config   `json:"config"`
		Search Schedule `json:"search"`
	}
	if err := json.Unmarshal(file, &request); err != nil {
		t.Fatal(err)
	}
	legacy, _ := loadReplay(t)
	request.Config.EnemyCount = enemyCount
	engine, err := New(legacy.metadata, request.Config)
	if err != nil {
		t.Fatal(err)
	}
	return engine, request.Search
}

func TestLegalFourMemberAxis(t *testing.T) {
	for _, test := range []struct {
		enemies int
		total   float64
	}{
		{1, 15604621.33226429}, {5, 25678784.39189254},
	} {
		engine, settings := loadScheduleFixture(t, "testdata/legal22-search.json", test.enemies)
		_, result, evaluated, err := engine.Search(settings)
		if err != nil {
			t.Fatal(err)
		}
		if evaluated != 1 || len(result.Rows) != 123 || math.Abs(result.Total-test.total) > 1e-6 {
			t.Errorf("%d targets: got %d rows, %.8f total", test.enemies, len(result.Rows), result.Total)
		}
	}
}

func TestMemoryOpeningAdvanceAndSummon(t *testing.T) {
	engine, settings := loadScheduleFixture(t, "testdata/memory-search.json", 1)
	settings.Huohuo = nil
	settings.Limit = 45
	settings.FixedPolicy = &Policy{}
	for _, vonwacq := range []bool{false, true} {
		settings.Memory.Vonwacq = vonwacq
		settings.Memory.Technique = true
		_, result, _, err := engine.Search(settings)
		if err != nil {
			t.Fatal(err)
		}
		remaining := 0.7
		if vonwacq {
			remaining = 0.3
		}
		wantAV := 10000 / settings.Memory.Speed * remaining
		if len(result.Actions) < 2 || result.Actions[0].Kind != "memoryTechnique" || result.Actions[0].MemCharge != nil ||
			result.Actions[1].Kind != "memorySkill" || math.Abs(result.Actions[1].AV-wantAV) > 1e-10 ||
			result.Actions[1].MemCharge == nil || math.Abs(*result.Actions[1].MemCharge-0.93) > 1e-10 {
			t.Fatalf("unexpected opening with Vonwacq=%v: %+v", vonwacq, result.Actions)
		}
	}
}

func TestSearchSchedulesEnemyAndSummonBeforeNaturalTurns(t *testing.T) {
	engine, _ := loadReplay(t)
	settings := Schedule{Limit: 50, EllenSpeed: 200, AstraSpeed: 200,
		EnemySpeed: 200, EnemyEnergy: 10, EllenInitialEnergy: 220,
		AstraInitialEnergy: 230, AllowExpected: true}
	policy, result, evaluated, err := engine.Search(settings)
	if err != nil {
		t.Fatal(err)
	}
	if evaluated != 32 || result.Total <= 0 || engine.simulate(settings, policy, false).Total != result.Total {
		t.Fatalf("unexpected score convergence: policy %+v, evaluated %d, score %v", policy, evaluated, result.Total)
	}
	actions := result.Actions
	if len(actions) != 7 {
		t.Fatalf("expected seven action events, got %+v", actions)
	}
	want := []string{"sharkboo", "enemyAttack", "astraUltimate", "ellenUltimate", "astraSkill", "ellenEnhanced", "astraBasic"}
	for i, action := range actions {
		if action.Kind != want[i] || action.AV != 50 {
			t.Fatalf("action %d: got %+v, want %s at 50 AV", i, action, want[i])
		}
	}
	if actions[0].EllenEnergy != 225 || actions[0].AstraEnergy != 230 ||
		actions[1].EllenEnergy != 235 || actions[1].AstraEnergy != 240 ||
		actions[2].AstraEnergy != 45 || actions[3].EllenEnergy != 25 ||
		!actions[4].ExtraTurn || actions[6].ExtraTurn {
		t.Fatalf("unexpected energy before/after ultimates: %+v", actions[:4])
	}
}

func TestSearchScalesEnemyEnergyPerCharacter(t *testing.T) {
	engine, _ := loadReplay(t)
	_, result, _, err := engine.Search(Schedule{Limit: 49, EllenSpeed: 101, AstraSpeed: 166,
		EnemySpeed: 205, EnemyEnergy: 10, EllenEnergyRegen: 0.244})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Actions) != 1 {
		t.Fatalf("expected one enemy action, got %+v", result.Actions)
	}
	first := result.Actions[0]
	if first.Kind != "enemyAttack" || math.Abs(first.EllenEnergy-12.44) > 1e-10 || first.AstraEnergy != 10 {
		t.Fatalf("wrong enemy action or energy: %+v", first)
	}
}

func TestMemoryTechniqueDelaysEnemyAndAddsSyncopation(t *testing.T) {
	engine, settings := loadScheduleFixture(t, "testdata/memory-search.json", 1)
	settings.Memory.Technique = true
	settings.Limit, settings.EnemySpeed = 150, 200
	settings.FixedPolicy = &Policy{}
	_, result, _, err := engine.Search(settings)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) < 2 || result.Rows[0].Skill != "记忆如往日重现" ||
		result.Rows[1].Syncopation != engine.initial.sync+1 ||
		result.Rows[1].BiteForce != engine.initial.bite {
		t.Fatal("the opening attack should grant syncopation and preserve bite force")
	}
	var enemyActions []float64
	for _, action := range result.Actions {
		if action.Kind == "enemyAttack" {
			enemyActions = append(enemyActions, action.AV)
		}
	}
	if len(enemyActions) != 2 || enemyActions[0] != 75 || enemyActions[1] != 125 {
		t.Fatalf("expected a 50%% opening delay followed by normal intervals, got %v", enemyActions)
	}
}

func BenchmarkSearch300AV(b *testing.B) {
	engine, _ := loadReplay(b)
	settings := Schedule{Limit: 300, EllenSpeed: 101, AstraSpeed: 165.832,
		EnemySpeed: 205, EnemyEnergy: 10, EllenInitialEnergy: 120, AstraInitialEnergy: 120, AllowExpected: true}
	// Match the five-target comparison fixture's starting resources.
	engine.initial = state{bite: 3}
	b.ReportAllocs()
	for b.Loop() {
		if _, _, _, err := engine.Search(settings); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFourMemberSearch300AV(b *testing.B) {
	engine, settings := loadScheduleFixture(b, "testdata/memory-search.json", 5)
	b.ReportAllocs()
	for b.Loop() {
		if _, _, _, err := engine.Search(settings); err != nil {
			b.Fatal(err)
		}
	}
}

func TestRefineKeepsSeedAndReplaysSelectedPolicy(t *testing.T) {
	engine, settings := loadScheduleFixture(t, "testdata/legal22-search.json", 5)
	seed := *settings.FixedPolicy
	_, baseline, _, err := engine.Search(settings)
	if err != nil {
		t.Fatal(err)
	}
	settings.FixedPolicy = nil
	settings.Refine = &Refinement{Budget: 200, Seeds: []Policy{seed, seed}}
	policy, result, evaluated, err := engine.Search(settings)
	if err != nil {
		t.Fatal(err)
	}
	if evaluated != 384+200 || result.Total < baseline.Total {
		t.Fatalf("refinement evaluated %d policies and scored %.2f, seed scored %.2f", evaluated, result.Total, baseline.Total)
	}
	settings.Refine, settings.FixedPolicy = nil, &policy
	_, replay, _, err := engine.Search(settings)
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != replay.Total || len(result.Rows) != len(replay.Rows) {
		t.Fatal("the winning policy did not reproduce its result")
	}
}

func TestSampledCritReportReplaysP90(t *testing.T) {
	engine, s := loadScheduleFixture(t, "testdata/memory-search.json", 5)
	s.AllowExpected = false
	s.SampleCrits = &axissearch.Options{Seed: 42, SearchSamples: 20, ReportSamples: 100}
	policy, result, evaluated, err := engine.Search(s)
	if err != nil {
		t.Fatal(err)
	}
	if evaluated != 384 || result.DamageMode != "sampled" || result.Distribution == nil || len(result.Rows) == 0 {
		t.Fatal("missing sampled search output")
	}
	report := *result.Distribution
	if report.Samples != 100 || report.Objective != "p90" || result.Total != report.P90 || report.P50 >= report.P90 {
		t.Fatalf("invalid distribution %+v or replay %.2f", report, result.Total)
	}
	s.FixedPolicy = &policy
	_, replay, _, err := engine.Search(s)
	if err != nil {
		t.Fatal(err)
	}
	if *replay.Distribution != report || replay.Total != result.Total {
		t.Fatal("held-out evaluation changed for the same policy")
	}
}

func TestDeterministicSearchRejectsSubCapEffectiveCrit(t *testing.T) {
	engine, _ := loadReplay(t)
	engine.kit.targets = 1
	engine.kit.panel[0].CritRate = .9999
	// Astra's permanent trace supplies the missing rate; check the live rate
	// rather than making every panel independently display 100%.
	engine.kit.panel[1].CritRate = 1 - engine.kit.astraStats[0]
	s := Schedule{Limit: 100, EllenSpeed: 200, AstraSpeed: 150}
	_, _, _, err := engine.Search(s)
	var rejected *NoDeterministicAxis
	if !errors.As(err, &rejected) || rejected.variance.critActor != ellen {
		t.Fatalf("expected a sub-cap Ellen hit, got %v", err)
	}
	engine.kit.panel[0].CritRate = 1
	_, result, _, err := engine.Search(s)
	if err != nil || result.DamageMode != "deterministic" || result.Total <= 0 || result.Distribution != nil {
		t.Fatalf("100%% effective hits should produce a fixed total, got %+v, %v", result, err)
	}
}

func TestDeterministicSearchRejectsDamageChangingBounces(t *testing.T) {
	engine, _ := loadReplay(t)
	engine.kit.panel[0].CritRate, engine.kit.panel[1].CritRate = 1, 1
	engine.kit.targets = 5
	engine.initial.bite = 6
	s := Schedule{Limit: 51, EllenSpeed: 200, AstraSpeed: 100, FixedPolicy: &Policy{EnhancedMinBite: 3}}
	_, _, _, err := engine.Search(s)
	var rejected *NoDeterministicAxis
	if !errors.As(err, &rejected) || rejected.variance.bounceSkill == "" {
		t.Fatalf("want random damage from different bounce targets, got %v", err)
	}
	engine.kit.targets = 1
	_, result, _, err := engine.Search(s)
	if err != nil || result.DamageMode != "deterministic" {
		t.Fatalf("single-target bounces should be deterministic: %v", err)
	}
}
