package backend

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"hsractionsequence/internal/phainon"
	"hsractionsequence/internal/sequence"
)

type savedPhainonConfig struct {
	phainon.Config
	Attack             float64                  `json:"attack"`
	BaseAttack         float64                  `json:"baseAttack"`
	CritRate           float64                  `json:"critRate"`
	CritDamage         float64                  `json:"critDamage"`
	DamageBonus        float64                  `json:"damageBonus"`
	BasicLevel         int                      `json:"basicLevel"`
	SkillLevel         int                      `json:"skillLevel"`
	UltimateLevel      int                      `json:"ultimateLevel"`
	TalentLevel        int                      `json:"talentLevel"`
	BronyaCritDamage   float64                  `json:"bronyaCritDamage"`
	SparkleCritDamage  float64                  `json:"sparkleCritDamage"`
	RobinAttack        float64                  `json:"robinAttack"`
	RobinBaseAttack    float64                  `json:"robinBaseAttack"`
	CerydraAttack      float64                  `json:"cerydraAttack"`
	CerydraBaseAttack  float64                  `json:"cerydraBaseAttack"`
	CerydraCritRate    float64                  `json:"cerydraCritRate"`
	CerydraCritDamage  float64                  `json:"cerydraCritDamage"`
	CerydraDamageBonus float64                  `json:"cerydraDamageBonus"`
	Gear               map[string]phainon.Panel `json:"gear"`
	ActionOverrides    map[string]struct {
		TargetIndex   *int `json:"targetIndex"`
		Ruin          *int `json:"ruin"`
		CounterStacks *int `json:"counterStacks"`
	} `json:"actionOverrides"`
}

func (s *Service) AxisDamage(in io.Reader, out io.Writer, limit float64, allowExpected bool) error {
	raw, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	var save sequence.Save
	if err := json.Unmarshal(raw, &save); err != nil {
		return fmt.Errorf("decode manual axis: %w", err)
	}
	var envelope struct {
		Trial *savedPhainonConfig `json:"phainonDamageTrial"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("decode saved damage settings: %w", err)
	}
	if envelope.Trial == nil {
		return fmt.Errorf("saved axis needs phainonDamageTrial with combat panels")
	}
	catalog, err := s.catalog()
	if err != nil {
		return err
	}
	team, config, byID, err := envelope.Trial.panels(save, catalog)
	if err != nil {
		return err
	}
	// The old editor can display a lookahead beyond its selected fight window.
	config.Limit = save.BattleLimit()
	if limit != 0 {
		config.Limit = limit
	}
	axis, err := sequence.Simulate(save, catalog, config.Limit)
	if err != nil {
		return err
	}
	if len(axis.Warnings) != 0 {
		return fmt.Errorf("saved axis uses unsupported scheduling settings: %s", strings.Join(axis.Warnings, "；"))
	}
	actions := envelope.Trial.actions(save, axis.Actions, byID)
	data, err := s.metadata()
	if err != nil {
		return err
	}
	sim, err := phainon.New(data, team, config)
	if err != nil {
		return err
	}
	result, err := sim.Replay(actions, allowExpected, true)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(struct {
		Team    string `json:"team"`
		Version string `json:"version"`
		phainon.Result
	}{team, data.Version, result})
}

func (c *savedPhainonConfig) panels(save sequence.Save, catalog sequence.Catalog) (string, phainon.Config, map[string]string, error) {
	config := c.Config
	team := phainon.TeamName
	byID := make(map[string]string, len(save.Characters))
	count := make(map[string]int, 5)
	var meritTarget string
	for _, a := range save.Characters {
		if a.Kind == "敌人" {
			byID[a.ID] = "enemy"
			continue
		}
		if a.Kind != "角色" {
			continue
		}
		cid := catalog.CharacterID(a.Name)
		panel := c.Gear[a.ID]
		panel.Eidolon, panel.Refinement, panel.LightCone, panel.Technique = a.Eidolon, a.Refinement, a.Cone, a.Technique
		switch cid {
		case "1408":
			panel.Attack, panel.BaseAttack, panel.CritRate, panel.CritDamage, panel.DamageBonus = c.Attack, c.BaseAttack, c.CritRate, c.CritDamage, c.DamageBonus
			panel.BasicLevel, panel.SkillLevel, panel.UltimateLevel, panel.TalentLevel = c.BasicLevel, c.SkillLevel, c.UltimateLevel, c.TalentLevel
			config.Phainon = panel
		case "1101":
			panel.CritDamage = c.BronyaCritDamage
			config.Bronya = panel
		case "1306":
			panel.CritDamage = c.SparkleCritDamage
			config.Support = panel
		case "1412":
			team = phainon.CerydraTeamName
			panel.Attack, panel.BaseAttack, panel.CritRate, panel.CritDamage, panel.DamageBonus = c.CerydraAttack, c.CerydraBaseAttack, c.CerydraCritRate, c.CerydraCritDamage, c.CerydraDamageBonus
			config.Support = panel
			meritTarget = save.MeritTarget
			if meritTarget == "" {
				meritTarget = save.DefaultSkillTargets[a.ID]
			}
			if a.Technique && meritTarget == "" {
				return "", config, nil, fmt.Errorf("刻律德菈秘技需要开场军功目标")
			}
		case "1309":
			panel.Attack, panel.BaseAttack = c.RobinAttack, c.RobinBaseAttack
			config.Robin = panel
		default:
			return "", config, nil, fmt.Errorf("saved Phainon lineup does not support %q", a.Name)
		}
		byID[a.ID] = cid
		count[cid]++
	}
	if count["1408"] != 1 || count["1101"] != 1 || count["1309"] != 1 || count["1306"]+count["1412"] != 1 {
		return "", config, nil, fmt.Errorf("saved lineup needs 白厄、布洛妮娅、知更鸟 and 花火 or 刻律德菈")
	}
	config.MeritTarget = byID[meritTarget]
	if meritTarget != "" && config.MeritTarget == "" {
		return "", config, nil, fmt.Errorf("unknown opening merit target %q", meritTarget)
	}
	return team, config, byID, nil
}

func (c *savedPhainonConfig) actions(save sequence.Save, rows []sequence.Action, byID map[string]string) []phainon.Action {
	actions := make([]phainon.Action, 0, len(rows))
	for _, row := range rows {
		actor, ok := byID[row.CharacterID]
		if !ok {
			continue
		}
		a := phainon.Action{Key: row.Key, Actor: actor, AV: row.AV, Skill: row.Skill, Turn: row.ActionNo, Domain: row.Domain, Final: row.Final, DisableDamage: save.AttackDisabled[row.Key]}
		if row.Timing == "before" {
			parent := strings.TrimSuffix(row.Key, "-q")
			if pos := strings.LastIndex(row.Key, "-interrupt-"); pos >= 0 && parent == row.Key {
				parent = row.Key[:pos]
			}
			if parent != "@av0-1" {
				a.Before = parent
			}
		}
		target, ok := save.SkillTargets[row.Key]
		if !ok {
			target = save.DefaultSkillTargets[row.CharacterID]
		}
		if targetCID := byID[target]; targetCID != "enemy" {
			a.Target = targetCID
		}
		a.NoSkillTarget = a.Target == ""
		override := c.ActionOverrides[row.Key]
		a.TargetIndex, a.Ruin, a.CounterStacks = override.TargetIndex, override.Ruin, override.CounterStacks
		actions = append(actions, a)
	}
	return actions
}
