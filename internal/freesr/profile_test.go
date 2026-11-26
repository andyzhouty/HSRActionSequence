package freesr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"hsractionsequence/internal/gamedata"
)

func TestImportEquippedProfiles(t *testing.T) {
	data, err := os.Open("../../src/data/damageMetadata.json")
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	metadata, err := gamedata.ReadDamageMetadata(data)
	if err != nil {
		t.Fatal(err)
	}
	affixes, err := os.ReadFile("../../src/data/damageRelicAffixes.json")
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("testdata/collab.json")
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{"1514", "1515", "1217", "8007"}
	read := func(input []byte) (map[string]Profile, error) {
		return ReadProfiles(bytes.NewReader(input), bytes.NewReader(affixes), metadata, ids)
	}
	profiles, err := read(fixture)
	if err != nil {
		t.Fatal(err)
	}
	near := func(label string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 1e-9 {
			t.Errorf("%s: expected %.9f, got %.9f", label, want, got)
		}
	}
	mem := profiles["8007"]
	near("Mem speed", mem.Speed, 103*1.12+25.032+13*2.3)
	near("Mem crit damage", mem.CritDamage, 0.5+0.373+0.648+22*0.05832)
	near("Mem energy regen", mem.EnergyRegen, 0.05+0.031104+15*0.010886)
	ellen := profiles["1514"]
	near("Ellen crit rate", ellen.CritRate, 0.05+0.187+0.324+16*0.02916)
	near("Ellen crit damage", ellen.CritDamage, 0.5+2*0.16+19*0.05832)
	if !profiles["1217"].Enhanced || profiles["1217"].Rank != 1 || mem.Rank != 6 || mem.Energy != nil || !ellen.Technique {
		t.Fatal("incorrect avatar rank, enhancement, technique, or missing energy handling")
	}

	// Alternative export shape with direct skills, string IDs, and explicit zero energy.
	var raw map[string]any
	if err := json.Unmarshal(fixture, &raw); err != nil {
		t.Fatal(err)
	}
	avatars := raw["avatars"].(map[string]any)
	list := make([]any, 0, len(ids))
	for _, id := range ids {
		a := avatars[id].(map[string]any)
		a["avatar_id"] = id
		a["sp_value"] = "0"
		inner := a["data"].(map[string]any)
		a["rank"], a["skills"] = inner["rank"], inner["skills"]
		delete(a, "data")
		list = append(list, a)
	}
	raw["avatars"] = list
	converted, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	alternate, err := read(append([]byte{0xef, 0xbb, 0xbf}, converted...))
	if err != nil {
		t.Fatal(err)
	}
	if zero := alternate["8007"].Energy; zero == nil || *zero != 0 {
		t.Fatal("explicit starting energy zero was lost")
	}
	near("alternate export crit damage", alternate["8007"].CritDamage, mem.CritDamage)

	raw["avatars"] = list[:3]
	missing, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := read(missing); err == nil || !strings.Contains(err.Error(), "missing avatar 8007") {
		t.Fatalf("missing avatar: %v", err)
	}
	raw["avatars"] = list
	for _, value := range raw["lightcones"].([]any) {
		item := value.(map[string]any)
		if item["equip_avatar"] == float64(1514) {
			item["item_id"] = 23067
		}
	}
	unsupported, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := read(unsupported); err == nil || !strings.Contains(err.Error(), "unsupported light cone 23067") {
		t.Fatalf("unsupported cone: %v", err)
	}
}
