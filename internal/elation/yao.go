package elation

func (b *battle) yaoAction() {
	p := &b.team.setup[support]
	a := &b.actors[support]
	skill := "A"
	useSkill := !b.yaoField() && b.r.SpendSP()
	if !useSkill {
		b.r.GainSP(1)
	}
	b.energy(support, 30, false)
	if useSkill {
		skill = "E"
		b.yaoFieldUntil = a.turn + int(p.e[0]) - 1
		b.updateSpeeds()
	} else {
		b.hit(support, support, "A", "爻光普攻", p.a[0], false, b.applause(support), 1, 1)
		if adjacent := min(2, b.team.scenario.EnemyCount-1); adjacent > 0 {
			b.hit(support, support, "A", "爻光扩散", p.a[1], false, 0, adjacent, 1)
		}
		b.afterAttack(support, 1)
	}
	if b.yaoField() {
		b.r.EarnJokes(p.e[2])
	}
	b.log(support, skill, "爻光行动后", 0, true, false, false)
}

func (b *battle) yaoUltimate() {
	p := &b.team.setup[support]
	b.r.EarnJokes(p.q[0])
	// Eligible E2 basics from the new score settle before this extra moment.
	b.drainWolf()
	b.teamBuff("爻光终结技", buffPenetration, p.q[1], int(p.q[2]))
	b.log(support, "Q", "爻光终结技·额外阿哈时刻", 0, true, false, false)
	if b.policy.WolfUltBeforeAha && b.canUltimate(wolf) {
		b.ultimate(wolf)
	}
	counted := p.q[3]
	if p.Eidolon >= 1 {
		counted = p.rank[1][1]
	}
	b.aha(counted)
	if b.r.state.Ascended {
		b.energy(support, p.ascension[1], true)
		b.r.EarnJokes(p.ascension[3])
	}
}

func (b *battle) yaoElationSkill(j float64) {
	p := &b.team.setup[support]
	x := p.elation
	boost := 1.0
	if p.Eidolon >= 6 {
		boost += p.rank[6][1]
	}
	b.addBuff("凶星低语", system, buffVulnerability, x[2], int(x[3]))
	b.hit(support, support, "欢愉技", "凶星低语·全体", x[1]*boost, true, j, b.team.scenario.EnemyCount, 1)
	b.hit(support, support, "欢愉技", "凶星低语·弹射", x[4]*x[5]*boost, true, j, 1, 1)
	b.energy(support, 5, false)
	b.r.GainSP(1)
	b.afterAttack(support, 1)
}
