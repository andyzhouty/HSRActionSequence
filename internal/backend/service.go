// Package backend exposes the native scheduler and team simulators to clients.
package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"hsractionsequence/internal/collab"
	"hsractionsequence/internal/elation"
	"hsractionsequence/internal/gamedata"
	"hsractionsequence/internal/memory"
	"hsractionsequence/internal/phainon"
)

const team = "ellen-astra-core"

type candidate struct {
	ID      string          `json:"id"`
	Actions []collab.Action `json:"actions"`
}

type request struct {
	Team       string           `json:"team"`
	Config     collab.Config    `json:"config"`
	Actions    []collab.Action  `json:"actions,omitempty"`
	Candidates []candidate      `json:"candidates,omitempty"`
	Search     *collab.Schedule `json:"search,omitempty"`
	Builds     []collabBuild    `json:"builds,omitempty"`
}

type response struct {
	Version        string         `json:"version"`
	Team           string         `json:"team"`
	BestCandidate  string         `json:"bestCandidate,omitempty"`
	Evaluated      int            `json:"evaluated,omitempty"`
	Policy         *collab.Policy `json:"policy,omitempty"`
	RejectedBuilds []string       `json:"rejectedBuilds,omitempty"`
	collab.Result
}

// Simulate reads one team request and writes its result. An optional FreeSR
// export is consumed from the provided reader; callers manage its lifetime.
func (s *Service) Simulate(in, freeSR io.Reader, out io.Writer) error {
	return s.SimulateContext(context.Background(), in, freeSR, out)
}

func (s *Service) SimulateContext(ctx context.Context, in, freeSR io.Reader, out io.Writer) error {
	decoder := json.NewDecoder(in)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return fmt.Errorf("decode request: %w", err)
	}
	if decoder.Decode(new(json.RawMessage)) != io.EOF {
		return fmt.Errorf("expected exactly one JSON request")
	}
	var header struct {
		Team string `json:"team"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return fmt.Errorf("decode team: %w", err)
	}
	if _, ok := elation.Lineup(header.Team); ok {
		return s.runElation(ctx, raw, freeSR, out)
	}
	if header.Team == phainon.TeamName || header.Team == phainon.CerydraTeamName {
		return s.runPhainon(ctx, raw, freeSR, out)
	}
	if header.Team == memory.TeamName {
		var request struct {
			Team       string             `json:"team"`
			Config     *memory.Config     `json:"config,omitempty"`
			Candidates []memory.Candidate `json:"candidates,omitempty"`
		}
		if err := decodeStrict(raw, &request); err != nil {
			return err
		}
		data, err := s.metadata()
		if err != nil {
			return err
		}
		if (request.Config == nil) == (len(request.Candidates) == 0) {
			return fmt.Errorf("provide exactly one of config or candidates for %s", memory.TeamName)
		}
		if freeSR != nil && request.Config == nil {
			return fmt.Errorf("memory FreeSR import requires a single config")
		}
		if freeSR != nil {
			affixes, err := s.affixes()
			if err != nil {
				return err
			}
			imported, err := memory.ImportFreeSR(data, freeSR, affixes, *request.Config)
			if err != nil {
				return err
			}
			request.Config = &imported
		}
		resolve := func(cfg memory.Config) (memory.Config, error) {
			for _, member := range cfg.Members {
				if member.Build != nil {
					affixes, err := s.memoryAffixes()
					if err != nil {
						return memory.Config{}, err
					}
					return memory.ResolveBuilds(data, affixes, cfg)
				}
			}
			return cfg, nil
		}
		if request.Config == nil {
			if len(request.Candidates) > 512 {
				return fmt.Errorf("memory search accepts at most 512 candidates")
			}
			for i := range request.Candidates {
				if err := ctx.Err(); err != nil {
					return err
				}
				candidate := &request.Candidates[i]
				candidate.Config, err = resolve(candidate.Config)
				if err != nil {
					return fmt.Errorf("candidate %q: %w", candidate.ID, err)
				}
			}
			result, err := memory.Search(ctx, data, request.Candidates)
			if err != nil {
				return err
			}
			return json.NewEncoder(out).Encode(result)
		}
		config, err := resolve(*request.Config)
		if err != nil {
			return err
		}
		result, err := memory.Run(ctx, data, config)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(result)
	}
	if header.Team != team {
		return fmt.Errorf("unknown team %q; see the README for preset names", header.Team)
	}
	var req request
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
	if len(req.Builds) > 0 {
		modes++
	}
	if modes != 1 {
		return fmt.Errorf("provide exactly one of actions, candidates, search or builds")
	}
	data, err := s.metadata()
	if err != nil {
		return err
	}
	if len(req.Builds) > 0 {
		if freeSR != nil {
			return fmt.Errorf("builds requires explicit panels for each build")
		}
		result, err := searchCollabBuilds(ctx, data, req.Builds)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(result)
	}
	if freeSR != nil {
		if req.Search == nil {
			return fmt.Errorf("-freesr requires a search request")
		}
		if err := s.importFreeSR(&req, freeSR, data); err != nil {
			return err
		}
	}
	engine, err := collab.New(data, req.Config)
	if err != nil {
		return err
	}
	collabData, err := collab.Metadata(data)
	if err != nil {
		return err
	}
	result := response{Version: collabData.Version, Team: team}
	if req.Search != nil {
		policy, simulation, evaluated, err := engine.SearchContext(ctx, *req.Search)
		if err != nil {
			return err
		}
		result.Policy, result.Result, result.Evaluated = &policy, simulation, evaluated
		return json.NewEncoder(out).Encode(result)
	}
	bestActions := req.Actions
	bestScore := -1.0
	seen := make(map[string]bool, len(req.Candidates))
	for _, candidate := range req.Candidates {
		if err := ctx.Err(); err != nil {
			return err
		}
		if candidate.ID == "" || seen[candidate.ID] || len(candidate.Actions) == 0 {
			return fmt.Errorf("each candidate requires a unique ID and at least one action")
		}
		seen[candidate.ID] = true
		score, err := engine.Replay(candidate.Actions, false)
		if err != nil {
			return fmt.Errorf("candidate %q: %w", candidate.ID, err)
		}
		if score.Total > bestScore {
			bestScore, bestActions, result.BestCandidate = score.Total, candidate.Actions, candidate.ID
		}
	}
	result.Evaluated = len(req.Candidates)
	result.Result, err = engine.Replay(bestActions, true)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}

func decodeStrict(raw json.RawMessage, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode request: %w", err)
	}
	if decoder.Decode(new(json.RawMessage)) != io.EOF {
		return fmt.Errorf("expected exactly one JSON request")
	}
	return nil
}

func readMetadata(path string) (*gamedata.DamageMetadata, error) {
	file, err := openData(path, "damageMetadata.json")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return gamedata.ReadDamageMetadata(file)
}
