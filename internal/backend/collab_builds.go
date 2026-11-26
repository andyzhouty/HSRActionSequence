package backend

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"hsractionsequence/internal/collab"
	"hsractionsequence/internal/gamedata"
)

type collabBuild struct {
	ID     string          `json:"id"`
	Config collab.Config   `json:"config"`
	Search collab.Schedule `json:"search"`
}

type buildEnvironment struct {
	enemyCount, enemyLevel                     int
	limit, enemySpeed, enemyEnergy, resistance float64
	intact, huohuo, memory                     bool
}

func (b collabBuild) environment() buildEnvironment {
	c, s := b.Config, b.Search
	level := s.EnemyLevel
	if level == 0 {
		level = 95
	}
	return buildEnvironment{max(1, c.EnemyCount), level, s.Limit, s.EnemySpeed, s.EnemyEnergy, s.EnemyResistance, s.ToughnessIntact, s.Huohuo != nil, s.Memory != nil}
}

func searchCollabBuilds(ctx context.Context, data *gamedata.DamageMetadata, builds []collabBuild) (response, error) {
	if len(builds) > 512 {
		return response{}, fmt.Errorf("at most 512 build candidates")
	}
	seen := make(map[string]bool, len(builds))
	environment := builds[0].environment()
	for _, b := range builds {
		if b.ID == "" || seen[b.ID] {
			return response{}, fmt.Errorf("requires a unique nonempty ID for each build")
		}
		seen[b.ID] = true
		if b.environment() != environment {
			return response{}, fmt.Errorf("build %q must use the same team, dummy, and AV limit", b.ID)
		}
		if b.Search.AllowExpected || b.Search.SampleCrits != nil {
			return response{}, fmt.Errorf("build %q must use deterministic search", b.ID)
		}
	}
	collabData, err := collab.Metadata(data)
	if err != nil {
		return response{}, err
	}
	result := response{Version: collabData.Version, Team: team}
	var rejected []string
	for _, b := range builds {
		engine, err := collab.New(data, b.Config)
		if err != nil {
			return response{}, fmt.Errorf("build %q: %w", b.ID, err)
		}
		p, r, n, err := engine.SearchContext(ctx, b.Search)
		result.Evaluated += n
		if err != nil {
			var noAxis *collab.NoDeterministicAxis
			if !errors.As(err, &noAxis) {
				return response{}, fmt.Errorf("build %q: %w", b.ID, err)
			}
			rejected = append(rejected, fmt.Sprintf("%s: %v", b.ID, noAxis))
			result.RejectedBuilds = append(result.RejectedBuilds, b.ID)
			continue
		}
		if result.Policy == nil || r.Total > result.Total {
			result.Policy, result.Result, result.BestCandidate = &p, r, b.ID
		}
	}
	if result.Policy == nil {
		return response{}, fmt.Errorf("no build met deterministic damage requirements: %s", strings.Join(rejected, "; "))
	}
	return result, nil
}
