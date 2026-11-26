package elation

import "fmt"

func (b *battle) ultimate(id actorID) {
	b.step()
	if b.err != nil {
		return
	}
	p, a := &b.team.setup[id], &b.actors[id]
	n := b.team.scenario.EnemyCount
	if b.token == id {
		b.token = system
		b.energy(pearl, b.team.setup[pearl].t3[0], true)
	}
	if id == star {
		b.gainWill(-8)
		b.universe = int(p.q[5])
		b.r.SetAscended(true)
		b.healingClaimed = false
	}
	if (id == pearl || id == support && b.team.withYao) && p.LightCone == 23054 {
		a.seerUntil = a.turn + int(p.cone[3])
	}
	b.energy(id, -p.maximum, true)
	b.energy(id, 5, false)
	switch id {
	case pearl:
		b.blueprint, b.token, b.pearlCharges = b.policy.blueprint, b.policy.blueprint, int(p.q[0])
		b.gainPearl(p.q[2])
		b.equipmentBuffs(pearl, b.blueprint, true)
		if p.set(110, 4) {
			b.advance(pearl, .25)
		}
		b.advance(b.blueprint, .3)
		if p.Eidolon >= 2 {
			for id := wolf; id < actorCount; id++ {
				if id != pearl && id != b.blueprint {
					b.advance(id, .3)
				}
			}
		}
		b.enqueuePearl()
		b.updateSpeeds()
		b.log(pearl, "Q", "真珠Q·深度学习与行动提前", 0, true, false, false)
	case star:
		advance := p.q[4]
		if p.Eidolon >= 6 && !b.starE6Used {
			b.starE6Used = true
			advance = p.rank[6][2]
			b.r.EarnJokes(p.rank[6][1])
		}
		b.nextAha = max(b.av, b.nextAha-10000*advance/b.ahaSpeed())
		b.hit(star, star, "Q", "虚照Q·全体欢愉", p.q[1], true, b.applause(star), n, 1)
		b.hit(star, star, "Q", "虚照Q·随机弹射", p.q[2]*p.q[3], true, b.applause(star), 1, 1)
		b.afterAttack(star, 1)
	case wolf:
		for i, x := range b.buffs {
			if x.target == wolf && b.active(x) {
				b.buffs[i].until++
			}
		}
		for i, x := range a.applause {
			if x.until >= a.turn {
				a.applause[i].until++
			}
		}
		b.r.StartWolfUltimate()
		b.log(wolf, "Q", "隐藏分达标·进入无敌玩家", 0, true, false, false)
		b.drainWolf()
		if b.normalActor != wolf {
			a.next = b.av
		}
	case support:
		if b.team.withYao {
			b.yaoUltimate()
			break
		}
		b.r.SparxieUltimateResources()
		if p.Eidolon >= 4 {
			e := p.rank[4]
			b.addBuff("火花E4", support, buffElation, e[1], int(e[2]))
		}
		b.hit(support, support, "Q", "火花终结技·常规伤害", p.q[1]+p.q[2]*b.elation(support), false, 0, n, 1)
		if j := b.applause(support); j > 0 {
			b.hit(support, support, "Q", "火花终结技·好活欢愉伤害", p.talent[1], true, j, n, 1)
		}
		b.afterAttack(support, 1)
		if p.set(110, 4) {
			if b.normalActor == support && !b.normalExtra {
				b.fireWindAdvance += .25
			} else {
				b.advance(support, .25)
			}
		}
	}
	b.log(id, "Q结算", "终结技结算完成", 0, true, false, false)
}

func (b *battle) aha(fixed float64) {
	counted := fixed
	if fixed < 0 {
		counted = float64(b.r.state.Jokes)
	}
	counted = floorPositive(counted)
	wasInAha, previous := b.inAha, b.momentDamage
	b.inAha, b.momentDamage = true, 0
	if b.trace {
		kind := "常规"
		if fixed >= 0 {
			kind = "额外"
		}
		b.log(system, "阿哈时刻", fmt.Sprintf("%s时刻，计入%d笑点", kind, int(counted)), 0, true, false, false)
	}
	order := [...]actorID{pearl, support, wolf, star}
	if b.team.scenario.ApplauseBeforeSkills {
		for _, id := range order {
			b.giveApplause(id, counted)
		}
	}
	for _, id := range order {
		b.elationSkill(id, counted)
	}
	if !b.team.scenario.ApplauseBeforeSkills {
		for _, id := range order {
			b.giveApplause(id, counted)
		}
	}
	consumed := 0
	if fixed < 0 {
		consumed = b.r.SpendJokes(float64(b.r.state.Jokes))
	}
	b.log(system, "阿哈时刻结束", "发放好活当赏，随后消耗笑点", 0, true, false, false)
	b.fortyClaimed = false
	if fixed < 0 && b.r.state.Ascended {
		b.r.EarnJokes(float64(consumed) * b.team.setup[star].ascension[0])
	}
	b.checkForty()
	b.inAha, b.momentDamage = wasInAha, previous
	if !b.team.withYao {
		if b.r.SparxieAfterAha() {
			b.extras = append(b.extras, extraTurn{actor: support})
		}
		b.log(support, "阿哈后结算", "火花星魂资源与额外回合入队", 0, true, false, false)
	}
	b.log(star, "阿哈后结算", "愿力、爽点回收与升格资源结算", 0, true, false, false)
}

func (b *battle) elationSkill(id actorID, j float64) {
	p := &b.team.setup[id]
	n := b.team.scenario.EnemyCount
	if p.set(130, 4) {
		b.foreteller = true
	}
	if p.LightCone == 23058 {
		b.addBuff("邂逅于下一个花季", system, buffVulnerability, p.cone[1], int(p.cone[2]))
	}
	if p.LightCone == 21064 {
		b.addBuff("菇菇嘎嘎"+p.CID, system, buffElationVulnerability, p.cone[1], int(p.cone[2]))
	}
	switch id {
	case pearl:
		multiplier := p.elation[3]
		if p.Eidolon >= 4 {
			multiplier *= 1 + p.rank[4][0]
		}
		for i := range b.pearlNextAttack {
			b.pearlNextAttack[i] = multiplier
		}
		b.energy(pearl, 5, false)
		if p.LightCone == 23055 {
			b.addBuff("献给明日的色彩", system, buffVulnerability, p.cone[3], int(p.cone[2]))
			b.energy(pearl, p.cone[1], true)
			b.pearlHeal()
		}
		b.log(pearl, "欢愉技", "真珠欢愉技·全队下一次攻击追加", 0, true, false, false)
	case support:
		if b.team.withYao {
			b.yaoElationSkill(j)
			break
		}
		x := p.elation
		bounces, boost := x[2], 1.0
		if p.Eidolon >= 6 {
			bounces = min(p.rank[6][1], bounces+floorPositive(j/p.rank[6][0]))
		}
		if b.r.state.Ascended {
			boost += p.ascension[4]
		}
		b.hit(support, support, "欢愉技", "火花欢愉技·全体", x[1]*boost, true, j, n, 1)
		b.hit(support, support, "欢愉技", "火花欢愉技·弹射", x[0]*bounces*boost, true, j, 1, 1)
		b.energy(support, 5, false)
		b.r.SparxieElationResources()
		b.afterAttack(support, 1)
	case wolf:
		b.r.WolfElationResources(j)
		if b.r.state.Mode {
			if p.Eidolon >= 4 {
				j *= 1 + p.rank[4][0]
			}
			b.hit(wolf, wolf, "欢愉技", "强化欢愉技", p.elation2[0]*p.elation2[1], true, j, 1, 1)
			b.r.ResetWolfBoxChance()
			b.afterAttack(wolf, 1)
		} else {
			b.log(wolf, "欢愉技", "普通欢愉技·隐藏分+15", 0, true, false, false)
		}
	case star:
		b.hit(star, star, "欢愉技", "虚照欢愉技·全体", p.elation[0], true, j, n, 1)
		b.gainWill(1)
		b.afterAttack(star, 1)
		ratio := p.elation[1]
		if p.Eidolon >= 4 {
			ratio *= 1 + p.rank[4][1]
		}
		if b.momentDamage > 0 {
			b.log(star, "欢愉技真伤", "本次阿哈非真实伤害总和的真实伤害", b.momentDamage*ratio, true, false, false)
		}
	}
}
