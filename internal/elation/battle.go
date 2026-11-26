package elation

import (
	"fmt"
	"math"

	"hsractionsequence/internal/timeline"
)

const epsilon = 1e-8

type applauseGrant struct {
	value float64
	until int
}
type actorState struct {
	turn, actions       int
	speed, next, energy float64
	applause            []applauseGrant
	seerUntil           int
}

type extraTurn struct {
	actor actorID
	pearl bool
}
type buffStat uint8

const (
	buffElation buffStat = iota
	buffCD
	buffSpeed
	buffVulnerability
	buffElationVulnerability
	buffPenetration
)

type buff struct {
	name   string
	target actorID
	stat   buffStat
	value  float64
	until  int
}

type battle struct {
	team                                                 *Team
	policy                                               policy
	r                                                    Resources
	actors                                               [actorCount]actorState
	av, nextAha, nextEnemy                               float64
	enemyTurn                                            int
	rows                                                 []Row
	total, momentDamage                                  float64
	byActor                                              [actorCount]float64
	trace, inAha                                         bool
	extras                                               []extraTurn
	normalActor                                          actorID
	normalExtra, drainingWolf                            bool
	buffs                                                []buff
	will                                                 float64
	universe                                             int
	envoy, blueprint, token                              actorID
	pearlPoints, pearlTurnGain                           float64
	pearlCharges, starConeReady                          int
	starConeDefense                                      float64
	pearlNextAttack                                      [actorCount]float64
	attackTargets                                        [actorCount]int
	fortyClaimed, healingClaimed, starE6Used, foreteller bool
	fireWindAdvance, wolfPlanarCD                        float64
	yaoFieldUntil                                        int
	wolfHoldStarted                                      float64
	operations                                           int
	err                                                  error
}

func (t *Team) run(p policy, seed uint32, trace bool) (Result, error) {
	b := battle{team: t, policy: p, r: t.rules.Start(seed), trace: trace, normalActor: system, envoy: system, blueprint: system, token: system, nextEnemy: 10000 / t.scenario.EnemySpeed, yaoFieldUntil: -1, wolfHoldStarted: -1}
	b.r.onWolfExtras = func(n int) {
		for range n {
			b.extras = append(b.extras, extraTurn{actor: wolf})
		}
	}
	b.r.onJokes = b.checkForty
	b.opening()
	for b.err == nil {
		for len(b.extras) > 0 && b.err == nil {
			extra := b.popExtra(0)
			b.normal(extra.actor, true, extra.pearl)
		}
		if b.err != nil {
			break
		}
		const enemySlot, ahaSlot, firstCharacter = 0, 1, 2
		var slots [actorCount + firstCharacter]timeline.Slot
		slots[enemySlot] = timeline.Slot{AV: b.nextEnemy, Tolerance: epsilon}
		slots[ahaSlot] = timeline.Slot{AV: b.nextAha, Tolerance: epsilon}
		for i, actor := range t.order {
			slots[i+firstCharacter] = timeline.Slot{AV: b.actors[actor].next}
		}
		slot, next := timeline.Next(slots[:])
		if next > t.scenario.Limit+epsilon {
			break
		}
		b.av = next
		switch slot {
		case enemySlot:
			b.enemyTurn++
			if t.scenario.EnemyAttackDamage > 0 {
				pt := t.setup[pearl].talent
				b.gainPearl(-min(b.pearlPoints, t.scenario.EnemyAttackDamage*float64(actorCount)*pt[1]/pt[4]))
			}
			b.energy(support, 10, false)
			b.energy(pearl, 10, false)
			b.nextEnemy += 10000 / t.scenario.EnemySpeed
			b.log(system, "敌方群攻", "受击回能", 0, true, false, false)
			b.ultimates()
		case ahaSlot:
			b.nextAha = b.av + 10000/b.ahaSpeed()
			b.aha(-1)
			b.ultimates()
		default:
			b.normal(t.order[slot-firstCharacter], false, false)
		}
		b.step()
	}
	if b.err != nil {
		return Result{}, b.err
	}
	if t.scenario.AhaDebt && b.total > 0 {
		s := &t.setup[star]
		d := b.total * s.debt[0]
		if maxHP := t.scenario.EnemyMaxHP; maxHP > 0 {
			d = min(d, maxHP*s.debt[2])
			if s.Eidolon >= 6 {
				d = max(d, maxHP*s.rank[6][0])
			}
		}
		b.log(star, "负债", "欢愉负债", d, true, false, false)
	}
	result := Result{Total: b.total, Rows: b.rows, AhaBaseSpeed: t.baseAha, Events: b.operations}
	if trace {
		result.ByActor = make(map[string]float64, actorCount)
		for id := wolf; id < actorCount; id++ {
			result.ByActor[t.name(id)] = b.byActor[id]
		}
	}
	return result, nil
}

func (b *battle) step() {
	b.operations++
	if b.operations > 5000 && b.err == nil {
		b.err = fmt.Errorf("elation scheduler exceeded 5000 operations")
	}
}

func (b *battle) opening() {
	starSetup := &b.team.setup[star]
	if starSetup.InitialEnergy != nil {
		b.gainWill(*starSetup.InitialEnergy)
	}
	if starSetup.Eidolon >= 1 {
		b.gainWill(starSetup.rank[1][0])
	}
	if b.team.withYao && b.team.setup[support].Technique {
		b.yaoFieldUntil = 2
	}
	for _, id := range b.team.order {
		b.actors[id].speed = b.liveSpeed(id)
	}
	for _, id := range b.team.order {
		p, a := &b.team.setup[id], &b.actors[id]
		a.energy = p.maximum / 2
		if p.InitialEnergy != nil {
			a.energy = *p.InitialEnergy
		}
		if id == star || id == wolf {
			a.energy = 0
		}
		advance := 0.0
		if id == star {
			advance += p.t3[4]
		}
		if p.set(308, 2) && p.Speed >= 120 {
			advance += .4
		}
		if p.set(329, 2) && b.elation(id) >= .4 {
			advance += .4
		}
		a.next = 10000 / a.speed * max(0, 1-advance)
	}
	b.nextAha = 10000 / b.ahaSpeed()
	for _, id := range b.team.order {
		p := &b.team.setup[id]
		if p.LightCone == 23054 {
			b.actors[id].seerUntil = int(p.cone[3])
			b.energy(id, p.cone[5], true)
		}
	}
	if p := &b.team.setup[support]; p.Technique {
		if b.team.withYao {
			b.energy(support, 30, false)
			b.r.EarnJokes(p.e[2])
		} else {
			b.r.SparxieOpening()
			b.hit(support, support, "秘技", "火花秘技开场", p.technique[1], false, 0, b.team.scenario.EnemyCount, 1)
		}
	}
	if p := &b.team.setup[pearl]; p.Technique {
		b.blueprint, b.token, b.pearlCharges = b.policy.blueprint, b.policy.blueprint, int(p.technique[0])
		b.gainPearl(p.technique[1])
	}
	if b.team.setup[wolf].Technique {
		b.box("秘技·怪味豆固定99好活", true, false)
	}
	b.log(system, "开场", "资源初始化", 0, true, false, false)
	if starSetup.Technique {
		b.aha(starSetup.technique[0])
	}
	b.ultimates()
}

func (b *battle) ahaSpeed() float64 {
	var first, second, third float64
	for _, a := range b.actors {
		s := a.speed
		switch {
		case s > first:
			first, second, third = s, first, second
		case s > second:
			second, third = s, second
		case s > third:
			third = s
		}
	}
	return b.team.baseAha + first*.2 + second*.1 + third*.05
}

func (b *battle) updateSpeeds() {
	oldAha := b.ahaSpeed()
	for id := wolf; id < actorCount; id++ {
		a := &b.actors[id]
		speed := b.liveSpeed(id)
		if a.next > b.av {
			a.next = b.av + (a.next-b.av)*a.speed/speed
		}
		a.speed = speed
	}
	if b.nextAha > b.av {
		b.nextAha = b.av + (b.nextAha-b.av)*oldAha/b.ahaSpeed()
	}
}

func (b *battle) yaoField() bool { return b.team.withYao && b.actors[support].turn <= b.yaoFieldUntil }

func (b *battle) liveSpeed(id actorID) float64 {
	p := &b.team.setup[id]
	bonus := b.buffValue(id, buffSpeed)
	if y := &b.team.setup[support]; b.yaoField() && y.Eidolon >= 2 {
		bonus += y.rank[2][1]
	}
	return p.Speed + p.BaseSpeed*bonus
}

func (b *battle) advance(id actorID, fraction float64) {
	a := &b.actors[id]
	a.next = max(b.av, a.next-10000*fraction/a.speed)
}

func (b *battle) active(x buff) bool {
	if x.target == system {
		return x.until >= b.enemyTurn
	}
	return x.until >= b.actors[x.target].turn
}

func (b *battle) buffValue(id actorID, stat buffStat) float64 {
	var sum float64
	for _, x := range b.buffs {
		if x.stat == stat && (x.target == id || x.target == system) && b.active(x) {
			sum += x.value
		}
	}
	return sum
}

func (b *battle) addBuff(name string, id actorID, stat buffStat, value float64, duration int) {
	turn := b.enemyTurn
	if id != system {
		turn = b.actors[id].turn
	}
	for i, x := range b.buffs {
		if x.name == name && x.target == id && x.stat == stat {
			b.buffs[i] = buff{name, id, stat, value, turn + duration}
			return
		}
	}
	b.buffs = append(b.buffs, buff{name, id, stat, value, turn + duration})
}

func (b *battle) teamBuff(name string, stat buffStat, value float64, duration int) {
	for id := wolf; id < actorCount; id++ {
		b.addBuff(name, id, stat, value, duration)
	}
}

func (b *battle) equipmentBuffs(id, target actorID, ultimate bool) {
	p := &b.team.setup[id]
	if p.set(133, 4) {
		b.addBuff("伶人", target, buffElation, .16, 3)
		if b.applause(id) >= 10 {
			b.teamBuff("伶人", buffCD, .12, 3)
		}
	}
	if p.set(121, 4) {
		v := .18
		for _, x := range b.buffs {
			if x.name == "司铎" && x.target == target && b.active(x) {
				v += x.value
				break
			}
		}
		b.addBuff("司铎", target, buffCD, min(.36, v), 2)
	}
	if ultimate && p.set(114, 4) {
		b.teamBuff("信使", buffSpeed, .12, 1)
	}
}

func (b *battle) energy(id actorID, amount float64, fixed bool) {
	if id == star || id == wolf {
		return
	}
	p, a := &b.team.setup[id], &b.actors[id]
	if !fixed {
		regen := 1 + p.EnergyRegen
		if b.seer(id) {
			regen += p.cone[4]
		}
		amount *= regen
	}
	a.energy = max(0, min(p.maximum, a.energy+amount))
}

func (b *battle) seer(id actorID) bool {
	return b.team.setup[id].LightCone == 23054 && b.actors[id].turn <= b.actors[id].seerUntil
}

func (b *battle) gainWill(amount float64) { b.will = max(0, min(10, b.will+amount)) }

func (b *battle) checkForty() {
	p := b.team.setup[star].talent
	if !b.fortyClaimed && float64(b.r.state.Jokes) >= p[1] {
		b.fortyClaimed = true
		b.gainWill(p[2])
		b.teamBuff("虚照·40笑点", buffCD, p[8], int(p[9]))
	}
}

func (b *battle) gainPearl(amount float64) float64 {
	cap := 50.0
	if b.universe > 0 {
		cap = b.team.setup[pearl].ascension[0]
	}
	before := b.pearlPoints
	b.pearlPoints = max(0, min(cap, b.pearlPoints+amount))
	return b.pearlPoints - before
}

func (b *battle) pearlHeal() {
	if !b.healingClaimed {
		b.healingClaimed = true
		b.gainWill(1)
	}
}

func (b *battle) applause(id actorID) float64 {
	if id == pearl {
		return b.pearlPoints
	}
	a := &b.actors[id]
	var sum float64
	for _, x := range a.applause {
		if x.until >= a.turn {
			sum += x.value
		}
	}
	return sum
}

func (b *battle) giveApplause(id actorID, amount float64) int {
	if id == pearl {
		b.gainPearl(amount)
		return -1
	}
	if amount <= 0 {
		return -1
	}
	a := &b.actors[id]
	duration := 2
	if id == support && b.team.withYao {
		duration++
	}
	a.applause = append(a.applause, applauseGrant{amount, a.turn + duration})
	if id == wolf {
		b.r.GainWolfApplause(amount)
	}
	return len(a.applause) - 1
}

func (b *battle) expireApplause(id actorID) {
	a := &b.actors[id]
	keep := a.applause[:0]
	for _, x := range a.applause {
		if x.until > a.turn {
			keep = append(keep, x)
		}
	}
	a.applause = keep
}

func (b *battle) turnStart(id actorID, extra bool) {
	if !extra {
		b.actors[id].turn++
		if id == star {
			b.universe = max(0, b.universe-1)
			b.r.SetAscended(b.universe > 0)
			b.gainPearl(0)
		}
	}
	if id == pearl {
		b.pearlTurnGain = 0
	}
	p := b.team.setup[pearl].t2
	if b.pearlTurnGain < p[1] {
		b.pearlTurnGain += max(0, b.gainPearl(min(p[0], p[1]-b.pearlTurnGain)))
	}
	if !extra && id == b.envoy {
		b.gainWill(1)
	}
	b.updateSpeeds()
}

func (b *battle) popExtra(i int) extraTurn {
	x := b.extras[i]
	copy(b.extras[i:], b.extras[i+1:])
	b.extras = b.extras[:len(b.extras)-1]
	return x
}

func (b *battle) enqueuePearl() {
	i := 0
	for i < len(b.extras) && b.extras[i].actor != wolf {
		i++
	}
	b.extras = append(b.extras, extraTurn{})
	copy(b.extras[i+1:], b.extras[i:])
	b.extras[i] = extraTurn{actor: b.blueprint, pearl: true}
}

func (b *battle) drainWolf() {
	if b.drainingWolf {
		return
	}
	b.drainingWolf = true
	for i := 0; i < len(b.extras) && b.err == nil; {
		if b.extras[i].actor != wolf {
			i++
			continue
		}
		extra := b.popExtra(i)
		b.normal(wolf, true, extra.pearl)
	}
	b.drainingWolf = false
}

func (b *battle) canUltimate(id actorID) bool {
	switch id {
	case star:
		return b.will >= 8
	case wolf:
		policy := &b.policy
		if len(policy.WolfUltAt) > 0 {
			av := policy.WolfUltAt[min(b.r.state.Cycles, len(policy.WolfUltAt)-1)]
			return b.av+epsilon >= av && b.r.CanStartWolfUltimate(0)
		}
		threshold := policy.WolfUltMinScore
		if len(policy.WolfUltPlan) > 0 {
			threshold = policy.WolfUltPlan[min(b.r.state.Cycles, len(policy.WolfUltPlan)-1)]
		}
		if policy.WolfUltRushWindow > 0 && b.team.scenario.Limit-b.av <= policy.WolfUltRushWindow {
			threshold = b.team.rules.wolfCost
		}
		if !b.r.CanStartWolfUltimate(threshold) {
			b.wolfHoldStarted = -1
			return false
		}
		if hold := policy.WolfUltHold; hold != nil {
			if b.wolfHoldStarted < 0 {
				b.wolfHoldStarted = b.av
			}
			waited := b.av - b.wolfHoldStarted
			if waited < hold.MinDelayAV {
				return false
			}
			if hold.RequireAscended && !b.r.state.Ascended && (hold.MaxHoldAV == nil || waited < *hold.MaxHoldAV) {
				return false
			}
		}
		b.wolfHoldStarted = -1
		return true
	default:
		if b.actors[id].energy+epsilon < b.team.setup[id].maximum {
			return false
		}
		if id == support && b.team.withYao && b.policy.YaoUltTiming == "score240" && b.r.state.Mode {
			return b.r.state.CycleScore < 240 && b.r.state.Basics <= 1
		}
		return true
	}
}

func (b *battle) ultimates() {
	for range 20 {
		if b.err != nil {
			return
		}
		cast := false
		for _, id := range [...]actorID{star, pearl, wolf, support} {
			if b.canUltimate(id) {
				b.ultimate(id)
				cast = true
			}
		}
		if !cast {
			return
		}
	}
	b.err = fmt.Errorf("elation ultimate chain did not converge at %.4f AV", b.av)
}

func (b *battle) log(id actorID, skill, detail string, damage float64, isTrue, extra, pearlExtra bool) {
	b.total += damage
	if b.inAha && !isTrue {
		b.momentDamage += damage
	}
	if !b.trace {
		return
	}
	if id < actorCount {
		b.byActor[id] += damage
	}
	row := Row{AV: b.av, Actor: b.team.name(id), Skill: skill, Detail: detail, Damage: damage, Resources: b.r.Snapshot(), Will: b.will, AscensionTurns: b.universe, Extra: extra, PearlExtra: pearlExtra}
	for id := wolf; id < actorCount; id++ {
		row.Energy[id] = b.actors[id].energy
		row.Applause[id] = b.applause(id)
	}
	b.rows = append(b.rows, row)
}

func floorPositive(v float64) float64 { return math.Floor(max(0, v)) }
