package combat

// RNG matches the seed stream of the TypeScript simulator. Each battle owns
// its stream, including when the winning sample is rerun for a trace.
type RNG struct{ state uint32 }

func NewRNG(seed uint32) RNG { return RNG{state: seed} }

func (r *RNG) Float64() float64 {
	r.state = r.state*1664525 + 1013904223
	return float64(r.state) * (1.0 / 4294967296)
}

func (r *RNG) Crit(rate, damage float64) float64 {
	if damage == 0 || rate <= 0 {
		return 1
	}
	if rate >= 1 || r.Float64() < rate {
		return 1 + damage
	}
	return 1
}
