package collab

import (
	"context"
	"fmt"
	"math"

	"hsractionsequence/internal/axissearch"
	"hsractionsequence/internal/combat"
	"hsractionsequence/internal/timeline"
)

type Schedule struct {
	Limit              float64             `json:"limit"`
	EllenSpeed         float64             `json:"ellenSpeed"`
	AstraSpeed         float64             `json:"astraSpeed"`
	EnemySpeed         float64             `json:"enemySpeed,omitempty"`
	EnemyEnergy        float64             `json:"enemyEnergy,omitempty"`
	EnemyLevel         int                 `json:"enemyLevel,omitempty"`
	EnemyResistance    float64             `json:"enemyResistance,omitempty"`
	ToughnessIntact    bool                `json:"toughnessIntact,omitempty"`
	EllenInitialEnergy float64             `json:"ellenInitialEnergy,omitempty"`
	AstraInitialEnergy float64             `json:"astraInitialEnergy,omitempty"`
	EllenEnergyRegen   float64             `json:"ellenEnergyRegen,omitempty"`
	AstraEnergyRegen   float64             `json:"astraEnergyRegen,omitempty"`
	InitialSkillPoints *int                `json:"initialSkillPoints,omitempty"`
	EllenBaseSpeed     float64             `json:"ellenBaseSpeed,omitempty"`
	AstraBaseSpeed     float64             `json:"astraBaseSpeed,omitempty"`
	Huohuo             *Huohuo             `json:"huohuo,omitempty"`
	Memory             *MemoryTrailblazer  `json:"memoryTrailblazer,omitempty"`
	AstraTechnique     bool                `json:"astraTechnique,omitempty"`
	EllenTechnique     bool                `json:"ellenTechnique,omitempty"`
	FixedPolicy        *Policy             `json:"fixedPolicy,omitempty"`
	Refine             *Refinement         `json:"refine,omitempty"`
	SampleCrits        *axissearch.Options `json:"sampleCrits,omitempty"`
	AllowExpected      bool                `json:"allowExpectedDamage,omitempty"`
}

// NoDeterministicAxis is returned when every evaluated policy has a hit
// below full crit or a bounce whose target changes total damage.
type NoDeterministicAxis struct{ variance damageVariance }

func (e *NoDeterministicAxis) Error() string {
	return "no deterministic axis for this build: " + e.variance.Error()
}

type Policy struct {
	EnhancedMinBite      int                  `json:"enhancedMinBite"`
	AstraSkillEvery      int                  `json:"astraSkillEvery"`
	EllenUltimateMinBite int                  `json:"ellenUltimateMinBite"`
	HuohuoSkillEvery     int                  `json:"huohuoSkillEvery,omitempty"`
	MemSupportTiming     string               `json:"memSupportTiming,omitempty"`
	NaturalPatterns      map[string][]string  `json:"naturalPatterns,omitempty"`
	UltimateOrder        []string             `json:"ultimateOrder,omitempty"`
	UltimateMinAV        map[string][]float64 `json:"ultimateMinAv,omitempty"`
}

var liveIDs = [4]string{ellen, astra, huohuoID, memoryID}

func validatePolicy(p Policy, active [4]bool) error {
	if p.EnhancedMinBite < 3 || p.EnhancedMinBite > 6 || p.EllenUltimateMinBite < 0 || p.EllenUltimateMinBite > 6 ||
		p.AstraSkillEvery < 0 || p.HuohuoSkillEvery < 0 {
		return fmt.Errorf("invalid bite threshold or skill interval")
	}
	switch p.MemSupportTiming {
	case "", "afterUltimates", "beforeTrailblazerQ", "beforeAnyQ":
	default:
		return fmt.Errorf("unknown Mem support timing %q", p.MemSupportTiming)
	}
	actors := make(map[string]bool, len(liveIDs))
	for i, cid := range liveIDs {
		actors[cid] = active[i]
	}
	for cid, pattern := range p.NaturalPatterns {
		if !actors[cid] || cid == ellen || len(pattern) == 0 {
			return fmt.Errorf("invalid natural action pattern for %s", cid)
		}
		for _, skill := range pattern {
			if skill != "A" && skill != "E" {
				return fmt.Errorf("invalid natural action %q for %s", skill, cid)
			}
		}
	}
	seen := make(map[string]bool, len(p.UltimateOrder))
	for _, cid := range p.UltimateOrder {
		if !actors[cid] || seen[cid] {
			return fmt.Errorf("invalid ultimate order entry %s", cid)
		}
		seen[cid] = true
	}
	for cid, times := range p.UltimateMinAV {
		if !actors[cid] {
			return fmt.Errorf("invalid ultimate timing actor %s", cid)
		}
		for _, av := range times {
			if !(av >= 0 && av <= 10000) {
				return fmt.Errorf("invalid ultimate timing for %s", cid)
			}
		}
	}
	return nil
}

type ScheduledAction struct {
	Kind          string   `json:"kind"`
	AV            float64  `json:"av"`
	SkillPoints   int      `json:"skillPoints"`
	EllenEnergy   float64  `json:"ellenEnergy"`
	AstraEnergy   float64  `json:"astraEnergy"`
	ExtraTurn     bool     `json:"extraTurn,omitempty"`
	HuohuoEnergy  *float64 `json:"huohuoEnergy,omitempty"`
	BlessingTurns *int     `json:"blessingTurns,omitempty"`
	MemoryEnergy  *float64 `json:"memoryEnergy,omitempty"`
	MemCharge     *float64 `json:"memCharge,omitempty"`
}

func (e *Engine) checkSchedule(s Schedule) error {
	validSpeed := func(speed float64) bool { return speed > 0 && speed <= 1000 }
	if !(s.Limit > 0 && s.Limit <= 10000) || !validSpeed(s.EllenSpeed) ||
		!validSpeed(s.AstraSpeed) || !validSpeed(e.sharkSpeed) ||
		(s.EnemySpeed != 0 && !validSpeed(s.EnemySpeed)) {
		return fmt.Errorf("require limit in (0, 10000] and speeds in (0, 1000]; zero enemy speed disables attacks")
	}
	if (s.EllenBaseSpeed != 0 && !validSpeed(s.EllenBaseSpeed)) || (s.AstraBaseSpeed != 0 && !validSpeed(s.AstraBaseSpeed)) {
		return fmt.Errorf("invalid base speed")
	}
	validEnergy := func(amount, cap float64) bool { return amount >= 0 && amount <= cap }
	if !validEnergy(s.EllenInitialEnergy, e.ellenCost) || !validEnergy(s.AstraInitialEnergy, e.astraCost) ||
		!validEnergy(s.EnemyEnergy, min(e.ellenCost, e.astraCost)) {
		return fmt.Errorf("initial and enemy energy must be within energy caps")
	}
	if !validEnergy(s.EllenEnergyRegen, 1) || !validEnergy(s.AstraEnergyRegen, 1) {
		return fmt.Errorf("energy regeneration bonuses must be decimal ratios between 0 and 1")
	}
	if s.EnemyLevel < 0 || !(s.EnemyResistance >= -1 && s.EnemyResistance <= 0.9) {
		return fmt.Errorf("enemy level must be positive or zero for default; resistance must be between -1 and 0.9")
	}
	if s.InitialSkillPoints != nil && (*s.InitialSkillPoints < 0 || *s.InitialSkillPoints > 5) {
		return fmt.Errorf("initial skill points must be between 0 and 5")
	}
	return nil
}

// Search exhausts the supported core policies and traces only the winner.
// Iteration order breaks ties, preferring the lower threshold and frequency.
func (e *Engine) Search(s Schedule) (Policy, Result, int, error) {
	return e.SearchContext(context.Background(), s)
}

func (e *Engine) SearchContext(ctx context.Context, s Schedule) (Policy, Result, int, error) {
	if err := e.checkSchedule(s); err != nil {
		return Policy{}, Result{}, 0, err
	}
	mem, err := loadMemory(e.metadata, s.Memory, e.ellenCost)
	if err != nil {
		return Policy{}, Result{}, 0, err
	}
	caps := [3]float64{e.ellenCost, e.astraCost, 0}
	if mem != nil {
		caps[2] = mem.cap
	}
	huo, err := loadHuohuo(e.metadata, s.Huohuo, caps)
	if err != nil {
		return Policy{}, Result{}, 0, err
	}
	var gear [4]equipment
	panels := [4]Panel{e.kit.panel[0], e.kit.panel[1]}
	if huo != nil {
		panels[2] = huo.panel
	}
	if mem != nil {
		panels[3] = mem.Panel
	}
	for i, panel := range panels {
		gear[i], err = loadEquipment(e.metadata, panel, i)
		if err != nil {
			return Policy{}, Result{}, 0, err
		}
	}
	active := [4]bool{true, true, huo != nil, mem != nil}
	var sampler *axissearch.Sampler
	if s.SampleCrits != nil && s.AllowExpected {
		return Policy{}, Result{}, 0, fmt.Errorf("sampleCrits and allowExpectedDamage are mutually exclusive")
	}
	if s.SampleCrits != nil {
		sampler, err = axissearch.NewContext(ctx, *s.SampleCrits)
		if err != nil {
			return Policy{}, Result{}, 0, err
		}
	}
	finish := func(policy Policy, evaluated int) (Policy, Result, int, error) {
		if err := ctx.Err(); err != nil {
			return Policy{}, Result{}, evaluated, err
		}
		if sampler == nil {
			result := e.simulateTeam(s, policy, huo, mem, gear, true, nil)
			if s.AllowExpected {
				result.DamageMode = "expected"
			} else {
				if !result.variance.deterministic() {
					return Policy{}, Result{}, evaluated, &NoDeterministicAxis{result.variance}
				}
				result.DamageMode = "deterministic"
			}
			return policy, result, evaluated, nil
		}
		report, err := sampler.Report(func(seed uint32) float64 {
			return e.simulateTeam(s, policy, huo, mem, gear, false, &seed).Total
		})
		if err != nil {
			return Policy{}, Result{}, 0, err
		}
		result := e.simulateTeam(s, policy, huo, mem, gear, true, &report.SampleSeed)
		result.DamageMode, result.Distribution = "sampled", &report
		return policy, result, evaluated, nil
	}
	if s.FixedPolicy != nil {
		if s.Refine != nil {
			return Policy{}, Result{}, 0, fmt.Errorf("fixedPolicy and refine are mutually exclusive")
		}
		p := *s.FixedPolicy
		if p.EnhancedMinBite == 0 {
			p.EnhancedMinBite = 3
		}
		if err := validatePolicy(p, active); err != nil {
			return Policy{}, Result{}, 0, err
		}
		return finish(p, 1)
	}
	var sampleErr error
	scorePolicy := func(policy Policy) float64 {
		if err := ctx.Err(); err != nil {
			sampleErr = err
		}
		if sampleErr != nil {
			return math.Inf(-1)
		}
		if sampler == nil {
			result := e.simulateTeam(s, policy, huo, mem, gear, false, nil)
			if !s.AllowExpected && !result.variance.deterministic() {
				return math.Inf(-1)
			}
			return result.Total
		}
		var score float64
		score, sampleErr = sampler.Score(func(seed uint32) float64 {
			return e.simulateTeam(s, policy, huo, mem, gear, false, &seed).Total
		})
		return score
	}
	refine, err := prepareRefinement(s.Refine, active)
	if err != nil {
		return Policy{}, Result{}, 0, err
	}
	best := Policy{}
	bestScore := math.Inf(-1)
	evaluated := 0
	huoEveryMax := 0
	if huo != nil {
		huoEveryMax = 3
	}
	timings := []string{""}
	if mem != nil {
		timings = []string{"afterUltimates", "beforeTrailblazerQ", "beforeAnyQ"}
	}
	for bite := 3; bite <= 6; bite++ {
		for every := 0; every <= 3; every++ {
			for hold := 0; hold <= 6; hold += 6 {
				for interval := 0; interval <= huoEveryMax; interval++ {
					for _, timing := range timings {
						policy := Policy{EnhancedMinBite: bite, AstraSkillEvery: every, EllenUltimateMinBite: hold, HuohuoSkillEvery: interval, MemSupportTiming: timing}
						score := scorePolicy(policy)
						if sampleErr != nil {
							return Policy{}, Result{}, 0, sampleErr
						}
						evaluated++
						if evaluated == 1 || score > bestScore+1e-8 {
							best, bestScore = policy, score
						}
					}
				}
			}
		}
	}
	if refine != nil {
		var extra int
		best, extra = refine.search(ctx, best, bestScore, s.Limit, active, scorePolicy)
		if err := ctx.Err(); err != nil {
			return Policy{}, Result{}, 0, err
		}
		if sampleErr != nil {
			return Policy{}, Result{}, 0, sampleErr
		}
		evaluated += extra
	}
	return finish(best, evaluated)
}

func (e *Engine) simulate(s Schedule, policy Policy, trace bool) Result {
	return e.simulateTeam(s, policy, nil, nil, [4]equipment{}, trace, nil)
}

func (e *Engine) simulateTeam(s Schedule, policy Policy, huo *huohuoKit, mem *memoryKit, gear [4]equipment, trace bool, seed *uint32) Result {
	b := liveBattle{battle: newBattle(e, trace, 32), enemyLevel: s.EnemyLevel,
		enemyResistance: s.EnemyResistance, toughnessIntact: s.ToughnessIntact, huohuo: huo, memory: mem,
		equipment: gear, lastValkyrie: -1, syncUntil: int(e.kit.skills[astraTalent].params[1])}
	if seed != nil {
		rng := combat.NewRNG(*seed)
		b.rng = &rng
	}
	b.mem.next = math.Inf(1)
	if mem != nil {
		b.mem.energy = mem.start
	}
	b.state.ellenEnergy, b.state.astraEnergy = s.EllenInitialEnergy, s.AstraInitialEnergy
	b.ellenRegen, b.astraRegen = s.EllenEnergyRegen, s.AstraEnergyRegen
	sp := 3
	if s.InitialSkillPoints != nil {
		sp = *s.InitialSkillPoints
	}
	sharkInterval := 10000 / e.sharkSpeed
	interval := [4]float64{10000 / s.EllenSpeed, 10000 / s.AstraSpeed, math.Inf(1), math.Inf(1)}
	nextTurn := interval
	if huo != nil {
		b.huo.blessing, b.huo.energy = huo.openingTurns, huo.start
		b.gainHuohuo(huo.openingEnergy)
		interval[2] = 10000 / huo.speed
		nextTurn[2] = interval[2]
	}
	if mem != nil {
		interval[3] = 10000 / mem.Speed
		nextTurn[3] = interval[3]
	}
	speedBuff := false
	valkyrie := false
	updateSpeeds := func() {
		if huo == nil {
			return
		}
		active := b.huo.blessing > 0 && huo.speedBonus > 0
		valkyrieActive := b.turns[2] < b.valkyrieUntil
		if active == speedBuff && valkyrieActive == valkyrie {
			return
		}
		speedBuff = active
		valkyrie = valkyrieActive
		speeds := [4]float64{s.EllenSpeed, s.AstraSpeed, huo.speed}
		bases := [4]float64{s.EllenBaseSpeed, s.AstraBaseSpeed, huo.baseSpeed}
		if mem != nil {
			speeds[3], bases[3] = mem.Speed, mem.BaseSpeed
		}
		for i, speed := range speeds {
			if speed == 0 {
				continue
			}
			if bases[i] == 0 {
				bases[i] = 100
			}
			if active {
				speed += bases[i] * huo.speedBonus
			}
			if i == 2 && valkyrie {
				speed += bases[i] * 0.06
			}
			updated := 10000 / speed
			if nextTurn[i] > b.av {
				nextTurn[i] = b.av + (nextTurn[i]-b.av)*updated/interval[i]
			}
			interval[i] = updated
		}
	}
	updateSpeeds()
	for i := range nextTurn {
		if math.IsInf(interval[i], 1) {
			continue
		}
		advance := 0.0
		vonwacq := gear[i].vonwacq
		if i == 3 {
			advance = mem.openingAdvance
			vonwacq = vonwacq || mem.Vonwacq
		}
		if vonwacq && 10000/interval[i] >= 120 {
			advance += 0.4
		}
		nextTurn[i] = interval[i] * max(0, 1-advance)
	}
	b.sharkNext = sharkInterval
	if len(gear[0].ellenCone) > 0 {
		b.drinkUntil = 3
	}
	enemyInterval := math.Inf(1)
	if s.EnemySpeed != 0 {
		enemyInterval = 10000 / s.EnemySpeed
	}
	enemyNext := enemyInterval
	astraTurns := 0
	extraTurn := false
	record := func(kind string) {
		if trace {
			a := ScheduledAction{Kind: kind, AV: b.av, SkillPoints: sp, EllenEnergy: b.state.ellenEnergy, AstraEnergy: b.state.astraEnergy, ExtraTurn: extraTurn}
			if huo != nil {
				energy, blessing := b.huo.energy, b.huo.blessing
				a.HuohuoEnergy, a.BlessingTurns = &energy, &blessing
			}
			if mem != nil {
				energy := b.mem.energy
				a.MemoryEnergy = &energy
				if b.mem.present {
					charge := b.mem.charge
					a.MemCharge = &charge
				}
			}
			b.result.Actions = append(b.result.Actions, a)
		}
	}
	apply := func(kind string) { b.perform(kind); record(kind) }
	memTurn := func() {
		b.turnToken++
		kind := "memAttack"
		if b.mem.charge >= 1-1e-9 {
			kind = "memSupport"
			b.mem.charge = 0
			b.mem.support = mem.supportTurns
			nextTurn[0] = max(b.av, nextTurn[0]-interval[0]*mem.supportAdvance)
		} else {
			b.memoryAction(kind)
		}
		b.mem.next = b.av + mem.interval
		b.memReady()
		record(kind)
	}
	beforeUltimate := func(isMemory bool) {
		if mem != nil && b.mem.present && b.mem.charge >= 1-1e-9 && b.mem.next <= b.av+1e-8 &&
			(policy.MemSupportTiming == "beforeAnyQ" || (isMemory && policy.MemSupportTiming == "beforeTrailblazerQ")) {
			memTurn()
		}
	}
	advanceForUltimate := func(actor int) {
		for i := range nextTurn {
			if math.IsInf(interval[i], 1) {
				continue
			}
			ratio := gear[actor].dance
			if actor == 1 && len(gear[1].astraCone) > 0 {
				ratio += gear[1].astraCone[1]
			}
			if i == actor && gear[actor].eagle {
				ratio += 0.25
			}
			nextTurn[i] = max(b.av, nextTurn[i]-ratio*interval[i])
		}
	}
	prepareUltimate := func(actor int) {
		b.ward(actor)
		updateSpeeds()
		advanceForUltimate(actor)
	}
	var order [4]int
	order[0], order[1], order[2], order[3] = 2, 1, 3, 0
	orderLength := len(order)
	if len(policy.UltimateOrder) > 0 {
		orderLength = len(policy.UltimateOrder)
		for i, cid := range policy.UltimateOrder {
			for actor, id := range liveIDs {
				if cid == id {
					order[i] = actor
					break
				}
			}
		}
	}
	var casts [4]int
	var gates [4][]float64
	var patterns [4][]string
	for i, id := range liveIDs {
		gates[i] = policy.UltimateMinAV[id]
		patterns[i] = policy.NaturalPatterns[id]
	}
	ultimates := func() {
		for {
			cast := false
			for _, actor := range order[:orderLength] {
				if gate := gates[actor]; casts[actor] < len(gate) && b.av < gate[casts[actor]] {
					continue
				}
				switch {
				case actor == 2 && huo != nil && b.huo.energy+1e-8 >= huo.cap:
					beforeUltimate(false)
					advanceForUltimate(2)
					b.huohuoAction("huohuoUltimate")
					updateSpeeds()
					record("huohuoUltimate")
				case actor == 1 && b.state.astraEnergy+1e-8 >= e.astraCost:
					beforeUltimate(false)
					prepareUltimate(1)
					apply("astraUltimate")
				case actor == 3 && mem != nil && b.mem.energy+1e-8 >= mem.cap:
					beforeUltimate(true)
					prepareUltimate(3)
					b.memoryAction("memoryUltimate")
					record("memoryUltimate")
				case actor == 0 && b.state.ellenEnergy+1e-8 >= e.ellenCost && b.state.bite >= policy.EllenUltimateMinBite:
					beforeUltimate(false)
					prepareUltimate(0)
					apply("ellenUltimate")
				default:
					continue
				}
				casts[actor]++
				cast = true
			}
			if !cast {
				return
			}
		}
	}
	astraWantsSkill := func() bool {
		if p := patterns[1]; len(p) > 0 {
			return sp > 0 && p[astraTurns%len(p)] == "E"
		}
		return sp > 0 && (!b.eActive() || (policy.AstraSkillEvery > 0 && astraTurns%policy.AstraSkillEvery == 0))
	}
	astraAction := func(useSkill bool) {
		if useSkill {
			sp--
			apply("astraSkill")
		} else {
			sp = min(5, sp+1)
			apply("astraBasic")
		}
	}
	if mem != nil && mem.Technique {
		if s.EnemySpeed > 0 {
			enemyNext += enemyInterval * mem.techniqueDelay
		}
		b.memoryAction("memoryTechnique")
		record("memoryTechnique")
	}
	if s.AstraTechnique {
		b.perform("astraSkill")
		record("astraTechnique")
	}
	if s.EllenTechnique {
		apply("ellenTechnique")
	}
	ellenAction := func() {
		switch {
		case b.state.bite >= policy.EnhancedMinBite:
			apply("ellenEnhanced")
		case sp > 0:
			sp--
			apply("ellenSkill")
		default:
			sp = min(5, sp+1)
			apply("ellenBasic")
		}
	}
	endNatural := func(actor int) {
		if b.turns[actor] >= b.mem.damageUntil[actor] {
			b.mem.damageUntil[actor] = 0
		}
		if b.turns[actor] >= b.attackUntil[actor] {
			b.attackBuff[actor] = false
		}
		nextTurn[actor] = b.av + interval[actor]
	}
	flushAdvance := func() {
		if b.pendingAdvance > 0 {
			nextTurn[0] = max(b.av, nextTurn[0]-interval[0]*b.pendingAdvance)
			b.pendingAdvance = 0
		}
	}
	ultimates()
	flushAdvance()
	for {
		if b.extraEllen {
			b.beginEllenExtra()
			extraTurn = true
			b.turnToken++
			b.startEllenTurn(true)
			b.ward(0)
			updateSpeeds()
			ellenAction()
			b.overflowTriggers = 0
			extraTurn = false
			ultimates()
			flushAdvance()
			continue
		}
		if b.extraAstra {
			b.extraAstra = false
			extraTurn = true
			b.turnToken++
			b.ward(1)
			updateSpeeds()
			astraAction(astraWantsSkill())
			extraTurn = false
			ultimates()
			flushAdvance()
			continue
		}
		const (
			sharkSlot = iota
			enemySlot
			memSlot
			ellenSlot
			astraSlot
			huohuoSlot
			memorySlot
		)
		slots := [...]timeline.Slot{
			{AV: b.sharkNext, Tolerance: 1e-8},
			{AV: enemyNext, Tolerance: 1e-8},
			{AV: b.mem.next, Tolerance: 1e-8},
			{AV: nextTurn[0]}, {AV: nextTurn[1]}, {AV: nextTurn[2]}, {AV: nextTurn[3]},
		}
		slot, next := timeline.Next(slots[:])
		if next > s.Limit+1e-8 {
			return b.result
		}
		b.av = next
		switch slot {
		case sharkSlot:
			b.turnToken++
			b.sharkNext = b.av + sharkInterval
			apply("sharkboo")
		case enemySlot:
			enemyNext = b.av + enemyInterval
			b.gainEnergy(s.EnemyEnergy, s.EnemyEnergy)
			b.gainHuohuo(s.EnemyEnergy)
			b.gainMemory(s.EnemyEnergy)
			record("enemyAttack")
		case memSlot:
			memTurn()
		case ellenSlot:
			b.turnToken++
			b.startEllenTurn(false)
			b.ward(0)
			updateSpeeds()
			ellenAction()
			if b.turns[0] >= b.huo.attackUntil[0] {
				b.huo.attackBuff[0] = false
			}
			b.mem.support = max(0, b.mem.support-1)
			endNatural(0)
			b.overflowTriggers = 0
		case astraSlot:
			b.turnToken++
			b.startAstraTurn(false)
			useSkill := astraWantsSkill()
			astraTurns++
			b.ward(1)
			updateSpeeds()
			astraAction(useSkill)
			if b.turns[1] >= b.huo.attackUntil[1] {
				b.huo.attackBuff[1] = false
			}
			endNatural(1)
		case memorySlot:
			b.turnToken++
			kind := "memoryBasic"
			if b.mem.epic > 0 {
				kind = "memoryEnhanced"
			} else if p := patterns[3]; len(p) > 0 {
				if sp > 0 && p[b.turns[3]%len(p)] == "E" {
					kind = "memorySkill"
				}
			} else if !b.mem.present || b.mem.charge < 1-1e-9 {
				kind = "memorySkill"
			}
			b.turns[3]++
			b.ward(3)
			updateSpeeds()
			b.memoryAction(kind)
			if b.turns[3] >= b.huo.attackUntil[3] {
				b.huo.attackBuff[3] = false
			}
			endNatural(3)
			record(kind)
		case huohuoSlot:
			b.turnToken++
			kind := "huohuoBasic"
			useSkill := b.huo.blessing == 0 || (policy.HuohuoSkillEvery > 0 && b.turns[2]%policy.HuohuoSkillEvery == 0)
			if p := patterns[2]; len(p) > 0 {
				useSkill = p[b.turns[2]%len(p)] == "E"
			}
			if sp > 0 && useSkill {
				kind = "huohuoSkill"
				sp--
			} else {
				sp = min(5, sp+1)
			}
			b.turns[2]++
			b.huo.blessing = max(0, b.huo.blessing-1)
			b.ward(2)
			updateSpeeds()
			b.huohuoAction(kind)
			updateSpeeds()
			endNatural(2)
			record(kind)
		}
		ultimates()
		flushAdvance()
	}
}
