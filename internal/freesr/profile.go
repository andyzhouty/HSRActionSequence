package freesr

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"hsractionsequence/internal/gamedata"
)

type affix struct {
	Property string  `json:"property"`
	Base     float64 `json:"base"`
	Step     float64 `json:"step"`
}

type affixTables struct {
	Main map[string]map[string]affix `json:"main"`
	Sub  map[string]map[string]affix `json:"sub"`
}

type Profile struct {
	Attack, HP, BaseAttack, Speed, BaseSpeed, CritRate, CritDamage, DamageBonus, EnergyRegen float64
	Defense, Elation, EffectRes                                                              float64
	BreakEffect                                                                              float64
	SkillLevels                                                                              [4]int
	Energy                                                                                   *float64
	Rank, Cone, Superimpose                                                                  int
	Enhanced, Technique                                                                      bool
	Sets                                                                                     map[string]int
}

var phainonRanks = map[string]int{"1408": 2, "1101": 4, "1306": 0, "1412": 6, "1309": 1}

func phainonCharacter(cid string) bool {
	_, ok := phainonRanks[cid]
	return ok
}

func elationCharacter(cid string) bool {
	switch cid {
	case "1506", "1501", "1502", "1503", "1511":
		return true
	}
	return false
}

// ReadProfiles converts selected characters to pre-combat panels. Only the
// supported equipment contributes static stats; combat effects are applied by the team simulator.
func ReadProfiles(input, affixes io.Reader, metadata *gamedata.DamageMetadata, ids []string) (map[string]Profile, error) {
	return readSelected(input, affixes, ids, func(cid string, member avatar, file export, rules affixTables) (Profile, error) {
		return buildProfile(cid, member, file, rules, metadata)
	})
}

func readSelected[T any](input, affixes io.Reader, ids []string, convert func(string, avatar, export, affixTables) (T, error)) (map[string]T, error) {
	var file export
	if err := decode(input, &file); err != nil {
		return nil, fmt.Errorf("decode FreeSR export: %w", err)
	}
	avatars, err := readAvatars(file.Avatars)
	if err != nil {
		return nil, err
	}
	var rules affixTables
	if err := decode(affixes, &rules); err != nil {
		return nil, fmt.Errorf("decode relic affix tables: %w", err)
	}
	profiles := make(map[string]T, len(ids))
	for _, cid := range ids {
		id, err := strconv.Atoi(cid)
		if err != nil {
			return nil, fmt.Errorf("invalid character ID %q", cid)
		}
		var member *avatar
		for i := range avatars {
			if int(avatars[i].ID) != id {
				continue
			}
			if member != nil {
				return nil, fmt.Errorf("duplicate FreeSR avatar %s", cid)
			}
			member = &avatars[i]
		}
		if member == nil {
			return nil, fmt.Errorf("FreeSR export is missing avatar %s", cid)
		}
		p, err := convert(cid, *member, file, rules)
		if err != nil {
			return nil, fmt.Errorf("FreeSR avatar %s: %w", cid, err)
		}
		profiles[cid] = p
	}
	return profiles, nil
}

func buildProfile(cid string, a avatar, file export, rules affixTables, data *gamedata.DamageMetadata) (Profile, error) {
	var p Profile
	if first(a.Data.Level, a.Level) != 80 || first(a.Data.Promotion, a.Promotion) != 6 {
		return p, fmt.Errorf("this team requires level 80 and promotion 6")
	}
	meta, ok := data.Characters[cid]
	base, hasStats := meta.Stats["6"]
	if !ok || !hasStats {
		return p, fmt.Errorf("missing level 80 base stats")
	}
	p.Technique = len(a.Techniques) > 0
	if a.Energy != nil {
		energy := float64(*a.Energy)
		if energy < 0 || energy > float64(meta.UltimateCost) {
			return p, fmt.Errorf("initial energy outside character cap")
		}
		p.Energy = &energy
	}
	if a.Capacity != nil && float64(*a.Capacity) != float64(meta.UltimateCost) {
		return p, fmt.Errorf("energy cap differs from damage metadata")
	}
	rank := a.Data.Rank
	if rank == nil {
		rank = a.Rank
	}
	if rank != nil {
		p.Rank = int(*rank)
	}
	ranks := map[string]int{"1514": 6, "1515": 6, "1217": 1, "8007": 6}
	minRank, maxRank := 0, ranks[cid]
	if rank, ok := phainonRanks[cid]; ok {
		maxRank = rank
	}
	if elationCharacter(cid) {
		maxRank = 6
		if cid == "1506" {
			minRank = 2
		}
	}
	if p.Rank < minRank || p.Rank > maxRank {
		return p, fmt.Errorf("rank %d is unsupported for this team", p.Rank)
	}
	enhancement := first(a.Enhanced, a.Data.Enhanced)
	if enhancement != 0 && (enhancement != 1 || cid != "1217" && cid != "1306") {
		return p, fmt.Errorf("unsupported enhanced variant %d", enhancement)
	}
	p.Enhanced = enhancement > 0

	skills := a.Data.Skills
	if skills == nil {
		skills = a.Skills
	}
	prefix := cid
	if p.Enhanced {
		prefix = "1" + cid
	}
	for i, want := range []int{6, 10, 10, 10} {
		suffix := fmt.Sprintf("%03d", i+1)
		raw := skills[prefix+suffix]
		if len(raw) == 0 && p.Enhanced {
			raw = skills[cid+suffix]
		}
		level, err := skillLevel(raw)
		if phainonCharacter(cid) && err == nil && level > 0 && level <= want {
			p.SkillLevels[i] = level
		} else if err != nil || level != want {
			return p, fmt.Errorf("skill %s%s must be level %d before eidolons", prefix, suffix, want)
		} else {
			p.SkillLevels[i] = want
		}
	}
	totals := make(map[string]float64)
	for _, id := range slices.Sorted(maps.Keys(meta.Traces)) {
		trace := meta.Traces[id]
		if !strings.HasPrefix(id, prefix) {
			continue
		}
		level, err := skillLevel(skills[id])
		if err != nil {
			return p, fmt.Errorf("trace %s: %w", id, err)
		}
		// The live engine applies the major traces, so imports must have them unlocked.
		if len(trace.Parameters) > 0 && strings.HasPrefix(id, prefix+"10") && level <= 0 {
			return p, fmt.Errorf("trace %s must be unlocked", id)
		}
		if level > 0 {
			for _, bonus := range trace.Bonuses {
				totals[bonus.Property] += bonus.Value
			}
		}
	}
	if p.Enhanced && cid == "1217" {
		level, err := skillLevel(skills[cid+"103"])
		if err != nil {
			return p, err
		}
		if level == 0 && skills[cid+"103"] != nil {
			return p, fmt.Errorf("Huohuo energy trace must be unlocked")
		}
	}
	coneStats, err := readCone(a.ID, cid, file.Cones, data, &p, totals)
	if err != nil {
		return p, err
	}
	p.Sets, err = readRelics(a.ID, file.Relics, rules, totals, elationCharacter(cid) || phainonCharacter(cid))
	if err != nil {
		return p, err
	}
	setBonuses := staticSets
	if elationCharacter(cid) || phainonCharacter(cid) {
		setBonuses = elationSets
	}
	if err := setBonuses(p.Sets, totals); err != nil {
		return p, err
	}

	element := map[string]string{"1514": "Ice", "1515": "Quantum", "1217": "Wind", "8007": "Ice", "1506": "Imaginary", "1501": "Fire", "1502": "Physical", "1503": "Ice", "1511": "Quantum", "1408": "Physical", "1101": "Wind", "1306": "Quantum", "1412": "Wind", "1309": "Physical"}[cid]
	p.BaseAttack = base.AttackBase + 79*base.AttackAdd + coneStats.AttackBase + 79*coneStats.AttackAdd
	p.Attack = p.BaseAttack*(1+totals["AttackAddedRatio"]) + totals["AttackDelta"]
	p.HP = (base.HPBase+79*base.HPAdd+coneStats.HPBase+79*coneStats.HPAdd)*(1+totals["HPAddedRatio"]) + totals["HPDelta"]
	p.BaseSpeed = base.Speed + totals["BaseSpeedDelta"]
	p.Speed = p.BaseSpeed*(1+totals["SpeedAddedRatio"]) + totals["SpeedDelta"]
	p.Defense = (base.DefenseBase+79*base.DefenseAdd+coneStats.DefenseBase+79*coneStats.DefenseAdd)*(1+totals["DefenceAddedRatio"]) + totals["DefenceDelta"]
	p.Elation, p.EffectRes = totals["ElationDamageAddedRatioBase"], totals["StatusResistanceBase"]
	p.CritRate, p.CritDamage = base.CritRate+totals["CriticalChanceBase"], base.CritDamage+totals["CriticalDamageBase"]
	p.DamageBonus, p.EnergyRegen = totals[element+"AddedRatio"], totals["SPRatioBase"]
	p.BreakEffect = totals["BreakDamageAddedRatioBase"]
	return p, nil
}

func readCone(id integer, cid string, cones []cone, data *gamedata.DamageMetadata, p *Profile, totals map[string]float64) (gamedata.ConeStats, error) {
	equipped, err := equippedCone(id, cones)
	if err != nil {
		return gamedata.ConeStats{}, err
	}
	p.Cone, p.Superimpose = int(equipped.ID), int(equipped.Rank)
	allowed := map[string]int{"1514": 24000, "1515": 21018, "1217": 21007, "8007": 24005}
	if elationCharacter(cid) {
		if err := applyElationCone(cid, p.Cone, p.Superimpose, data, totals); err != nil {
			return gamedata.ConeStats{}, err
		}
	} else if phainonCharacter(cid) {
		if err := applyPhainonCone(p.Cone, p.Superimpose, data, totals); err != nil {
			return gamedata.ConeStats{}, err
		}
	} else if (cid == "1514" && p.Cone == 23066) || (cid == "1515" && p.Cone == 23067) {
		count := 5
		if p.Cone == 23067 {
			count = 4
		}
		params, err := data.Cone(p.Cone, p.Superimpose, count)
		if err != nil {
			return gamedata.ConeStats{}, err
		}
		if p.Cone == 23066 {
			totals["CriticalDamageBase"] += params[0]
			totals["SPRatioBase"] += params[4]
		} else {
			totals["AttackAddedRatio"] += params[0]
		}
	} else if p.Cone != allowed[cid] {
		return gamedata.ConeStats{}, fmt.Errorf("unsupported light cone %d for %s", p.Cone, cid)
	}
	if p.Cone == 24005 {
		totals["SpeedAddedRatio"] += 0.06 + float64(p.Superimpose-1)*0.015
	}
	for _, stats := range data.Lightcones[strconv.Itoa(p.Cone)].Stats {
		if stats.Promotion == 6 {
			return stats, nil
		}
	}
	// Same level-80 white stats as the established collab panel fixtures.
	if p.Cone == 24000 || p.Cone == 24005 {
		return gamedata.ConeStats{Promotion: 6, HPBase: 489.6, HPAdd: 7.2, AttackBase: 244.8, AttackAdd: 3.6}, nil
	}
	return gamedata.ConeStats{}, fmt.Errorf("missing light cone %d base stats", p.Cone)
}

func equippedCone(id integer, cones []cone) (*cone, error) {
	var equipped *cone
	for i := range cones {
		if cones[i].Wearer != id {
			continue
		}
		if equipped != nil {
			return nil, fmt.Errorf("multiple equipped light cones")
		}
		equipped = &cones[i]
	}
	if equipped == nil || equipped.Level != 80 || equipped.Promotion != 6 || equipped.Rank < 1 || equipped.Rank > 5 {
		return nil, fmt.Errorf("requires one equipped level 80 promotion 6 light cone with rank 1–5")
	}
	return equipped, nil
}

func readRelics(id integer, list []relic, rules affixTables, totals map[string]float64, allowVirtualRolls bool) (map[string]int, error) {
	sets := make(map[string]int)
	var seen [7]bool
	count := 0
	for _, r := range list {
		if first(r.Wearer, r.WearerCamel) != int(id) {
			continue
		}
		item := first(r.Item, r.RelicID, r.ID)
		rarity, slot := item/10000-1, first(r.Slot, integer(item%10))
		if rarity < 2 || rarity > 5 || slot < 1 || slot > 6 || seen[slot] {
			return nil, fmt.Errorf("invalid or duplicate relic slot %d", slot)
		}
		seen[slot] = true
		count++
		set := first(r.Set, r.RelicSet, integer(item/10%1000))
		sets[strconv.Itoa(set)]++
		main, ok := rules.Main[strconv.Itoa(rarity*10+slot)][strconv.Itoa(first(r.MainID, r.Main.ID))]
		if !ok || r.Level == nil || *r.Level < 0 || int(*r.Level) > 3*rarity {
			return nil, fmt.Errorf("invalid main affix or level in slot %d", slot)
		}
		totals[main.Property] += main.Base + main.Step*float64(*r.Level)
		subs := r.Subs
		if subs == nil {
			subs = r.SubList
		}
		if subs == nil {
			return nil, fmt.Errorf("missing sub-affixes in slot %d", slot)
		}
		for _, sub := range subs {
			rule, ok := rules.Sub[strconv.Itoa(rarity)][strconv.Itoa(first(sub.ID, sub.Affix))]
			if !ok || sub.Count == nil || sub.Step == nil || *sub.Count < 0 || *sub.Step < 0 ||
				(!allowVirtualRolls && (*sub.Count < 1 || *sub.Count > 6 || int(*sub.Step) > 2*int(*sub.Count))) {
				return nil, fmt.Errorf("invalid sub-affix in slot %d", slot)
			}
			totals[rule.Property] += rule.Base*float64(*sub.Count) + rule.Step*float64(*sub.Step)
		}
	}
	if count != 6 {
		return nil, fmt.Errorf("requires six equipped relics, got %d", count)
	}
	return sets, nil
}

func staticSets(sets map[string]int, totals map[string]float64) error {
	for _, id := range slices.Sorted(maps.Keys(sets)) {
		count := sets[id]
		var property string
		var amount float64
		switch id {
		case "125":
			property, amount = "SpeedAddedRatio", 0.06
		case "127", "309":
			property, amount = "CriticalChanceBase", 0.08
		case "134", "318":
			property, amount = "CriticalDamageBase", 0.16
		case "308", "317":
			property, amount = "SPRatioBase", 0.05
		default:
			return fmt.Errorf("unsupported relic set %s", id)
		}
		if count >= 2 && property != "" {
			totals[property] += amount
		}
	}
	return nil
}
