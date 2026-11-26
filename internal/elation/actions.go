package elation

import "strconv"

func (b *battle) normal(id actorID, extra, pearlExtra bool) {
	b.step()
	if b.err != nil {
		return
	}
	startRow := len(b.rows)
	temporaryIndex := -1
	var temporaryJokes, retainJokes, retainApplause float64
	if pearlExtra {
		p := &b.team.setup[pearl]
		scale := 1.0
		if p.Eidolon >= 2 {
			scale += p.rank[2][1]
		}
		if b.r.state.Ascended {
			retainApplause, retainJokes = p.ascension[1], p.ascension[2]
		}
		temporaryIndex = b.giveApplause(id, p.q[7]*scale)
		temporaryJokes = p.q[6] * scale
		b.r.EarnJokes(temporaryJokes)
	}
	b.turnStart(id, extra)
	if !extra {
		b.actors[id].actions++
	}
	b.normalActor, b.normalExtra = id, extra
	if !extra {
		b.ultimates()
	}
	if b.err != nil {
		return
	}
	switch id {
	case wolf:
		b.wolfAction(extra, pearlExtra)
	case support:
		if b.team.withYao {
			b.yaoAction()
		} else {
			b.fireAction()
		}
	case pearl:
		b.pearlAction()
	case star:
		b.starAction()
	}
	if pearlExtra {
		if temporaryIndex >= 0 {
			b.actors[id].applause[temporaryIndex].value *= retainApplause
		}
		b.r.SpendJokes(temporaryJokes * (1 - retainJokes))
		b.log(pearl, "额外回合结束", "真珠临时资源清理", 0, true, true, true)
	}
	for b.r.PendingSpends() > 0 {
		if b.r.NextSpendTrigger(b.applause(wolf) > 0) {
			b.box("消耗战技点触发", false, false)
		}
	}
	b.normalActor, b.normalExtra = system, false
	if !extra {
		b.expireApplause(id)
		b.actors[id].next = b.av + 10000/b.actors[id].speed
		if id == support && b.fireWindAdvance > 0 {
			b.advance(support, b.fireWindAdvance)
			b.fireWindAdvance = 0
		}
	}
	detail := "正常回合结算完成"
	if pearlExtra {
		detail = "真珠额外回合结算完成"
	} else if extra {
		detail = "E2额外回合结算完成"
	}
	b.log(id, "行动结算", detail, 0, true, extra, pearlExtra)
	if pearlExtra {
		for i := startRow; i < len(b.rows); i++ {
			b.rows[i].PearlExtra = true
		}
	}
	b.ultimates()
}

func (b *battle) wolfAction(extra, pearlExtra bool) {
	p := &b.team.setup[wolf]
	if b.r.state.Mode {
		x := p.enhanced
		previous := 0
		for _, cut := range [...]int{b.team.pauseCuts[0], b.team.pauseCuts[1], b.team.pauseCuts[2], 100} {
			hits := cut - previous
			detail := "弹射25段"
			if b.trace && hits != 25 {
				detail = "弹射" + strconv.Itoa(hits) + "段"
			}
			b.hit(wolf, wolf, "强化A", detail, x[0]*float64(hits)/x[2], true, b.applause(wolf), 1, b.wolfIndependent())
			if cut < 100 {
				b.box("强化普攻内置盲盒", false, true)
			}
			previous = cut
		}
		b.hit(wolf, wolf, "强化A", "最后一击", x[3], true, b.applause(wolf), 1, b.wolfIndependent())
		b.afterAttack(wolf, b.wolfIndependent())
		exit := b.r.finishWolfBasic()
		detail := "正常回合"
		if pearlExtra {
			detail = "真珠额外回合"
		} else if extra {
			detail = "E2额外回合"
		}
		b.log(wolf, "强化A结束", detail, 0, true, extra, pearlExtra)
		if exit {
			b.r.exitWolfMode()
			b.log(wolf, "退场", "保留20%隐藏分（去尾取整）", 0, true, extra, pearlExtra)
		}
		return
	}
	useE := b.r.SpendSP()
	skill, count, multiplier := "A", 1, p.a[0]
	if useE {
		skill, count, multiplier = "E", b.team.scenario.EnemyCount, p.e[0]
		b.r.EarnJokes(p.e[1])
	} else {
		b.r.GainSP(1)
	}
	b.hit(wolf, wolf, skill, "银狼普通技能", multiplier, false, 0, count, 1)
	if j := b.applause(wolf); j > 0 {
		b.hit(wolf, wolf, skill, "好活当赏·附加欢愉伤害", p.talent[2], true, j, count, 1)
	}
	b.resolveAttack(wolf, 1, useE)
	if !useE {
		b.r.WolfBasicForCone()
	}
}

func (b *battle) fireAction() {
	p := &b.team.setup[support]
	if b.r.state.SP+b.r.state.SparxieBooms <= 0 {
		b.r.GainSP(1)
		b.energy(support, 20, false)
		b.hit(support, support, "A", "火花普通普攻", p.a[0], false, b.applause(support), 1, 1)
		b.afterAttack(support, 1)
		return
	}
	var callback func(SparxieDraw)
	if b.trace || p.Eidolon >= 2 {
		callback = func(draw SparxieDraw) {
			if draw.UsedBoom && p.Eidolon >= 2 {
				b.addBuff("火花E2", support, buffCD, min(.4, b.buffValueNamed(support, "火花E2")+.1), 2)
			}
			if b.trace {
				detail := "小奖"
				if draw.Forced {
					detail = "大奖（保底）"
				} else if draw.Jackpot {
					detail = "大奖"
				}
				b.log(support, "互动", detail, 0, true, false, false)
			}
		}
	}
	result, err := b.r.SparxieRound(b.policy.SparxieJackpots, b.applause(support), callback)
	if err != nil {
		b.err = err
		return
	}
	b.energy(support, 40, false)
	draws := float64(result.Draws)
	splash := min(2, b.team.scenario.EnemyCount-1)
	j := b.applause(support)
	b.hit(support, support, "强化A", "火花强化普攻·主目标", p.enhanced[0]+draws*p.interaction[3], false, j, 1, 1)
	if splash > 0 {
		b.hit(support, support, "强化A", "火花强化普攻·扩散", p.enhanced[1]+draws*p.interaction[4], false, 0, splash, 1)
	}
	if j > 0 {
		b.hit(support, support, "强化A", "火花好活·主目标", p.talent[2], true, j, 1, 1)
		if splash > 0 {
			b.hit(support, support, "强化A", "火花好活·扩散", p.talent[3], true, j, splash, 1)
		}
		b.hit(support, support, "强化A", "火花互动·随机欢愉伤害", p.talent[0]*draws, true, j, 1, 1)
	}
	b.afterAttack(support, 1)
}

func (b *battle) buffValueNamed(id actorID, name string) float64 {
	for _, x := range b.buffs {
		if x.target == id && x.name == name && b.active(x) {
			return x.value
		}
	}
	return 0
}

func (b *battle) pearlAction() {
	p := &b.team.setup[pearl]
	a := &b.actors[pearl]
	if (a.actions-1)%b.policy.PearlSkillEvery == 0 && b.r.SpendSP() {
		b.energy(pearl, 30, false)
		b.gainPearl(p.e[0])
		b.pearlHeal()
		b.log(pearl, "E", "真珠战技·非攻击", 0, true, false, false)
		return
	}
	b.r.GainSP(1)
	if b.pearlCharges <= 0 || b.blueprint == system {
		b.energy(pearl, 20, false)
		b.hit(pearl, pearl, "A", "真珠普通普攻·防御力伤害", p.a[0], false, b.applause(pearl), 1, 1)
		b.afterAttack(pearl, 1)
		return
	}
	b.energy(pearl, 30, false)
	n := b.team.scenario.EnemyCount
	b.hit(pearl, pearl, "强化A", "真珠强化普攻·防御力全体伤害", p.enhanced[0], false, 0, n, 1)
	j := b.applause(pearl)
	if j > 0 {
		b.hit(pearl, pearl, "强化A", "真珠强化普攻·自身好活欢愉", p.enhanced[4], true, j, n, 1)
	}
	if b.policy.BlueprintApplause {
		j = b.applause(b.blueprint)
	}
	copy := p.q[1]
	if p.Eidolon >= 6 {
		copy += p.rank[6][1]
	}
	b.hit(b.blueprint, pearl, "复制", "真珠强化普攻·底本属性冰欢愉", copy, true, j, n, 1)
	b.pearlHeal()
	b.afterAttack(pearl, 1)
	b.pearlCharges--
	b.log(pearl, "强化A结束", "真珠深度学习消耗1充能", 0, true, false, false)
	if b.pearlCharges == 0 {
		b.blueprint = system
	}
}

func (b *battle) starAction() {
	p := &b.team.setup[star]
	a := &b.actors[star]
	if (a.actions-1)%b.policy.StarSkillEvery == 0 && b.r.SpendSP() {
		b.envoy = b.policy.envoy
		b.equipmentBuffs(star, b.envoy, false)
		if p.LightCone == 23065 && a.turn >= b.starConeReady {
			b.starConeReady = a.turn + int(p.cone[2])
			b.r.EarnJokes(p.cone[1])
			b.starConeDefense = p.cone[3]
		}
		b.log(star, "E", "指定令使并发动追加攻击", 0, true, false, false)
		b.hit(star, star, "Z", "虚照E·追加攻击", p.e[1], true, b.applause(star), b.team.scenario.EnemyCount, 1)
		b.hit(b.envoy, b.envoy, "协同", "令使额外欢愉伤害（不视为攻击）", p.t1[0], true, b.applause(b.envoy), 1, 1)
		b.r.GainSP(int(p.t1[2]))
	} else {
		b.r.GainSP(1)
		b.hit(star, star, "A", "虚照普攻·欢愉伤害", p.a[0], true, b.applause(star), 1, 1)
	}
	b.afterAttack(star, 1)
	b.gainWill(1)
}
