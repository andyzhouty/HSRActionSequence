package phainon

import (
	"hsractionsequence/internal/combat"
	"math"
)

type Row struct {
	Key          string            `json:"key"`
	AV           float64           `json:"av"`
	Actor        string            `json:"actor"`
	Skill        string            `json:"skill"`
	Detail       string            `json:"detail"`
	Attack       float64           `json:"attack"`
	CritDamage   float64           `json:"critDamage"`
	CritRate     float64           `json:"critRate"`
	DamageBonus  float64           `json:"damageBonus"`
	Damage       float64           `json:"damage"`
	AllCrit      float64           `json:"allCrit"`
	Cumulative   float64           `json:"cumulative"`
	PerTarget    []float64         `json:"perTarget"`
	Multipliers  []float64         `json:"multipliers"`
	Buffs        []string          `json:"buffs,omitempty"`
	Energy       map[string]Energy `json:"energy"`
	EnergyEvents []EnergyEvent     `json:"energyEvents,omitempty"`
	Seeds        int               `json:"seeds"`
	SeedOverflow int               `json:"seedOverflow"`
	Ruin         int               `json:"ruin"`
	SkillPoints  int               `json:"skillPoints"`
	Cerydra      *Merit            `json:"cerydra,omitempty"`
}

type hitTargets [5]float64

func (b *battle) uniform(multiplier float64) (targets hitTargets) {
	for i := range b.team.config.EnemyCount {
		targets[i] = multiplier
	}
	return
}

func (b *battle) blast(index int, main, adjacent float64) (targets hitTargets) {
	targets[index] = main
	if index > 0 {
		targets[index-1] = adjacent
	}
	if index+1 < b.team.config.EnemyCount {
		targets[index+1] = adjacent
	}
	return
}

func (b *battle) teamAttack() float64 {
	if b.team.ceria {
		return 0
	}
	f := &b.team.actors[flex]
	if f.Enhanced {
		return f.t3[0]
	}
	return f.t3[3]
}

func (b *battle) teamCritDamage() float64 {
	r := b.team.actors[robin].talent[0]
	if b.active(bronyaQ) {
		r += b.buffs[bronyaQ].cd
	}
	return r
}

func (b *battle) robinFlatAttack() float64 {
	if !b.robinActive {
		return 0
	}
	r := &b.team.actors[robin]
	atk := b.teamAttack()
	if b.active(bronyaQ) {
		atk += b.buffs[bronyaQ].atk
	}
	return (r.Attack+r.BaseAttack*atk)*r.q[0] + r.q[2]
}

func (b *battle) cerydraSong() bool {
	return b.team.ceria && b.team.actors[flex].LightCone == 23026 && b.turns[flex] <= b.cerydraExpiry
}

func (b *battle) cerydraAttack() float64 {
	c := &b.team.actors[flex]
	ratio := b.teamAttack()
	if b.active(bronyaQ) {
		ratio += b.buffs[bronyaQ].atk
	}
	if b.cerydraSong() {
		ratio += c.cone[3]
	}
	return c.Attack + c.BaseAttack*ratio + b.robinFlatAttack()
}

func (b *battle) robinBuff(f *combat.Factors) {
	r := &b.team.actors[robin]
	if b.turns[robin] <= b.robinSkillExpiry {
		f.DamageBonus += r.e[0]
	}
	if b.robinActive && r.Eidolon >= 1 {
		f.ResistancePenetration += r.ranks[1][0]
	}
}

func (b *battle) whiteFactors(skill string) (float64, combat.Factors) {
	w, c, d, r := &b.team.actors[white], &b.team.actors[flex], &b.team.actors[bronya], &b.team.actors[robin]
	f := b.team.factors
	f.CritRate, f.CritDamage = w.CritRate, w.CritDamage+r.talent[0]
	f.DamageBonus = w.DamageBonus + d.t3[0]
	b.robinBuff(&f)
	ratio := w.t3[0]*float64(b.selfStacks) + b.teamAttack()
	if b.domain {
		ratio += b.team.domainTalent[3]
		if w.Eidolon >= 2 {
			f.ResistancePenetration += w.ranks[2][1]
		}
	}
	for i, x := range b.buffs {
		if b.active(buffID(i)) {
			ratio += x.atk
			f.CritDamage += x.cd
			f.DamageBonus += x.damage
		}
	}
	if b.priestExpiry >= b.turns[white] {
		f.CritDamage += float64(b.priestStacks) * .18
	}
	if w.LightCone == 23044 {
		f.DefenseIgnore += w.cone[1]
	}
	atk := w.Attack + w.BaseAttack*ratio + b.robinFlatAttack()
	if b.cerydraSong() {
		f.DamageBonus += c.cone[2]
	}
	if b.team.ceria {
		if b.meritTarget == white {
			atk += c.talent[1] * b.cerydraAttack()
			if c.Eidolon >= 1 {
				f.DefenseIgnore += c.ranks[1][0]
			}
			if c.Eidolon >= 2 {
				f.DamageBonus += c.ranks[2][0]
			}
			if c.Eidolon >= 6 {
				f.ResistancePenetration += c.ranks[6][0]
			}
			if b.crowned() {
				f.ResistancePenetration += c.e[4]
				if skill == "E" {
					f.CritDamage += c.e[0]
					if c.Eidolon >= 1 {
						f.DefenseIgnore += c.ranks[1][1]
					}
				}
			}
		}
	} else {
		tick := b.turns[white]
		if c.Enhanced {
			tick = b.turns[flex]
		}
		if b.sparkleExpiry >= tick {
			bonus := c.talent[1]
			if b.active(sparkleQ) {
				bonus += c.q[2]
			}
			bonus *= float64(b.sparkleStacks)
			if c.Enhanced {
				f.Vulnerability += bonus
			} else {
				f.DamageBonus += bonus
			}
		}
		if c.Enhanced && b.active(sparkleE) {
			f.ResistancePenetration += c.t3[1]
		}
	}
	return atk, f
}

func (b *battle) cerydraFactors(atk float64) combat.Factors {
	c := &b.team.actors[flex]
	f := b.team.factors
	f.CritRate = c.CritRate + c.t2[0]
	f.CritDamage = c.CritDamage + b.teamCritDamage() + min(c.t1[3], math.Floor(max(0, atk-c.t1[0])/c.t1[1])*c.t1[2])
	f.DamageBonus = c.DamageBonus
	if b.cerydraSong() {
		f.DamageBonus += c.cone[2]
	}
	if b.meritTarget != noActor {
		if c.Eidolon >= 2 {
			f.DamageBonus += c.ranks[2][1]
		}
		if c.Eidolon >= 6 {
			f.ResistancePenetration += c.ranks[6][0]
		}
	}
	b.robinBuff(&f)
	return f
}

func (b *battle) snapshot(row *Row) {
	row.Energy = make(map[string]Energy, 3)
	for id := bronya; id < enemy; id++ {
		row.Energy[b.team.cid(id)] = b.energy[id]
	}
	row.EnergyEvents = append(row.EnergyEvents, b.energyEvents...)
	b.energyEvents = b.energyEvents[:0]
	row.Cerydra = b.merit()
}

func (b *battle) record(a Action, detail string, hits hitTargets, n int, atk float64, f combat.Factors, labels []string) {
	crit := f
	crit.CritRate = 1
	var total, allCrit float64
	var perTarget hitTargets
	base := atk * f.ExpectedMultiplier()
	full := atk * crit.ExpectedMultiplier()
	for i, m := range hits[:n] {
		perTarget[i] = base * m
		total += perTarget[i]
		allCrit += full * m
	}
	b.total += total
	if total > 0 && f.CritDamage > 0 && f.CritRate < b.minCrit {
		b.minCrit, b.minCritActor, b.minCritSkill = f.CritRate, a.Actor, a.Skill
	}
	if !b.trace {
		return
	}
	row := Row{Key: a.Key, AV: a.AV, Actor: a.Actor, Skill: a.Skill, Detail: detail, Attack: atk, CritRate: f.CritRate, CritDamage: f.CritDamage, DamageBonus: f.DamageBonus,
		Damage: total, AllCrit: allCrit, Cumulative: b.total, PerTarget: perTarget[:n], Multipliers: hits[:n], Buffs: labels,
		Seeds: b.seeds, SeedOverflow: b.overflow, Ruin: b.ruin, SkillPoints: b.sp}
	b.snapshot(&row)
	b.rows = append(b.rows, row)
}

func (b *battle) whiteLabels() []string {
	if !b.trace {
		return nil
	}
	var out []string
	for i, label := range buffNames {
		if b.active(buffID(i)) {
			out = append(out, label)
		}
	}
	if b.domain {
		out = append(out, "变身攻击力")
	}
	if b.robinActive {
		out = append(out, "协奏攻击力（实时）")
	}
	return out
}

func (b *battle) stateRow(a Action, detail string) {
	atk, f := b.whiteFactors(a.Skill)
	b.record(a, detail, hitTargets{}, b.team.config.EnemyCount, atk, f, b.whiteLabels())
}

func (b *battle) whiteHit(a Action, detail string, hits hitTargets, copyHit bool) {
	atk, f := b.whiteFactors(a.Skill)
	positive := false
	for _, m := range hits {
		positive = positive || m > 0
	}
	isAttack := positive && a.Skill != "秘技"
	ambush := isAttack && !copyHit && b.meritTarget == white && b.crowned() && a.Skill == "E"
	if ambush {
		copyAction := a
		copyAction.Key += "-cerydra-copy"
		b.whiteHit(copyAction, "奇袭·"+detail, hits, true)
	}
	if isAttack {
		b.attackEnergy()
	}
	labels := b.whiteLabels()
	if isAttack && !a.Final && b.team.actors[white].Sets[309] >= 2 && f.CritRate >= .7 {
		f.DamageBonus += .2
		if b.trace {
			labels = append(labels, "繁星竞技场")
		}
	}
	index := len(b.rows)
	b.record(a, detail, hits, b.team.config.EnemyCount, atk, f, labels)
	if isAttack && b.robinActive {
		r := &b.team.actors[robin]
		robinFactors := f
		robinFactors.DamageBonus, robinFactors.CritRate, robinFactors.CritDamage = 0, 1, r.q[5]
		b.record(Action{Key: a.Key + "-robin-extra", Actor: b.team.cid(robin), AV: a.AV, Skill: "协奏"}, "知更鸟·协奏附加伤害", hitTargets{r.q[3]}, 1, r.Attack+r.BaseAttack*b.teamAttack(), robinFactors, []string{"协奏附加"})
	}
	if c := &b.team.actors[flex]; isAttack && b.meritTarget == white && b.meritHits < int(c.talent[3]) {
		b.meritHits++
		x := c.talent[2]
		if c.Eidolon >= 6 {
			x *= 1 + c.ranks[6][1]
		}
		ca := b.cerydraAttack()
		b.record(Action{Key: a.Key + "-cerydra-extra", Actor: b.team.cid(flex), AV: a.AV, Skill: "附加伤害"}, "刻律德菈·军功附加伤害", hitTargets{x}, 1, ca, b.cerydraFactors(ca), []string{"军功附加伤害"})
	}
	if b.meritTarget == white && (a.Skill == "A" || a.Skill == "E") {
		c := &b.team.actors[flex]
		if !copyHit {
			if ambush {
				b.merits = max(0, b.merits-int(c.e[3]))
			} else {
				b.gainMerit(int(c.talent[0]))
			}
		}
		source := "刻律德菈·军功目标行动回能"
		if copyHit {
			source = "刻律德菈·奇袭技能回能"
		}
		b.gain(flex, c.t3[0], false, source)
	}
	if b.team.ceria && b.trace {
		b.snapshot(&b.rows[len(b.rows)-1])
		b.rows[index].Cerydra = b.merit()
	}
}
