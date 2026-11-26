package memory

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"hsractionsequence/internal/freesr"
	"hsractionsequence/internal/gamedata"
)

type importedCombat struct {
	Skills    [4]int
	Energy    *float64
	Technique bool
}

func importedSkill(member Member, index, fallback int) int {
	if member.imported == nil || member.imported.Skills[index] == 0 {
		return fallback
	}
	level := member.imported.Skills[index]
	if index == 1 && member.Eidolon >= 3 || index == 2 && member.Eidolon >= 5 {
		level += 2
	}
	return min(15, level)
}

// ImportFreeSR applies exact exported relic values, cone data, eidolons and
// opening resources to a memory-team configuration.
func ImportFreeSR(data *gamedata.DamageMetadata, input, affixes io.Reader, cfg Config) (Config, error) {
	if len(cfg.Members) < 1 || len(cfg.Members) > 4 {
		return Config{}, fmt.Errorf("memory FreeSR requires 1–4 members")
	}
	ids := make([]string, 0, len(cfg.Members))
	for _, member := range cfg.Members {
		if memoryElements[member.CID] == "" {
			return Config{}, fmt.Errorf("memory role %s has no FreeSR importer", member.CID)
		}
		ids = append(ids, member.CID)
	}
	table, err := ReadAffixes(affixes)
	if err != nil {
		return Config{}, err
	}
	rawAffixes, err := json.Marshal(table)
	if err != nil {
		return Config{}, err
	}
	equipment, err := freesr.ReadEquipment(input, bytes.NewReader(rawAffixes), data, ids)
	if err != nil {
		return Config{}, err
	}
	result := cfg
	result.Members = make([]Member, len(cfg.Members))
	copy(result.Members, cfg.Members)
	for i := range result.Members {
		member := &result.Members[i]
		eq := equipment[member.CID]
		options := PanelOptions{MemospriteOnField: member.MemospriteOnField}
		panel, err := panelFromStats(data, *member, eq.Stats, eq.Sets, options)
		if err != nil {
			return Config{}, fmt.Errorf("memory avatar %s: %w", member.CID, err)
		}
		member.Eidolon = eq.Rank
		member.Lightcone = Lightcone{ID: eq.Cone, Superimpose: eq.Superimpose - 1}
		member.Panel = panel
		member.Speed = panel.Speed
		member.Build = nil
		energy := eq.Energy
		if energy == nil && member.CID != cyreneID && member.CID != castoriceID {
			initial := float64(data.Characters[member.CID].UltimateCost) / 2
			energy = &initial
		}
		member.imported = &importedCombat{Skills: eq.SkillLevels, Energy: energy, Technique: eq.Technique}
		switch member.CID {
		case "8007", "8008":
			member.Trailblazer = cloneTrailblazer(member.Trailblazer, eq.SkillLevels, energy, eq.Technique)
		case castoriceID:
			member.Castorice = cloneCastorice(member.Castorice, eq.SkillLevels, eq.Technique)
		case hyacineID:
			member.Hyacine = cloneHyacine(member.Hyacine, eq.SkillLevels[0], eq.Technique)
		case evernightID:
			member.Evernight = cloneEvernight(member.Evernight, eq.SkillLevels[0], eq.Technique)
		case cyreneID:
			member.Cyrene = cloneCyrene(member.Cyrene, eq.SkillLevels, eq.Technique)
		case robinID:
			member.Robin = cloneRobin(member.Robin, eq.SkillLevels, eq.Technique)
		}
	}
	return result, nil
}

func cloneTrailblazer(old *TrailblazerStrategy, levels [4]int, energy *float64, technique bool) *TrailblazerStrategy {
	var value TrailblazerStrategy
	if old != nil {
		value = *old
	}
	value.BasicLevel, value.SkillLevel, value.UltimateLevel = levels[0], levels[1], levels[2]
	value.InitialEnergy, value.Technique = energy, boolPointer(technique)
	return &value
}

func cloneCastorice(old *CastoriceStrategy, levels [4]int, technique bool) *CastoriceStrategy {
	var value CastoriceStrategy
	if old != nil {
		value = *old
	}
	value.BasicLevel, value.SkillLevel = levels[0], levels[1]
	value.Technique = boolPointer(technique)
	return &value
}

func cloneHyacine(old *HyacineStrategy, basic int, technique bool) *HyacineStrategy {
	var value HyacineStrategy
	if old != nil {
		value = *old
	}
	value.BasicLevel, value.TechniqueAtStart = basic, boolPointer(technique)
	return &value
}

func cloneEvernight(old *EvernightStrategy, basic int, technique bool) *EvernightStrategy {
	var value EvernightStrategy
	if old != nil {
		value = *old
	}
	value.BasicLevel = basic
	_ = technique // Evernight's state has no consumable opener.
	return &value
}

func cloneCyrene(old *CyreneStrategy, levels [4]int, technique bool) *CyreneStrategy {
	var value CyreneStrategy
	if old != nil {
		value = *old
	}
	value.BasicLevel, value.SkillLevel = levels[0], levels[1]
	value.Technique = boolPointer(technique)
	return &value
}

func cloneRobin(old *RobinStrategy, levels [4]int, technique bool) *RobinStrategy {
	var value RobinStrategy
	if old != nil {
		value = *old
	}
	value.BasicLevel, value.SkillLevel = levels[0], levels[1]
	value.Technique = boolPointer(technique)
	return &value
}

func boolPointer(value bool) *bool { return &value }
