package sequence

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func realCatalog(t *testing.T) Catalog {
	t.Helper()
	characters, err := os.Open("../../src/data/characters.json")
	if err != nil {
		t.Fatal(err)
	}
	defer characters.Close()
	mechanics, err := os.Open("../../src/data/characterMechanics.json")
	if err != nil {
		t.Fatal(err)
	}
	defer mechanics.Close()
	catalog, err := ReadCatalog(characters, mechanics)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestOldSaveMemoryFirstSummonAndResummon(t *testing.T) {
	raw, err := os.ReadFile("testdata/memory.json")
	if err != nil {
		t.Fatal(err)
	}
	var save Save
	if err := json.Unmarshal(raw, &save); err != nil {
		t.Fatal(err)
	}
	axis, err := Simulate(save, realCatalog(t), 0)
	if err != nil || len(axis.Warnings) != 0 {
		t.Fatalf("warnings %v, error %v", axis.Warnings, err)
	}
	keys := make([]string, 0, len(axis.Actions))
	for _, row := range axis.Actions {
		keys = append(keys, row.Key)
	}
	want := []string{"@av0-1", "memory-1", "memory-1-meme", "ally-1", "enemy-1", "memory-2", "memory-2-q", "enemy-2", "ally-2", "memory-meme-1", "enemy-3", "memory-3"}
	if !slices.Equal(keys, want) {
		t.Fatalf("keys %v, want %v", keys, want)
	}
	if row := axis.Actions[2]; row.AV != 70 || row.Speed != 130 || !row.MemeAdvance || row.MemospriteOwner != "memory" {
		t.Fatalf("first Meme action: %+v", row)
	}
	if row := axis.Actions[9]; row.AV != 221.9231 || row.ActionNo != 1 || row.MemeAdvance {
		t.Fatalf("natural action after resummon: %+v", row)
	}
}

func TestStarEnvoyIgnoresPearlExtraTurn(t *testing.T) {
	c := func(id, name string, speed float64) Character { return ScheduledCharacter(id, name, "角色", speed) }
	save := Save{Characters: []Character{c("wolf", "银狼LV.999", 100), c("yao", "爻光", 100), c("pearl", "真珠", 100), c("star", "星神★阿哈", 100)},
		Skills:              map[string]string{"star-1": "E", "star-2": "A"},
		DefaultSkillTargets: map[string]string{"star": "wolf"},
		SkillTargets:        map[string]string{"star-1-interrupt-0": "wolf"},
		Interrupts:          map[string][]Interrupt{"star-1": {{Actor: "pearl", Timing: "after"}}},
	}
	axis, err := Simulate(save, realCatalog(t), 100)
	if err != nil {
		t.Fatal(err)
	}
	gotExtra, gotWolf := false, false
	for _, row := range axis.Actions {
		if row.PearlExtra {
			gotExtra = true
			if *row.StarWill != 1 {
				t.Fatalf("Pearl extra changed Will to %v", *row.StarWill)
			}
		}
		if row.Key == "wolf-1" {
			gotWolf = true
			if row.AV != 70 || *row.StarWill != 2 {
				t.Fatalf("natural envoy turn at %v has Will %v", row.AV, *row.StarWill)
			}
		}
	}
	if !gotExtra || !gotWolf {
		t.Fatalf("missing extra or natural turn: %+v", axis.Actions)
	}
}
