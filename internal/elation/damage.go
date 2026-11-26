package elation

import "hsractionsequence/internal/combat"

func (b *battle) elation(id actorID) float64 {
	value := b.baseElation(id)
	if b.yaoField() {
		value += b.baseElation(support) * b.team.setup[support].e[1]
	}
	return value
}

func (b *battle) baseElation(id actorID) float64 {
	p := &b.team.setup[id]
	value := p.Elation + b.buffValue(id, buffElation)
	if pearlRank := b.team.setup[pearl].rank[1]; len(pearlRank) > 0 {
		value += pearlRank[2]
	}
	if b.foreteller {
		value += .1
	}
	if b.r.sparxieConeBuff {
		value += b.team.setup[support].cone[3]
	}
	if id == b.envoy {
		value += b.team.setup[star].e[0]
	}
	if y := &b.team.setup[support]; b.yaoField() && y.Eidolon >= 2 {
		value += y.rank[2][0]
	}
	speed := b.actors[id].speed
	switch id {
	case wolf:
		if t := p.t1; speed >= t[0] {
			value += t[1] + min(t[4], speed-t[0])*t[3]
		}
	case support:
		t := p.t1
		if b.team.withYao {
			if speed >= t[0] {
				value += t[1] + min(t[4], speed-t[0])/t[2]*t[3]
			}
		} else {
			value += min(t[3], max(0, p.Attack-t[0])/t[1]*t[2])
		}
	case pearl:
		if t := p.t1; p.Defense >= t[0] {
			value += t[1] + min(t[4], p.Defense-t[0])/t[2]*t[3]
		}
	case star:
		t := p.t3
		if speed >= t[1] {
			value += t[3]
		} else if speed >= t[0] {
			value += t[2]
		}
	}
	return value
}

func (b *battle) hit(id, credit actorID, skill, detail string, multiplier float64, elation bool, counted float64, count int, independent float64) float64 {
	return b.hitWithElation(id, credit, skill, detail, multiplier, elation, counted, count, independent, b.elation(id))
}

func (b *battle) hitWithElation(id, credit actorID, skill, detail string, multiplier float64, elation bool, counted float64, count int, independent, e float64) float64 {
	p := &b.team.setup[id]
	w, f, pe, s := &b.team.setup[wolf], &b.team.setup[support], &b.team.setup[pearl], &b.team.setup[star]
	if skill != "附加" && skill != "协同" && skill != "复制" {
		b.attackTargets[credit] = max(count, b.attackTargets[credit])
	}
	a := b.r.state
	jokes := float64(a.Jokes)
	factors := combat.DefaultFactors()
	factors.EnemyLevel = b.team.scenario.EnemyLevel
	factors.Resistance = b.team.scenario.Resistance
	factors.DamageBonus = p.DamageBonus
	factors.ToughnessBroken = b.team.scenario.ToughnessBroken
	factors.IndependentMultiplier = independent
	factors.CritRate = p.CritRate
	factors.CritDamage = p.CritDamage + b.buffValue(id, buffCD)
	if b.team.withYao {
		if id == support {
			factors.CritDamage += .6
		}
	} else {
		factors.CritDamage += min(f.t3[1], jokes*f.t3[0])
	}
	factors.Vulnerability = b.buffValue(id, buffVulnerability)
	factors.ResistancePenetration = b.buffValue(id, buffPenetration)
	factors.DefenseIgnore = b.starConeDefense
	for _, idx := range b.team.order {
		q := &b.team.setup[idx]
		if b.seer(idx) {
			factors.CritRate += q.cone[1]
			factors.CritDamage += q.cone[2]
		}
		res := q.EffectRes
		if b.pearlPoints > 0 {
			res += pe.t2[2]
		}
		if q.set(310, 2) && res >= .3 {
			factors.CritDamage += .1
		}
	}
	if p.set(314, 2) {
		factors.CritRate += .12
	}
	if p.set(130, 4) {
		if p.Speed >= 160 {
			factors.CritRate += .18
		} else if p.Speed >= 120 {
			factors.CritRate += .1
		}
	}
	if a.Mode {
		factors.Vulnerability += w.rank[1][1]
	}
	if !b.team.withYao && f.Eidolon >= 1 {
		factors.ResistancePenetration += min(f.rank[1][2], jokes*f.rank[1][1])
	}
	if !b.team.withYao && id == support && f.Eidolon >= 6 {
		factors.ResistancePenetration += f.rank[6][2]
	}
	if w.Eidolon >= 6 {
		factors.ResistancePenetration += w.rank[6][0]
	}
	if pe.Eidolon >= 6 && b.pearlCharges > 0 {
		factors.ResistancePenetration += pe.rank[6][0]
	}
	if a.Ascended {
		if !b.team.withYao {
			factors.DefenseIgnore += f.ascension[0]
		}
		if id == star {
			factors.CritRate += s.ascension[2]
			factors.DefenseIgnore += s.ascension[1]
		}
	}
	if id == wolf {
		if a.Ascended {
			factors.CritDamage += w.ascension[2]
		}
		needed := max(0, (1-factors.CritRate)/w.talent[3])
		factors.CritDamage += max(0, float64(a.Hidden)-needed) * w.talent[5]
		factors.CritRate += min(float64(a.Hidden), needed) * w.talent[3]
		if p.set(325, 2) {
			if e >= .8 {
				b.wolfPlanarCD = max(b.wolfPlanarCD, .32)
			} else if e >= .4 {
				b.wolfPlanarCD = max(b.wolfPlanarCD, .2)
			}
			factors.CritDamage += b.wolfPlanarCD
		}
	}
	if b.team.scenario.AlwaysCrit {
		factors.CritRate = 1
	}
	var damage float64
	if elation {
		factors.Vulnerability += b.buffValue(id, buffElationVulnerability)
		if b.team.withYao && f.Eidolon >= 1 {
			factors.DefenseIgnore += f.rank[1][0]
		}
		if id == support && p.LightCone == 23053 {
			factors.DefenseIgnore += min(p.cone[4], float64(b.r.sparxiePointsUsed)) * p.cone[5]
		}
		if p.LightCone == 23057 {
			factors.DefenseIgnore += p.cone[1]
		}
		if p.set(129, 4) {
			factors.DefenseIgnore += .1 + float64(min(10, b.r.totalJokes/5))*.01
		}
		var merrymaking float64
		if s.Eidolon >= 1 {
			merrymaking += s.rank[1][1]
		}
		if pe.Eidolon >= 2 {
			merrymaking += pe.rank[2][0]
		}
		if b.team.withYao && f.Eidolon >= 6 {
			merrymaking += f.rank[6][0]
		}
		if id == wolf && a.Mode && w.Eidolon >= 6 {
			merrymaking += w.rank[6][1]
		}
		if id == star && s.Eidolon >= 4 {
			counted += (b.applause(wolf) + b.applause(support) + b.applause(pearl)) * s.rank[4][0]
		}
		damage = combat.ElationExpected(multiplier, e, counted, merrymaking, factors) * float64(count)
	} else {
		base := p.Attack
		if id == pearl {
			base = p.Defense
		}
		damage = base * multiplier * factors.ExpectedMultiplier() * float64(count)
	}
	b.log(credit, skill, detail, damage, false, false, false)
	return damage
}

func (b *battle) afterAttack(id actorID, independent float64) {
	b.resolveAttack(id, independent, false)
}

func (b *battle) resolveAttack(id actorID, independent float64, spent bool) {
	covered := max(1, b.attackTargets[id])
	b.attackTargets[id] = 0
	if b.team.withYao && b.applause(support) > 0 {
		y := &b.team.setup[support]
		multiplier := y.talent[0]
		if b.r.state.Ascended {
			multiplier *= 1 + y.ascension[0]
		}
		n := 1
		if spent {
			n++
		}
		e, j := max(b.elation(id), b.elation(support)), b.applause(id)
		for range n {
			b.hitWithElation(id, id, "附加", "大吉大利", multiplier, true, j, 1, independent, e)
		}
	}
	if multiplier := b.pearlNextAttack[id]; multiplier > 0 {
		b.pearlNextAttack[id] = 0
		b.hit(id, id, "附加", "真珠欢愉技·下一次攻击追加", multiplier, true, b.applause(id), covered, independent)
	}
}

func (b *battle) wolfIndependent() float64 {
	p := b.team.setup[wolf].enhanced
	return 1 + min(p[6], float64(b.r.state.Hidden/int(p[5])))*p[7]
}

func (b *battle) box(source string, forced, duringBasic bool) {
	box := b.r.PrepareWolfBox(forced)
	j := b.applause(wolf)
	independent := 1.0
	if forced {
		j = 99
	}
	if duringBasic {
		independent = b.wolfIndependent()
	}
	damage := b.hit(wolf, wolf, "盲盒", source, b.team.setup[wolf].q[2], true, j, 1, independent)
	branch, ratio := b.r.ResolveWolfBox(box)
	if ratio > 0 {
		b.log(wolf, "真实伤害", "超超超大剑", damage*ratio, true, false, false)
	}
	b.log(wolf, "盲盒结果", branch, 0, true, false, false)
	if !duringBasic || b.team.scenario.BoxCountsAsAttack {
		b.afterAttack(wolf, independent)
	}
}
