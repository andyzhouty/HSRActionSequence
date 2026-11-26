package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"

	"hsractionsequence/internal/freesr"
	"hsractionsequence/internal/gamedata"
	"hsractionsequence/internal/phainon"
)

type phainonCandidate struct {
	ID      string           `json:"id"`
	Actions []phainon.Action `json:"actions"`
}

type phainonRequest struct {
	Team          string             `json:"team"`
	Config        phainon.Config     `json:"config"`
	Actions       []phainon.Action   `json:"actions,omitempty"`
	Candidates    []phainonCandidate `json:"candidates,omitempty"`
	Search        *phainon.Search    `json:"search,omitempty"`
	AllowExpected bool               `json:"allowExpectedDamage,omitempty"`
}

func (s *Service) runPhainon(ctx context.Context, raw json.RawMessage, freeSR io.Reader, out io.Writer) error {
	var req phainonRequest
	if err := decodeStrict(raw, &req); err != nil {
		return err
	}
	modes := 0
	if len(req.Actions) > 0 {
		modes++
	}
	if len(req.Candidates) > 0 {
		modes++
	}
	if req.Search != nil {
		modes++
	}
	if modes != 1 || len(req.Candidates) > 512 {
		return fmt.Errorf("provide one of actions, 1–512 candidates, or search for %s", req.Team)
	}
	data, err := s.metadata()
	if err != nil {
		return err
	}
	if freeSR != nil {
		profiles, err := s.readPhainonPanels(req.Team, freeSR, data)
		if err != nil {
			return err
		}
		req.Config.Phainon, req.Config.Bronya, req.Config.Support, req.Config.Robin = profiles[0], profiles[1], profiles[2], profiles[3]
	}
	t, err := phainon.New(data, req.Team, req.Config)
	if err != nil {
		return err
	}
	if req.Search != nil {
		catalog, err := s.catalog()
		if err != nil {
			return err
		}
		result, err := t.SearchContext(ctx, *req.Search, catalog, req.AllowExpected)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(struct {
			Team    string `json:"team"`
			Version string `json:"version"`
			phainon.SearchResult
		}{req.Team, data.Version, result})
	}
	response := struct {
		Team          string            `json:"team"`
		Version       string            `json:"version"`
		BestCandidate string            `json:"bestCandidate,omitempty"`
		Evaluated     int               `json:"evaluated,omitempty"`
		Rejected      map[string]string `json:"rejected,omitempty"`
		phainon.Result
	}{Team: req.Team, Version: data.Version, Evaluated: len(req.Candidates)}
	best := req.Actions
	bestScore := -1.0
	seen := make(map[string]bool, len(req.Candidates))
	for _, c := range req.Candidates {
		if err := ctx.Err(); err != nil {
			return err
		}
		if c.ID == "" || seen[c.ID] {
			return fmt.Errorf("each Phainon candidate needs a unique ID")
		}
		seen[c.ID] = true
		s, err := t.Replay(c.Actions, req.AllowExpected, false)
		if err != nil {
			var rejected *phainon.RejectedAxis
			if !errors.As(err, &rejected) {
				return fmt.Errorf("candidate %s: %w", c.ID, err)
			}
			if response.Rejected == nil {
				response.Rejected = make(map[string]string)
			}
			response.Rejected[c.ID] = rejected.Reason
			continue
		}
		if s.Total > bestScore {
			best, bestScore, response.BestCandidate = c.Actions, s.Total, c.ID
		}
	}
	if len(best) == 0 {
		for _, c := range req.Candidates {
			if reason, ok := response.Rejected[c.ID]; ok {
				return fmt.Errorf("no qualifying Phainon axis; %s: %s", c.ID, reason)
			}
		}
	}
	response.Result, err = t.Replay(best, req.AllowExpected, true)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(response)
}

func (s *Service) readPhainonPanels(team string, input io.Reader, data *gamedata.DamageMetadata) ([4]phainon.Panel, error) {
	var result [4]phainon.Panel
	affixes, err := s.affixes()
	if err != nil {
		return result, err
	}
	ids := []string{"1408", "1101", "1306", "1309"}
	if team == phainon.CerydraTeamName {
		ids[2] = "1412"
	}
	profiles, err := freesr.ReadProfiles(input, affixes, data, ids)
	if err != nil {
		return result, err
	}
	for i, id := range ids {
		p := profiles[id]
		levels := p.SkillLevels
		if id == "1101" && p.Rank >= 3 {
			levels[2] += 2
			levels[3] += 2
		}
		if id == "1412" {
			if p.Rank >= 3 {
				levels[1] += 2
			}
			if p.Rank >= 5 {
				levels[2] += 2
				levels[3] += 2
			}
		}
		sets := make(map[int]int, len(p.Sets))
		for key, count := range p.Sets {
			id, err := strconv.Atoi(key)
			if err != nil {
				return result, err
			}
			sets[id] = count
		}
		result[i] = phainon.Panel{Speed: p.Speed, Attack: p.Attack, BaseAttack: p.BaseAttack, CritRate: p.CritRate, CritDamage: p.CritDamage, DamageBonus: p.DamageBonus, Eidolon: p.Rank, Technique: p.Technique, Enhanced: p.Enhanced, LightCone: p.Cone, Refinement: p.Superimpose, Sets: sets, BreakEffect: p.BreakEffect, EnergyRegen: p.EnergyRegen, InitialEnergy: p.Energy, BasicLevel: levels[0], SkillLevel: levels[1], UltimateLevel: levels[2], TalentLevel: levels[3]}
	}
	return result, nil
}
