package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"hsractionsequence/internal/axissearch"
	"hsractionsequence/internal/elation"
	"hsractionsequence/internal/freesr"
	"hsractionsequence/internal/gamedata"
)

type elationRequest struct {
	Team   string           `json:"team"`
	Config elation.Scenario `json:"config"`
	Replay *struct {
		Policy elation.Policy `json:"policy"`
		Seed   uint32         `json:"seed"`
	} `json:"replay,omitempty"`
	Search *struct {
		axissearch.Options
		Policies []elation.Policy `json:"policies,omitempty"`
	} `json:"search,omitempty"`
}

func (s *Service) runElation(ctx context.Context, raw json.RawMessage, freeSR io.Reader, out io.Writer) error {
	var req elationRequest
	if err := decodeStrict(raw, &req); err != nil {
		return err
	}
	if (req.Replay == nil) == (req.Search == nil) {
		return fmt.Errorf("provide exactly one of replay or search for %s", req.Team)
	}
	data, err := s.metadata()
	if err != nil {
		return err
	}
	if freeSR != nil {
		if len(req.Config.Profiles) > 0 {
			return fmt.Errorf("supply config.profiles or -freesr")
		}
		ids, _ := elation.Lineup(req.Team)
		req.Config.Profiles, err = s.importElationProfiles(freeSR, data, ids)
		if err != nil {
			return err
		}
		if req.Config.AhaBaseSpeedRule == "" {
			req.Config.AhaBaseSpeedRule = "starInParty"
		}
	}
	t, err := elation.NewNamedTeam(data, req.Team, req.Config)
	if err != nil {
		return err
	}
	result := struct {
		Version   string         `json:"version"`
		Team      string         `json:"team"`
		Policy    elation.Policy `json:"policy"`
		Evaluated int            `json:"evaluated,omitempty"`
		Seed      *uint32        `json:"seed,omitempty"`
		elation.Result
	}{Version: data.Version, Team: req.Team}
	if req.Replay != nil {
		result.Policy, result.Seed = req.Replay.Policy, &req.Replay.Seed
		result.Result, err = t.Replay(result.Policy, *result.Seed)
	} else {
		result.Policy, result.Result, result.Evaluated, err = t.SearchContext(ctx, req.Search.Policies, req.Search.Options)
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}

func (s *Service) importElationProfiles(input io.Reader, data *gamedata.DamageMetadata, ids []string) ([]elation.Profile, error) {
	affixes, err := s.affixes()
	if err != nil {
		return nil, err
	}
	panels, err := freesr.ReadProfiles(input, affixes, data, ids)
	if err != nil {
		return nil, err
	}
	profiles := make([]elation.Profile, 0, len(ids))
	for _, cid := range ids {
		p := panels[cid]
		sets := make(map[int]int, len(p.Sets))
		for set, n := range p.Sets {
			id, err := strconv.Atoi(set)
			if err != nil {
				return nil, err
			}
			sets[id] = n
		}
		profiles = append(profiles, elation.Profile{CID: cid, Eidolon: p.Rank, BaseSpeed: p.BaseSpeed, Speed: p.Speed, Attack: p.Attack, Defense: p.Defense,
			CritRate: p.CritRate, CritDamage: p.CritDamage, Elation: p.Elation, EffectRes: p.EffectRes, DamageBonus: p.DamageBonus, EnergyRegen: p.EnergyRegen,
			InitialEnergy: p.Energy, LightCone: p.Cone, Refinement: p.Superimpose, Technique: p.Technique, Sets: sets})
	}
	return profiles, nil
}
