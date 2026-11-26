package elation

import (
	"math"

	"hsractionsequence/internal/combat"
)

type ResourceSnapshot struct {
	SP           int  `json:"sp"`
	SPCap        int  `json:"spCap"`
	Jokes        int  `json:"jokes"`
	Hidden       int  `json:"hidden"`
	HiddenCap    int  `json:"hiddenCap"`
	Mode         bool `json:"mode"`
	Basics       int  `json:"basics"`
	CycleScore   int  `json:"cycleScore"`
	Cycles       int  `json:"cycles"`
	EarnedExtras int  `json:"earnedExtras"`
	SparxiePity  int  `json:"sparxiePity"`
	SparxieBooms int  `json:"sparxieBooms"`
	Ascended     bool `json:"ascended"`
}

type Resources struct {
	rules *ResourceRules
	rng   combat.RNG
	state ResourceSnapshot

	totalJokes, pendingSpends int
	boxChance                 float64
	coneBasics                int
	coneReady                 bool
	sparxiePointsUsed         int
	sparxieConeBuff           bool

	// Enqueue extra turns on the scheduler's shared queue at the point where
	// they are earned. The scheduler decides when each turn may execute.
	onWolfExtras func(int)
	onJokes      func()
}

func (rules *ResourceRules) Start(seed uint32) Resources {
	pity := 0
	if rules.fireJackpotPerApplause[0] > 0 {
		pity = SparxieInitialPity
	}
	return Resources{rules: rules, rng: combat.NewRNG(seed), coneReady: true, boxChance: 1,
		state: ResourceSnapshot{SP: 3, SPCap: rules.spCap, HiddenCap: rules.hiddenCap, SparxiePity: pity}}
}

func (r *Resources) Snapshot() ResourceSnapshot { return r.state }

func (r *Resources) SetAscended(active bool) {
	r.state.Ascended = active
	if active {
		r.state.HiddenCap = r.rules.ascendedHiddenCap
	} else {
		r.state.HiddenCap = r.rules.hiddenCap
		r.Score(0)
	}
}

func (r *Resources) Score(amount float64) {
	s := &r.state
	before := s.Hidden
	s.Hidden = int(math.Floor(min(float64(s.HiddenCap), max(0, float64(before)+amount))))
	if !s.Mode {
		return
	}
	// Positive, clipped gains count towards additional basics. Lowering the
	// live cap, or otherwise removing score, preserves already earned progress.
	s.CycleScore += max(0, s.Hidden-before)
	n := s.CycleScore/r.rules.wolfExtraThreshold - s.EarnedExtras
	if n > 0 {
		s.Basics += n
		s.EarnedExtras += n
		if r.onWolfExtras != nil {
			r.onWolfExtras(n)
		}
	}
}

func (r *Resources) EarnJokes(amount float64) {
	before := r.state.Jokes
	r.state.Jokes = int(math.Floor(max(0, float64(before)+amount)))
	gained := r.state.Jokes - before
	r.totalJokes += gained
	r.Score(float64(gained))
	if r.onJokes != nil {
		r.onJokes()
	}
}

// SpendJokes removes shared laughter without changing earned hidden score.
func (r *Resources) SpendJokes(amount float64) int {
	before := r.state.Jokes
	r.state.Jokes = int(math.Floor(max(0, float64(before)-amount)))
	return before - r.state.Jokes
}

func (r *Resources) GainWolfApplause(amount float64) {
	if r.state.Ascended && amount > 0 {
		r.Score(amount * r.rules.wolfApplauseToScore)
	}
}

func (r *Resources) WolfElationResources(countedJokes float64) {
	if !r.state.Mode {
		r.Score(r.rules.wolfElationScore)
	}
	trace := r.rules.wolfTrace
	if countedJokes >= trace[0] {
		r.Score(trace[2])
	}
	if countedJokes >= trace[1] {
		r.Score(trace[3])
	}
}

func (r *Resources) CanStartWolfUltimate(minimum int) bool {
	return !r.state.Mode && r.state.Hidden >= max(r.rules.wolfCost, minimum)
}

// StartWolfUltimate settles the payment before initializing the cycle. The
// caller extends buff durations as part of the Q and drains earned extras at
// the action boundary, after the Q is logged.
func (r *Resources) StartWolfUltimate() bool {
	if !r.CanStartWolfUltimate(0) {
		return false
	}
	s := &r.state
	r.Score(-float64(r.rules.wolfCost))
	s.Mode = true
	s.Cycles++
	s.Basics = r.rules.wolfInitialBasics
	s.CycleScore = s.Hidden
	s.EarnedExtras = 0
	r.ResetWolfBoxChance()
	r.Score(float64(r.rules.wolfEntryScore))
	if r.coneReady && r.rules.wolfConeBasics > 0 {
		r.EarnJokes(float64(r.rules.wolfConeJokes))
		r.coneReady = false
		r.coneBasics = 0
	}
	return true
}

func (r *Resources) CompleteWolfBasic() (exitHidden int, exited bool) {
	if !r.finishWolfBasic() {
		return 0, false
	}
	return r.exitWolfMode(), true
}

func (r *Resources) finishWolfBasic() (shouldExit bool) {
	s := &r.state
	if !s.Mode || s.Basics <= 0 {
		return false
	}
	s.Basics--
	r.WolfBasicForCone()
	return s.Basics == 0
}

func (r *Resources) WolfBasicForCone() {
	if !r.coneReady {
		r.coneBasics++
		r.coneReady = r.coneBasics >= r.rules.wolfConeBasics
	}
}

func (r *Resources) exitWolfMode() int {
	s := &r.state
	exitHidden := s.Hidden
	s.Mode = false
	s.Hidden = int(math.Floor(float64(exitHidden) * r.rules.wolfRetention))
	return exitHidden
}

func (r *Resources) GainSP(amount int) {
	r.state.SP = min(r.state.SPCap, r.state.SP+amount)
}

func (r *Resources) SpendSP() bool {
	if r.state.SP <= 0 {
		return false
	}
	r.state.SP--
	r.pendingSpends++
	return true
}

func (r *Resources) ResetWolfBoxChance() { r.boxChance = 1 }

func (r *Resources) PendingSpends() int { return r.pendingSpends }

// NextSpendTrigger pops a single spend after the action finishes. A failed
// trigger preserves the current chance. Resolve each box before popping the
// next spend so the next box sees its rewards and any triggered effects.
func (r *Resources) NextSpendTrigger(wolfHasApplause bool) bool {
	if r.pendingSpends == 0 {
		return false
	}
	r.pendingSpends--
	if !r.state.Mode || !wolfHasApplause || r.rng.Float64() >= r.boxChance {
		return false
	}
	r.boxChance *= r.rules.wolfBoxDecay
	return true
}

// WolfBox captures probabilities before the box hit. Resolve it after damage
// (and any RNG used to calculate that damage), as in the live event order.
type WolfBox struct {
	Context       BoxContext
	Probabilities BoxProbabilities
	ForcedBeans   bool
}

func (r *Resources) PrepareWolfBox(forceBeans bool) WolfBox {
	s := r.state
	ctx := BoxContext{SP: s.SP, SPCap: s.SPCap, Hidden: s.Hidden, HiddenCap: s.HiddenCap}
	return WolfBox{Context: ctx, Probabilities: r.rules.box.evaluate(ctx), ForcedBeans: forceBeans}
}

func (r *Resources) ResolveWolfBox(box WolfBox) (branch string, trueRatio float64) {
	branch = "beans"
	if !box.ForcedBeans {
		branch = box.Probabilities.Roll(&r.rng)
	}
	switch branch {
	case "sword":
		trueRatio = r.rules.wolfBoxTrue
	case "sp":
		r.GainSP(r.rules.wolfBoxSP)
	case "beans":
		r.EarnJokes(float64(r.rules.wolfBoxJokes))
	}
	return branch, trueRatio
}
