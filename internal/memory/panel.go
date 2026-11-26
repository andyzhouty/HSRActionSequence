package memory

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"

	"hsractionsequence/internal/gamedata"
)

type Build struct {
	Relics    []Relic      `json:"relics"`
	Substats  []Substat    `json:"substats,omitempty"`
	RollValue string       `json:"rollValue,omitempty"`
	Options   PanelOptions `json:"options,omitempty"`
}

type Relic struct {
	Slot  string     `json:"slot"`
	SetID string     `json:"setId"`
	Main  *RelicMain `json:"main,omitempty"`
}

type RelicMain struct {
	Property string `json:"property"`
	Level    *int   `json:"level,omitempty"`
}

type Substat struct {
	Property string `json:"property"`
	Count    int    `json:"count"`
}

type PanelOptions struct {
	MemospriteOnField bool `json:"memospriteOnField,omitempty"`
	ValkyrieFervor    bool `json:"valkyrieFervor,omitempty"`
	SaviorAfterAttack bool `json:"saviorAfterAttack,omitempty"`
	ExtraBonuses      []struct {
		Property string  `json:"property"`
		Value    float64 `json:"value"`
	} `json:"extraBonuses,omitempty"`
}

type affix struct {
	Property string  `json:"property"`
	Base     float64 `json:"base"`
	Step     float64 `json:"step"`
}

type Affixes struct {
	Main map[string]map[string]affix `json:"main"`
	Sub  map[string]map[string]affix `json:"sub"`
}

func ReadAffixes(r io.Reader) (*Affixes, error) {
	var table Affixes
	if err := json.NewDecoder(r).Decode(&table); err != nil {
		return nil, fmt.Errorf("read memory affixes: %w", err)
	}
	return &table, nil
}

var memoryElements = map[string]string{"1407": "Quantum", "1409": "Wind", "1413": "Ice", "1415": "Ice", "1512": "Wind", "8007": "Ice", "8008": "Ice"}
var relicSlots = map[string]string{"head": "51", "hands": "52", "body": "53", "feet": "54", "sphere": "55", "rope": "56"}
var supportedSets = map[string]bool{"110": true, "121": true, "124": true, "319": true, "125": true, "320": true, "127": true, "317": true, "308": true, "312": true, "323": true}

// ResolveBuilds turns the optional relic descriptions into simulation panels.
// Keep the input immutable so candidates and independent winner replays agree.
func ResolveBuilds(data *gamedata.DamageMetadata, affixes *Affixes, cfg Config) (Config, error) {
	cfg.Members = slices.Clone(cfg.Members)
	for i := range cfg.Members {
		member := &cfg.Members[i]
		if member.Build == nil {
			continue
		}
		if member.Panel != (Panel{}) {
			return Config{}, fmt.Errorf("memory member %s needs either panel or build", member.CID)
		}
		panel, err := buildPanel(data, affixes, *member)
		if err != nil {
			return Config{}, fmt.Errorf("memory build %s: %w", member.CID, err)
		}
		member.Panel = panel
		if member.Speed == 0 {
			member.Speed = panel.Speed
		}
		member.Build = nil
	}
	return cfg, nil
}

func buildPanel(data *gamedata.DamageMetadata, affixes *Affixes, member Member) (Panel, error) {
	character := data.Characters[member.CID]
	if affixes == nil {
		return Panel{}, fmt.Errorf("memory builds require relic affixes")
	}
	build := member.Build
	if len(build.Relics) != 6 {
		return Panel{}, fmt.Errorf("requires six relics")
	}
	stats := make(map[string]float64)
	for _, id := range slices.Sorted(maps.Keys(character.Traces)) {
		for _, bonus := range character.Traces[id].Bonuses {
			stats[bonus.Property] += bonus.Value
		}
	}
	sets := make(map[string]int)
	seen := make(map[string]bool)
	for _, relic := range build.Relics {
		table := affixes.Main[relicSlots[relic.Slot]]
		if len(table) == 0 || seen[relic.Slot] || !supportedSets[relic.SetID] {
			return Panel{}, fmt.Errorf("invalid slot %s or unsupported set %s", relic.Slot, relic.SetID)
		}
		seen[relic.Slot] = true
		sets[relic.SetID]++
		level := 15
		if relic.Main != nil && relic.Main.Level != nil {
			level = *relic.Main.Level
		}
		if level < 0 || level > 15 {
			return Panel{}, fmt.Errorf("invalid %s relic level %d", relic.Slot, level)
		}
		found := false
		for _, affix := range table {
			if (relic.Main == nil && len(table) == 1) || (relic.Main != nil && relic.Main.Property == affix.Property) {
				stats[affix.Property] += affix.Base + affix.Step*float64(level)
				found = true
				break
			}
		}
		if !found {
			return Panel{}, fmt.Errorf("invalid main stat for %s", relic.Slot)
		}
	}
	grade := 1.0
	switch build.RollValue {
	case "", "average":
	case "min":
		grade = 0
	case "max":
		grade = 2
	default:
		return Panel{}, fmt.Errorf("unsupported rollValue %q", build.RollValue)
	}
	for _, roll := range build.Substats {
		if roll.Count < 0 || roll.Count > 100 {
			return Panel{}, fmt.Errorf("invalid roll count for %s", roll.Property)
		}
		found := false
		for _, affix := range affixes.Sub["5"] {
			if roll.Property == affix.Property {
				stats[affix.Property] += float64(roll.Count) * (affix.Base + affix.Step*grade)
				found = true
				break
			}
		}
		if !found {
			return Panel{}, fmt.Errorf("unsupported substat %s", roll.Property)
		}
	}
	return panelFromStats(data, member, stats, sets, build.Options)
}

func panelFromStats(data *gamedata.DamageMetadata, member Member, stats map[string]float64, sets map[string]int, options PanelOptions) (Panel, error) {
	base, ok := data.Characters[member.CID].Stats["6"]
	element := memoryElements[member.CID]
	if !ok || element == "" {
		return Panel{}, fmt.Errorf("no level 80 stats for %s", member.CID)
	}
	for _, id := range slices.Sorted(maps.Keys(sets)) {
		if !supportedSets[id] {
			return Panel{}, fmt.Errorf("unsupported relic set %s", id)
		}
	}
	for _, perk := range []struct {
		set, stat string
		value     float64
	}{{"110", "WindAddedRatio", .10}, {"121", "SpeedAddedRatio", .06}, {"124", "QuantumAddedRatio", .10}, {"319", "HPAddedRatio", .12}, {"125", "SpeedAddedRatio", .06}, {"320", "SpeedAddedRatio", .06}, {"127", "CriticalChanceBase", .08}, {"317", "SPRatioBase", .05}, {"308", "SPRatioBase", .05}, {"312", "SPRatioBase", .05}, {"323", "CriticalChanceBase", .08}} {
		if sets[perk.set] >= 2 {
			stats[perk.stat] += perk.value
		}
	}
	if sets["124"] >= 4 {
		stats["SpeedAddedRatio"] -= .08
	}
	var cone gamedata.ConeStats
	if lc := member.Lightcone; lc.ID != 0 {
		var found bool
		for _, row := range data.Lightcones[fmt.Sprint(lc.ID)].Stats {
			if row.Promotion == 6 {
				cone, found = row, true
				break
			}
		}
		if !found || lc.Superimpose < 0 || lc.Superimpose > 5 {
			return Panel{}, fmt.Errorf("invalid level 80 light cone %d / S%d", lc.ID, lc.Superimpose)
		}
		var property string
		switch lc.ID {
		case 23040, 23049, 23063:
			property = "HPAddedRatio"
		case 23042, 23052:
			property = "SpeedAddedRatio"
		}
		if property != "" {
			params, err := data.Cone(lc.ID, max(1, lc.Superimpose), 1)
			if err != nil {
				return Panel{}, err
			}
			stats[property] += params[0]
		}
	}
	for _, bonus := range options.ExtraBonuses {
		if !finite(bonus.Value) || bonus.Property == "" {
			return Panel{}, fmt.Errorf("invalid extra bonus")
		}
		stats[bonus.Property] += bonus.Value
	}
	baseHP := base.HPBase + base.HPAdd*79 + cone.HPBase + cone.HPAdd*79
	baseATK := base.AttackBase + base.AttackAdd*79 + cone.AttackBase + cone.AttackAdd*79
	baseDEF := base.DefenseBase + base.DefenseAdd*79 + cone.DefenseBase + cone.DefenseAdd*79
	baseSpeed := base.Speed + stats["BaseSpeedDelta"]
	speedOf := func() float64 { return baseSpeed*(1+stats["SpeedAddedRatio"]) + stats["SpeedDelta"] }
	hpOf := func() float64 { return baseHP*(1+stats["HPAddedRatio"]) + stats["HPDelta"] }
	if sets["124"] >= 4 {
		if speed := speedOf(); speed < 95 {
			stats["CriticalChanceBase"] += .32
		} else if speed < 110 {
			stats["CriticalChanceBase"] += .20
		}
	}
	if sets["125"] >= 4 && options.ValkyrieFervor {
		stats["SpeedAddedRatio"] += .06
		stats["CriticalDamageBase"] += .15
	}
	if sets["323"] >= 4 && options.MemospriteOnField {
		stats["SpeedAddedRatio"] += .08
	}
	if sets["320"] >= 4 {
		if speed := speedOf(); speed >= 180 {
			stats["HealRatioBase"] += .20
		} else if speed >= 135 {
			stats["HealRatioBase"] += .12
		}
	}
	if sets["319"] >= 4 && hpOf() >= 5000 {
		stats["CriticalDamageBase"] += .28
	}
	if sets["127"] >= 4 && options.SaviorAfterAttack && options.MemospriteOnField {
		stats["HPAddedRatio"] += .24
		stats["DamageAddedRatio"] += .15
	}
	hp := hpOf()
	return Panel{HP: hp, BaseHP: baseHP, ATK: baseATK*(1+stats["AttackAddedRatio"]) + stats["AttackDelta"],
		DEF: baseDEF*(1+stats["DefenceAddedRatio"]) + stats["DefenceDelta"], Speed: speedOf(),
		CritRate: base.CritRate + stats["CriticalChanceBase"], CritDamage: base.CritDamage + stats["CriticalDamageBase"],
		EnergyRegen: 1 + stats["SPRatioBase"], DamageBonus: stats[element+"AddedRatio"] + stats["DamageAddedRatio"],
		HealingBonus: stats["HealRatioBase"], MemospriteHP: data.MemospriteHP(member.CID, hp)}, nil
}
