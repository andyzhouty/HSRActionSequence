package collab

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// Refinement expands the basic policy grid with local search. Seed policies
// are additional candidates and can carry over a previously validated axis.
type Refinement struct {
	Passes int      `json:"passes,omitempty"`
	Budget int      `json:"budget,omitempty"`
	Seeds  []Policy `json:"seeds,omitempty"`
}

func prepareRefinement(input *Refinement, active [4]bool) (*Refinement, error) {
	if input == nil {
		return nil, nil
	}
	r := *input
	if r.Passes == 0 {
		r.Passes = 3
	}
	if r.Budget == 0 {
		r.Budget = 8000
	}
	if r.Passes < 1 || r.Passes > 10 || r.Budget < 1 || r.Budget > 25000 || len(r.Seeds) > min(64, r.Budget) {
		return nil, fmt.Errorf("refine requires 1–10 passes, 1–25000 additional evaluations, and at most 64 seeds within that budget")
	}
	r.Seeds = slices.Clone(r.Seeds)
	for i := range r.Seeds {
		p := &r.Seeds[i]
		if p.EnhancedMinBite == 0 {
			p.EnhancedMinBite = 3
		}
		if err := validatePolicy(*p, active); err != nil {
			return nil, fmt.Errorf("refine seed %d: %w", i+1, err)
		}
	}
	return &r, nil
}

func (r *Refinement) search(ctx context.Context, initial Policy, initialScore, limit float64, active [4]bool, score func(Policy) float64) (Policy, int) {
	best, bestScore := initial, initialScore
	evaluated := 0
	scores := make(map[string]float64)
	scorePolicy := func(p Policy) (float64, bool) {
		if ctx.Err() != nil {
			return 0, false
		}
		// Policy fields are JSON-safe after validation. JSON sorts map keys,
		// so policies reached through different mutation orders share a key.
		key, err := json.Marshal(p)
		if err != nil {
			panic(err)
		}
		if value, ok := scores[string(key)]; ok {
			return value, true
		}
		if evaluated >= r.Budget {
			return 0, false
		}
		value := score(p)
		scores[string(key)] = value
		evaluated++
		if value > bestScore+1e-8 {
			best, bestScore = p, value
		}
		return value, true
	}
	initialKey, _ := json.Marshal(initial)
	scores[string(initialKey)] = initialScore
	type start struct {
		policy Policy
		score  float64
	}
	starts := []start{{initial, initialScore}}
	appendStart := func(p Policy) {
		if value, ok := scorePolicy(p); ok {
			starts = append(starts, start{p, value})
		}
	}
	for _, p := range r.Seeds {
		appendStart(p)
	}
	if active[2] && active[3] {
		for _, p := range memoryTeamStartingPolicies(limit) {
			appendStart(p)
		}
	}

	actors := make([]string, 0, 4)
	for i, cid := range liveIDs {
		if active[i] {
			actors = append(actors, cid)
		}
	}
	orders := ultimateOrders(actors)
	timings := []string{""}
	if active[3] {
		timings = []string{"afterUltimates", "beforeTrailblazerQ", "beforeAnyQ"}
	}

	sweep := func(from start) {
		local := from
		evaluate := func(p Policy) {
			if value, ok := scorePolicy(p); ok && value > local.score+1e-8 {
				local = start{p, value}
			}
		}
		anchor := local.policy
		for bite := 3; bite <= 6; bite++ {
			for hold := 0; hold <= 6; hold++ {
				p := anchor
				p.EnhancedMinBite, p.EllenUltimateMinBite = bite, hold
				evaluate(p)
			}
		}
		for _, cid := range actors[1:] {
			anchor = local.policy
			for _, pattern := range naturalPatterns {
				p := anchor
				p.NaturalPatterns = replaceKey(p.NaturalPatterns, cid, pattern)
				evaluate(p)
			}
		}
		anchor = local.policy
		for _, order := range orders {
			for _, timing := range timings {
				p := anchor
				p.UltimateOrder, p.MemSupportTiming = order, timing
				evaluate(p)
			}
		}
		for _, cid := range actors {
			for index := 0; index < 4 && evaluated < r.Budget; index++ {
				anchor = local.policy
				current := anchor.UltimateMinAV[cid]
				gate := 0.0
				if index < len(current) {
					gate = current[index]
				}
				for _, time := range gateTimes(limit, gate) {
					if time == gate {
						continue
					}
					updated := make([]float64, max(len(current), index+1))
					copy(updated, current)
					updated[index] = time
					for len(updated) > 0 && updated[len(updated)-1] == 0 {
						updated = updated[:len(updated)-1]
					}
					for _, timing := range timings {
						p := anchor
						p.UltimateMinAV = replaceKey(p.UltimateMinAV, cid, updated)
						p.MemSupportTiming = timing
						evaluate(p)
					}
				}
			}
		}
	}
	// One sweep per starting rotation explores coordinated holds even when
	// their starting score trails the default strategy. Polish the winner next.
	slices.SortStableFunc(starts, func(a, b start) int {
		if a.score > b.score {
			return -1
		}
		if a.score < b.score {
			return 1
		}
		return 0
	})
	for _, from := range starts[:min(6, len(starts))] {
		if evaluated >= r.Budget {
			break
		}
		sweep(from)
	}
	for pass := 1; pass < r.Passes && evaluated < r.Budget; pass++ {
		before := bestScore
		sweep(start{best, bestScore})
		if bestScore <= before+1e-8 {
			break
		}
	}
	return best, evaluated
}

// Start from the coordinated rotations used by the previous four-member
// search. Varying one hold or action pattern at a time can miss these starts.
// Timings in the legacy 300 AV policies scale to the requested window.
func memoryTeamStartingPolicies(limit float64) []Policy {
	policies := []Policy{
		{EnhancedMinBite: 3, EllenUltimateMinBite: 6,
			UltimateOrder:   []string{astra, ellen, huohuoID, memoryID},
			NaturalPatterns: map[string][]string{astra: {"E", "A", "A"}},
			UltimateMinAV:   map[string][]float64{ellen: {100, 250}, astra: {75, 200}, memoryID: {0, 120, 220}}},
		{EnhancedMinBite: 4, EllenUltimateMinBite: 3,
			UltimateOrder:   []string{astra, ellen, huohuoID, memoryID},
			NaturalPatterns: map[string][]string{astra: {"E", "A", "A"}, huohuoID: {"E", "A"}},
			UltimateMinAV:   map[string][]float64{ellen: {50, 175}, astra: {25, 150}, memoryID: {0, 100, 200}}},
		{EnhancedMinBite: 5, EllenUltimateMinBite: 6,
			UltimateOrder:   []string{memoryID, astra, ellen, huohuoID},
			NaturalPatterns: map[string][]string{astra: {"E", "A"}, huohuoID: {"E", "A", "A"}},
			UltimateMinAV:   map[string][]float64{ellen: {0, 175}, astra: {25, 125}, huohuoID: {75}, memoryID: {0, 80, 180}}},
		{EnhancedMinBite: 6, EllenUltimateMinBite: 3,
			UltimateOrder:   []string{astra, memoryID, ellen, huohuoID},
			NaturalPatterns: map[string][]string{astra: {"E", "A", "A", "A"}},
			UltimateMinAV:   map[string][]float64{ellen: {25, 225}, astra: {50, 225}, memoryID: {0, 100, 200}}},
	}
	for _, p := range policies {
		for _, times := range p.UltimateMinAV {
			for i := range times {
				times[i] *= limit / 300
			}
		}
	}
	return policies
}

// nil selects the maintenance policy in the base scheduler.
var naturalPatterns = [][]string{nil, {"A"}, {"E"}, {"E", "A"}, {"E", "A", "A"}, {"E", "A", "A", "A"}, {"E", "E", "A"}, {"E", "A", "E", "A", "A"}}

func replaceKey[T any](source map[string][]T, key string, value []T) map[string][]T {
	result := make(map[string][]T, len(source)+1)
	maps.Copy(result, source)
	if len(value) == 0 {
		delete(result, key)
	} else {
		result[key] = value
	}
	return result
}

func ultimateOrders(actors []string) [][]string {
	var orders [][]string
	var permute func(int)
	permute = func(index int) {
		if index == len(actors) {
			orders = append(orders, slices.Clone(actors))
			return
		}
		for i := index; i < len(actors); i++ {
			actors[index], actors[i] = actors[i], actors[index]
			permute(index + 1)
			actors[index], actors[i] = actors[i], actors[index]
		}
	}
	permute(0)
	return orders
}

func gateTimes(limit, current float64) []float64 {
	times := make([]float64, 0, 22)
	for i := 0; i <= 12; i++ {
		times = append(times, limit*float64(i)/12)
	}
	for _, delta := range []float64{-10, -5, -1, 1, 5, 10} {
		times = append(times, max(0, min(limit, current+delta)))
	}
	times = append(times, max(0, limit-5), max(0, limit-10), max(0, limit-15))
	slices.Sort(times)
	return slices.Compact(times)
}
