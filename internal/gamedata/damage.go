package gamedata

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
)

type DamageMetadata struct {
	Version    string `json:"version"`
	Characters map[string]struct {
		UltimateCost int `json:"ultimateCost"`
		Stats        map[string]struct {
			AttackBase  float64 `json:"attack_base"`
			AttackAdd   float64 `json:"attack_add"`
			DefenseBase float64 `json:"defence_base"`
			DefenseAdd  float64 `json:"defence_add"`
			HPBase      float64 `json:"hp_base"`
			HPAdd       float64 `json:"hp_add"`
			Speed       float64 `json:"speed_base"`
			CritRate    float64 `json:"critical_chance"`
			CritDamage  float64 `json:"critical_damage"`
		} `json:"stats"`
		Ranks map[string]struct {
			Parameters []float64 `json:"param_list"`
		} `json:"ranks"`
		Skills map[string]struct {
			Levels     map[string][]float64 `json:"levels"`
			EnergyGain float64              `json:"energyGain"`
		} `json:"skills"`
		Traces map[string]struct {
			Parameters []float64 `json:"parameters"`
			Bonuses    []struct {
				Property string  `json:"property_type"`
				Value    float64 `json:"value"`
			} `json:"bonuses"`
		} `json:"traces"`
		Memosprite struct {
			HPBase    json.RawMessage `json:"hpBase"`
			HPSkill   json.RawMessage `json:"hpSkill"`
			HPInherit json.RawMessage `json:"hpInherit"`
			Skills    map[string]struct {
				Levels     map[string][]float64 `json:"levels"`
				EnergyGain float64              `json:"energyGain"`
			} `json:"skills"`
		} `json:"memosprite"`
	} `json:"characters"`
	Lightcones map[string]struct {
		Stats       []ConeStats `json:"stats"`
		Refinements struct {
			Level map[string]struct {
				Parameters []float64 `json:"param_list"`
			} `json:"level"`
		} `json:"refinements"`
	} `json:"lightcones"`
}

func (d *DamageMetadata) MemospriteSkillEnergy(character, id string) float64 {
	return d.Characters[character].Memosprite.Skills[id].EnergyGain
}

func (d *DamageMetadata) MemospriteHP(character string, ownerHP float64) float64 {
	owner := d.Characters[character]
	sprite := owner.Memosprite
	var id string
	if json.Unmarshal(sprite.HPSkill, &id) != nil {
		id = string(sprite.HPSkill)
	}
	params := owner.Skills[id].Levels["10"]
	if len(params) == 0 {
		params = sprite.Skills[id].Levels["10"]
	}
	if len(params) == 0 && len(id) >= 4 {
		params = d.Characters[id[:4]].Skills[id].Levels["10"]
	}
	value := func(raw json.RawMessage, allowLiteral bool) float64 {
		var text string
		if json.Unmarshal(raw, &text) == nil && len(text) > 1 && text[0] == '#' {
			if n, err := strconv.Atoi(text[1:]); err == nil && n >= 1 && n <= len(params) {
				return params[n-1]
			}
		}
		if allowLiteral {
			var number float64
			if json.Unmarshal(raw, &number) == nil {
				return number
			}
			number, _ = strconv.ParseFloat(text, 64)
			return number
		}
		return 0
	}
	return value(sprite.HPBase, true) + ownerHP*value(sprite.HPInherit, false)
}

type ConeStats struct {
	Promotion   int     `json:"promotion"`
	AttackBase  float64 `json:"base_attack"`
	AttackAdd   float64 `json:"base_attack_add"`
	DefenseBase float64 `json:"base_defence"`
	DefenseAdd  float64 `json:"base_defence_add"`
	HPBase      float64 `json:"base_hp"`
	HPAdd       float64 `json:"base_hp_add"`
}

func (d *DamageMetadata) Cone(id, refinement, count int) ([]float64, error) {
	p := d.Lightcones[strconv.Itoa(id)].Refinements.Level[strconv.Itoa(refinement)].Parameters
	if len(p) < count {
		return nil, fmt.Errorf("light cone %d refinement %d requires %d parameters", id, refinement, count)
	}
	return p, nil
}

func (d *DamageMetadata) MemospriteSkill(character, id string, level, count int) ([]float64, error) {
	parameters := d.Characters[character].Memosprite.Skills[id].Levels[strconv.Itoa(level)]
	if len(parameters) < count {
		return nil, fmt.Errorf("memosprite skill %s level %d requires %d parameters", id, level, count)
	}
	return parameters, nil
}

func (d *DamageMetadata) Trace(character, suffix string, count int) ([]float64, error) {
	id := character + suffix
	values := d.Characters[baseCharacter(character)].Traces[id].Parameters
	if len(values) < count {
		return nil, fmt.Errorf("trace %s requires %d parameters", id, count)
	}
	return values, nil
}

func (d *DamageMetadata) Rank(character string, rank, count int) ([]float64, error) {
	values := d.Characters[character].Ranks[strconv.Itoa(rank)].Parameters
	if len(values) < count {
		return nil, fmt.Errorf("character %s rank %d requires %d parameters", character, rank, count)
	}
	return values, nil
}

func ReadDamageMetadata(reader io.Reader) (*DamageMetadata, error) {
	var data DamageMetadata
	if err := json.NewDecoder(reader).Decode(&data); err != nil {
		return nil, fmt.Errorf("decode damage metadata: %w", err)
	}
	if data.Version == "" || len(data.Characters) == 0 {
		return nil, fmt.Errorf("damage metadata requires a version and characters")
	}
	return &data, nil
}

func (d *DamageMetadata) Skill(character, suffix string, level, count int) ([]float64, error) {
	skill := character + suffix
	parameters := d.Characters[baseCharacter(character)].Skills[skill].Levels[strconv.Itoa(level)]
	if len(parameters) < count {
		return nil, fmt.Errorf("skill %s level %d requires %d parameters", skill, level, count)
	}
	return parameters, nil
}

func (d *DamageMetadata) SkillEnergy(character, suffix string) float64 {
	return d.Characters[baseCharacter(character)].Skills[character+suffix].EnergyGain
}

func baseCharacter(character string) string {
	switch character {
	case "11217":
		return "1217"
	case "11306":
		return "1306"
	default:
		return character
	}
}
