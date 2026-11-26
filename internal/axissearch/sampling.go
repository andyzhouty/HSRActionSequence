// Package axissearch evaluates policies against reproducible battle samples.
package axissearch

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
)

type Options struct {
	Seed          uint32 `json:"seed,omitempty"`
	SearchSamples int    `json:"searchSamples,omitempty"`
	ReportSamples int    `json:"reportSamples,omitempty"`
	Objective     string `json:"objective,omitempty"`
}

type Report struct {
	P50        float64 `json:"p50"`
	P90        float64 `json:"p90"`
	Samples    int     `json:"samples"`
	Objective  string  `json:"objective"`
	SampleSeed uint32  `json:"sampleSeed"`
}

type sample struct {
	damage float64
	seed   uint32
}

// Sampler reuses storage across candidates. Construct a separate sampler for
// each search, or one per worker if candidate evaluation is parallelized.
type Sampler struct {
	ctx                      context.Context
	searchSeeds, reportSeeds []uint32
	values                   []sample
	objective                string
}

func New(options Options) (*Sampler, error) {
	return NewContext(context.Background(), options)
}

func NewContext(ctx context.Context, options Options) (*Sampler, error) {
	if options.SearchSamples == 0 {
		options.SearchSamples = 128
	}
	if options.ReportSamples == 0 {
		options.ReportSamples = 2048
	}
	if options.Objective == "" {
		options.Objective = "p90"
	}
	if options.SearchSamples < 20 || options.SearchSamples > 2048 || options.ReportSamples < options.SearchSamples || options.ReportSamples > 32768 {
		return nil, fmt.Errorf("require 20–2048 search samples and searchSamples–32768 report samples")
	}
	if options.Objective != "p90" && options.Objective != "p50" {
		return nil, fmt.Errorf("objective must be p50 or p90")
	}
	seeds := make([]uint32, options.SearchSamples+options.ReportSamples)
	for i := range seeds {
		seeds[i] = mix32(options.Seed + uint32(i))
	}
	return &Sampler{ctx: ctx, searchSeeds: seeds[:options.SearchSamples], reportSeeds: seeds[options.SearchSamples:],
		values: make([]sample, options.ReportSamples), objective: options.Objective}, nil
}

// mix32 is a permutation of uint32 (the xor-shifts and odd multipliers are
// reversible). Therefore candidate comparison and reporting never share a seed.
func mix32(x uint32) uint32 {
	x = (x ^ (x >> 16)) * 0x7feb352d
	x = (x ^ (x >> 15)) * 0x846ca68b
	return x ^ (x >> 16)
}

func (s *Sampler) evaluate(seeds []uint32, simulate func(uint32) float64) ([]sample, error) {
	values := s.values[:len(seeds)]
	for i, seed := range seeds {
		if err := s.ctx.Err(); err != nil {
			return nil, err
		}
		damage := simulate(seed)
		if math.IsNaN(damage) || math.IsInf(damage, 0) || damage < 0 {
			return nil, fmt.Errorf("invalid damage for sample seed %d", seed)
		}
		values[i] = sample{damage, seed}
	}
	slices.SortFunc(values, func(a, b sample) int {
		if order := cmp.Compare(a.damage, b.damage); order != 0 {
			return order
		}
		return cmp.Compare(a.seed, b.seed)
	})
	return values, nil
}

// nearestRank selects an observed sample rather than interpolating damage,
// so the reported percentile always has a replayable seed.
func nearestRank(values []sample, percentile int) sample {
	return values[(len(values)*percentile+99)/100-1]
}

func (s *Sampler) Score(simulate func(uint32) float64) (float64, error) {
	values, err := s.evaluate(s.searchSeeds, simulate)
	if err != nil {
		return 0, err
	}
	if s.objective == "p50" {
		return nearestRank(values, 50).damage, nil
	}
	return nearestRank(values, 90).damage, nil
}

// Report uses held-out seeds. The playback always represents the reported P90.
func (s *Sampler) Report(simulate func(uint32) float64) (Report, error) {
	values, err := s.evaluate(s.reportSeeds, simulate)
	if err != nil {
		return Report{}, err
	}
	p90 := nearestRank(values, 90)
	return Report{P50: nearestRank(values, 50).damage, P90: p90.damage,
		Samples: len(values), Objective: s.objective, SampleSeed: p90.seed}, nil
}
