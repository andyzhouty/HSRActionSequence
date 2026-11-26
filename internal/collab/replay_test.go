package collab

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"hsractionsequence/internal/gamedata"
)

func loadReplay(tb testing.TB) (*Engine, []Action) {
	tb.Helper()
	file, err := os.Open("../../src/data/damageMetadata.json")
	if err != nil {
		tb.Fatal(err)
	}
	defer file.Close()
	data, err := gamedata.ReadDamageMetadata(file)
	if err != nil {
		tb.Fatal(err)
	}
	fixture, err := os.ReadFile("testdata/replay.json")
	if err != nil {
		tb.Fatal(err)
	}
	var request struct {
		Config  Config
		Actions []Action
	}
	if err := json.Unmarshal(fixture, &request); err != nil {
		tb.Fatal(err)
	}
	engine, err := New(data, request.Config)
	if err != nil {
		tb.Fatal(err)
	}
	return engine, request.Actions
}

func TestReplay(t *testing.T) {
	engine, actions := loadReplay(t)
	full, err := engine.Replay(actions, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Rows) != 24 || math.Abs(full.Total-589190.78935814) > 1e-6 {
		t.Fatalf("unexpected replay: %d rows, total %.12f", len(full.Rows), full.Total)
	}
	score, err := engine.Replay(actions, false)
	if err != nil || score.Rows != nil || score.Total != full.Total {
		t.Fatalf("scoring disagreed with replay: %+v, %v", score, err)
	}
	linkedBounces := 0
	for _, row := range full.Rows {
		if row.Skill == "零号连线·额外弹射" {
			linkedBounces++
			if row.BiteForce != 6 || row.Heat != 0 || row.Expected <= 0 {
				t.Fatalf("unexpected linked attack: %+v", row)
			}
		}
		if strings.HasPrefix(row.Skill, "冰海潜游式") && (row.BiteForce != 0 || row.Heat != 0) {
			t.Fatalf("unexpected normal enhanced attack: %+v", row)
		}
	}
	if linkedBounces != 2 {
		t.Fatalf("got %d link bounce events", linkedBounces)
	}
}

func BenchmarkReplay(b *testing.B) {
	engine, actions := loadReplay(b)
	for _, mode := range []struct {
		name  string
		trace bool
	}{{"score", false}, {"trace", true}} {
		b.Run(mode.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := engine.Replay(actions, mode.trace); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestVersion4753LinkAndAstraEidolonOne(t *testing.T) {
	base, _ := loadReplay(t)
	panels := base.kit.panel
	panels[1].Rank = 1
	engine, err := New(base.metadata, Config{Ellen: panels[0], Astra: panels[1], EnemyCount: 1})
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Replay([]Action{{Kind: "astraUltimate"}}, true)
	if err != nil {
		t.Fatal(err)
	}
	var basic, linkedBlast, linkedBounce float64
	var trueHits int
	for _, row := range result.Rows {
		switch row.Skill {
		case "高歌，倾落华彩", "零号连线·利齿修剪法":
			basic = row.Expected
		case "零号连线·冰海潜游式":
			basic, linkedBlast = row.Expected, row.Expected
		case "零号连线·额外弹射":
			basic += row.Expected
			linkedBounce = row.Expected
		case "星魂·真实伤害":
			trueHits++
			if math.Abs(row.Expected-basic*0.24) > 1e-9 {
				t.Fatalf("wrong true damage: %+v, basic damage %v", row, basic)
			}
			basic = 0
		}
	}
	if trueHits != 3 || linkedBlast <= 0 || math.Abs(linkedBounce/linkedBlast-1.5) > 1e-12 {
		t.Fatalf("expected three 200%% bounces for a 400%% linked blast and one true hit per basic: %+v", result.Rows)
	}
}

func TestVersion4753EllenOverflowAndSignatureAdvance(t *testing.T) {
	base, _ := loadReplay(t)
	panels := base.kit.panel
	panels[0].Rank, panels[0].Cone, panels[1].Cone = 1, 23066, 23067
	initial := 6
	engine, err := New(base.metadata, Config{Ellen: panels[0], Astra: panels[1], InitialBiteForce: &initial})
	if err != nil {
		t.Fatal(err)
	}
	gear := [4]equipment{}
	for i, panel := range panels {
		gear[i], err = loadEquipment(engine.metadata, panel, i)
		if err != nil {
			t.Fatal(err)
		}
	}
	b := liveBattle{battle: newBattle(engine, true, 8), equipment: gear, drinkUntil: 3}
	b.startEllenTurn(false)
	b.startEllenTurn(false)
	if b.pendingAdvance != 0.2 || b.state.bite != 6 {
		t.Fatalf("wrong overflow cap: %+v", b)
	}
	b.enhanced(false, 0)
	if math.Abs(b.pendingAdvance-0.45) > 1e-12 || b.state.bite != 0 {
		t.Fatalf("wrong six-bite E1 settlement: %+v", b)
	}
	settings := Schedule{Limit: 80, EllenSpeed: 100, AstraSpeed: 100,
		AstraInitialEnergy: 240, AllowExpected: true, FixedPolicy: &Policy{EnhancedMinBite: 3}}
	_, result, _, err := engine.Search(settings)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range result.Actions {
		if (action.Kind == "astraBasic" || action.Kind == "astraSkill") && !action.ExtraTurn {
			if action.AV != 76 {
				t.Fatalf("Astra S1 should advance her own 100 AV interval to 76 AV: %+v", action)
			}
			return
		}
	}
	t.Fatal("Astra S1 did not provide a natural turn within the window")
}

func TestVersion4753MaxEidolonsSchedule(t *testing.T) {
	base, _ := loadReplay(t)
	panels := base.kit.panel
	panels[0].Rank, panels[1].Rank = 6, 6
	engine, err := New(base.metadata, Config{Ellen: panels[0], Astra: panels[1]})
	if err != nil {
		t.Fatal(err)
	}
	_, result, _, err := engine.Search(Schedule{Limit: 1, EllenSpeed: 100, AstraSpeed: 100,
		AstraInitialEnergy: 240, EllenInitialEnergy: 240, AllowExpected: true,
		FixedPolicy: &Policy{EnhancedMinBite: 6}})
	if err != nil {
		t.Fatal(err)
	}
	var astraUlts, ellenExtra int
	for _, action := range result.Actions {
		if action.Kind == "astraUltimate" {
			astraUlts++
		}
		if action.Kind == "ellenEnhanced" && action.ExtraTurn && action.AV == 0 {
			ellenExtra++
		}
	}
	if astraUlts != 2 || ellenExtra != 1 {
		t.Fatalf("unexpected E6 opening: %+v", result.Actions)
	}
}
