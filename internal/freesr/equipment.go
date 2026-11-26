package freesr

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"hsractionsequence/internal/gamedata"
)

// Equipment holds exact pre-combat stat bonuses, before applying cone and set effects.
type Equipment struct {
	Rank, Cone, Superimpose int
	Technique               bool
	Energy                  *float64
	SkillLevels             [4]int
	Stats                   map[string]float64
	Sets                    map[string]int
}

func ReadEquipment(input, affixes io.Reader, data *gamedata.DamageMetadata, ids []string) (map[string]Equipment, error) {
	return readSelected(input, affixes, ids, func(cid string, a avatar, file export, rules affixTables) (Equipment, error) {
		var eq Equipment
		meta, ok := data.Characters[cid]
		if !ok || first(a.Data.Level, a.Level) != 80 || first(a.Data.Promotion, a.Promotion) != 6 || first(a.Enhanced, a.Data.Enhanced) != 0 {
			return eq, fmt.Errorf("requires a supported level 80 promotion 6 avatar without enhancement")
		}
		rank := a.Data.Rank
		if rank == nil {
			rank = a.Rank
		}
		if rank != nil {
			eq.Rank = int(*rank)
		}
		if eq.Rank < 0 || eq.Rank > 6 {
			return eq, fmt.Errorf("invalid eidolon %d", eq.Rank)
		}
		eq.Technique = len(a.Techniques) > 0
		if a.Energy != nil {
			energy := float64(*a.Energy)
			if energy < 0 {
				return eq, fmt.Errorf("negative initial energy")
			}
			eq.Energy = &energy
		}
		skills := a.Data.Skills
		if skills == nil {
			skills = a.Skills
		}
		for i, cap := range []int{6, 10, 10, 10} {
			id := fmt.Sprintf("%s%03d", cid, i+1)
			level, err := skillLevel(skills[id])
			if err != nil || level < 1 || level > cap {
				return eq, fmt.Errorf("skill %s requires a base level from 1 to %d", id, cap)
			}
			eq.SkillLevels[i] = level
		}
		eq.Stats = make(map[string]float64)
		for _, id := range slices.Sorted(maps.Keys(meta.Traces)) {
			trace := meta.Traces[id]
			level, err := skillLevel(skills[id])
			if err != nil {
				return eq, fmt.Errorf("trace %s: %w", id, err)
			}
			if len(trace.Parameters) > 0 && strings.HasPrefix(id, cid+"10") && level <= 0 {
				return eq, fmt.Errorf("trace %s must be unlocked", id)
			}
			if level > 0 {
				for _, bonus := range trace.Bonuses {
					eq.Stats[bonus.Property] += bonus.Value
				}
			}
		}
		lc, err := equippedCone(a.ID, file.Cones)
		if err != nil {
			return eq, err
		}
		eq.Cone, eq.Superimpose = int(lc.ID), int(lc.Rank)
		eq.Sets, err = readRelics(a.ID, file.Relics, rules, eq.Stats, true)
		return eq, err
	})
}
