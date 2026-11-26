package combat

// Factors uses decimal ratios. Use DefaultFactors for a level 80 attacker
// against a level 95 target with broken toughness.
type Factors struct {
	AttackerLevel, EnemyLevel                           int
	DamageBonus, Vulnerability, Weaken, DamageReduction float64
	Resistance, ResistancePenetration                   float64
	DefenseReduction, DefenseIgnore                     float64
	CritRate, CritDamage, IndependentMultiplier         float64
	ToughnessBroken                                     bool
}

func DefaultFactors() Factors {
	return Factors{AttackerLevel: 80, EnemyLevel: 95, IndependentMultiplier: 1, ToughnessBroken: true}
}

func clamp(value, lower, upper float64) float64 {
	return max(lower, min(upper, value))
}

// ExpectedMultiplier is the expected damage per unit of base damage. Callers
// can precompute it for hits sharing the same factors.
func (f Factors) ExpectedMultiplier() float64 {
	attacker := float64(f.AttackerLevel) + 20
	defense := attacker / (attacker + (float64(f.EnemyLevel)+20)*(1-clamp(f.DefenseReduction+f.DefenseIgnore, 0, 1)))
	toughness := 0.9
	if f.ToughnessBroken {
		toughness = 1
	}
	return f.IndependentMultiplier * max(0, 1+f.DamageBonus) * max(0, 1+f.Vulnerability) *
		(1 - clamp(f.Weaken, 0, 1)) * clamp(1-f.DamageReduction, 0.01, 1) *
		(1 - clamp(f.Resistance-f.ResistancePenetration, -1, 0.9)) * defense * toughness *
		(1 + clamp(f.CritRate, 0, 1)*f.CritDamage)
}

// ElationExpected uses the verified level 80 base and its separate multiplier areas.
func ElationExpected(multiplier, elation, jokes, merrymaking float64, factors Factors) float64 {
	factors.AttackerLevel = 80
	factors.ToughnessBroken = true
	factors.DamageBonus = 0
	return 7535.107 * (1 + elation) * multiplier * (1 + merrymaking) *
		(1 + 5*jokes/(jokes+240)) * factors.ExpectedMultiplier()
}
