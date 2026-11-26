package memory

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"hsractionsequence/internal/gamedata"
)

type Candidate struct {
	ID     string `json:"id"`
	Config Config `json:"config"`
}

type SearchResult struct {
	Result
	BestCandidate string   `json:"bestCandidate"`
	Evaluated     int      `json:"evaluated"`
	Rejected      []string `json:"rejected,omitempty"`
}

type environment struct {
	limit                              float64
	enemies, attackerLevel, enemyLevel int
}

func compareEnvironment(config Config) environment {
	value := environment{limit: 300, enemies: max(config.EnemyCount, 1), attackerLevel: config.AttackerLevel, enemyLevel: config.EnemyLevel}
	if config.Limit != nil {
		value.limit = *config.Limit
	}
	if value.attackerLevel == 0 {
		value.attackerLevel = 80
	}
	if value.enemyLevel == 0 {
		value.enemyLevel = 95
	}
	return value
}

func teamKey(config Config) []string {
	ids := make([]string, 0, len(config.Members))
	for _, member := range config.Members {
		ids = append(ids, member.CID)
	}
	slices.Sort(ids)
	return ids
}

func Search(ctx context.Context, data *gamedata.DamageMetadata, candidates []Candidate) (SearchResult, error) {
	if len(candidates) < 1 || len(candidates) > 512 {
		return SearchResult{}, fmt.Errorf("memory search requires 1–512 candidates")
	}
	baseline := compareEnvironment(candidates[0].Config)
	lineup := teamKey(candidates[0].Config)
	seen := make(map[string]bool, len(candidates))
	result := SearchResult{Evaluated: len(candidates)}
	best, bestTotal := -1, -1.0
	for i, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return SearchResult{}, err
		}
		if candidate.ID == "" || seen[candidate.ID] {
			return SearchResult{}, fmt.Errorf("memory search requires unique nonempty candidate IDs")
		}
		seen[candidate.ID] = true
		if candidate.Config.AllowExpected || compareEnvironment(candidate.Config) != baseline || !slices.Equal(teamKey(candidate.Config), lineup) {
			return SearchResult{}, fmt.Errorf("candidate %q must use the same lineup and combat environment with deterministic damage", candidate.ID)
		}
		current, err := run(ctx, data, candidate.Config, false)
		if errors.Is(err, ErrUncertainDamage) {
			result.Rejected = append(result.Rejected, candidate.ID)
			continue
		}
		if err != nil {
			return SearchResult{}, fmt.Errorf("candidate %q: %w", candidate.ID, err)
		}
		if best < 0 || current.Total > bestTotal {
			best, bestTotal = i, current.Total
		}
	}
	if best < 0 {
		return SearchResult{}, fmt.Errorf("no memory candidate met the deterministic damage requirement")
	}
	winner := candidates[best]
	result.BestCandidate = winner.ID
	trace, err := Run(ctx, data, winner.Config)
	if err != nil {
		return SearchResult{}, err
	}
	if trace.Total != bestTotal {
		return SearchResult{}, fmt.Errorf("memory winner replay differs from its score")
	}
	result.Result = trace
	return result, nil
}
