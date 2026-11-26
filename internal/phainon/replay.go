package phainon

import (
	"fmt"
	"math"
)

type Result struct {
	Total       float64 `json:"total"`
	DamageMode  string  `json:"damageMode"`
	Rows        []Row   `json:"rows"`
	MinCritRate float64 `json:"minCritRate"`
}

type RejectedAxis struct{ Reason string }

func (r *RejectedAxis) Error() string { return r.Reason }

func (t *Team) Replay(actions []Action, allowExpected, trace bool) (Result, error) {
	if len(actions) == 0 || len(actions) > 10000 {
		return Result{}, fmt.Errorf("require 1–10000 Phainon actions")
	}
	keys := make(map[string]int, len(actions))
	for i, a := range actions {
		_, dup := keys[a.Key]
		if dup || a.Key == "" || !finite(a.AV) || a.AV < 0 || i > 0 && a.AV < actions[i-1].AV-1e-7 || a.Turn < 0 {
			return Result{}, fmt.Errorf("invalid key, order or turn at action %d", i+1)
		}
		id := t.actor(a.Actor)
		if id == noActor || a.Domain && id != white || a.Final && (!a.Domain || a.Skill != "Q" || a.Turn < 1 || a.Turn > 8) || a.Ruin != nil && (!a.Domain || *a.Ruin < 0 || *a.Ruin > 7) || a.CounterStacks != nil && (*a.CounterStacks < 0 || *a.CounterStacks > 100) || a.TargetIndex != nil && (*a.TargetIndex < 0 || *a.TargetIndex >= t.config.EnemyCount) || (a.Target != "" && t.actor(a.Target) >= enemy) {
			return Result{}, fmt.Errorf("invalid actor, target or domain action %q", a.Key)
		}
		switch {
		case id == enemy:
			if a.Skill != "" && a.Skill != "群攻" {
				return Result{}, fmt.Errorf("enemy action %q must be a group attack", a.Key)
			}
		case a.Domain:
			if a.Skill != "" && a.Skill != "A" && a.Skill != "E" && a.Skill != "W" && a.Skill != "EA" && a.Skill != "EW" && !a.Final {
				return Result{}, fmt.Errorf("invalid domain skill %q", a.Skill)
			}
		default:
			if a.Skill != "" && a.Skill != "A" && a.Skill != "E" && a.Skill != "Q" {
				return Result{}, fmt.Errorf("invalid Phainon skill %q", a.Skill)
			}
		}
		keys[a.Key] = i
	}
	b := t.start(trace)
	b.open()
	// A before-Q and its parent share one turn-start tick.
	begun := make([]bool, len(actions))
	for i, a := range actions {
		if a.AV > t.config.Limit+1e-7 {
			break
		}
		parentIndex := i
		if a.Before != "" {
			j, ok := keys[a.Before]
			if !ok || j <= i || math.Abs(actions[j].AV-a.AV) > 1e-7 || a.Skill != "Q" || a.Domain || actions[j].Turn <= 0 || actions[j].Domain {
				return Result{}, fmt.Errorf("invalid before-Q parent for %q", a.Key)
			}
			parentIndex = j
		}
		parent := actions[parentIndex]
		if parent.Turn > 0 && !parent.Domain && !begun[parentIndex] && !b.domain {
			b.begin(t.actor(parent.Actor))
			begun[parentIndex] = true
		}
		b.act(a, t.actor(a.Actor))
		if b.issue != "" {
			return Result{}, &RejectedAxis{Reason: b.issue}
		}
	}
	result := Result{Total: b.total, Rows: b.rows, MinCritRate: b.minCrit, DamageMode: "deterministic"}
	if allowExpected {
		result.DamageMode = "expected"
	} else if b.minCrit < 1-1e-12 {
		return Result{}, &RejectedAxis{Reason: fmt.Sprintf("%s %s reaches %.4f%% effective crit; deterministic comparison requires 100%%", b.minCritActor, b.minCritSkill, 100*b.minCrit)}
	}
	return result, nil
}

func (b *battle) act(a Action, id slot) {
	if id == enemy {
		b.owner = enemy
		if !b.domain {
			b.seeds = min(15, b.seeds+1)
			for id := bronya; id < enemy; id++ {
				b.gain(id, 10, false, "敌方群攻·受击")
			}
			b.stateRow(a, "敌方群攻·火种+1")
		} else {
			b.stateRow(a, "敌方群攻·境界内不获得火种")
		}
		return
	}
	if b.domain && !a.Domain {
		b.warn(a, "境界内只可施放白厄的境界技能")
		return
	}
	if a.Skill == "" {
		return
	}
	if id != white {
		b.support(a, id)
	} else {
		b.phainon(a)
	}
	if !a.Domain && a.Turn > 0 && b.team.actors[flex].Enhanced && b.spOverflow > 0 {
		refill := min(b.team.spCap-b.sp, b.spOverflow)
		b.sp += refill
		b.spOverflow -= refill
	}
}

func (b *battle) support(a Action, id slot) {
	p := &b.team.actors[id]
	if id == robin && b.robinActive && a.Turn == 0 {
		b.warn(a, "知更鸟协奏期间不能再次施放技能")
		return
	}
	if id == flex && b.team.ceria && a.Skill == "Q" && p.LightCone == 23026 {
		b.energy[id].Regeneration -= float64(b.songStacks) * p.cone[0]
		b.songStacks = 0
		b.cerydraExpiry = b.turns[flex] + int(p.cone[4])
	}
	b.moveEnergy(id, a)
	target := white
	if a.Target != "" {
		target = b.team.actor(a.Target)
	} else if a.NoSkillTarget {
		target = noActor
	}
	switch a.Skill {
	case "E":
		b.spend(a, id)
		switch id {
		case bronya:
			if target == white {
				b.gainTarget()
				b.add(bronyaE, int(p.e[2]), 0, 0, p.e[0])
				if p.Sets[121] >= 4 {
					if b.priestExpiry < b.turns[white] {
						b.priestStacks = 0
					}
					b.priestStacks = min(2, b.priestStacks+1)
					b.priestExpiry = b.turns[white] + 2
				}
			}
		case flex:
			if b.team.ceria {
				if target >= enemy {
					b.warn(a, "未设置刻律德菈军功目标")
				} else {
					b.cerydraSkill(target)
				}
			} else if target == white {
				b.gainTarget()
				b.add(sparkleE, int(p.e[2]), 0, (p.CritDamage+b.teamCritDamage())*p.e[0]+p.e[1], 0)
			}
		case robin:
			b.robinSkillExpiry = b.turns[robin] + int(p.e[1]) - 1
		}
		if p.LightCone == 23003 {
			b.pendingCone = id
		}
	case "Q":
		switch id {
		case bronya:
			b.gainTarget()
			b.add(bronyaQ, int(p.q[3]), p.q[0], (p.CritDamage+b.team.actors[robin].talent[0])*p.q[1]+p.q[2], 0)
			b.bronyaUltimates++
			if p.LightCone == 23003 && b.bronyaUltimates%2 == 1 {
				b.sp = min(b.team.spCap, b.sp+1)
			}
		case flex:
			if b.team.ceria {
				if b.meritTarget == noActor {
					b.assignMerit(white)
				}
				b.gainMerit(int(p.q[1]))
				b.meritHits = 0
				b.attackEnergy()
			} else {
				b.gainTarget()
				duration := p.q[0]
				if p.Enhanced {
					duration = p.q[3]
					b.spOverflow = min(int(p.q[4]), b.spOverflow+max(0, b.sp+int(p.q[1])-b.team.spCap))
				}
				b.sp = min(b.team.spCap, b.sp+int(p.q[1]))
				b.add(sparkleQ, int(duration), 0, 0, 0)
			}
		case robin:
			b.robinActive = true
		}
		if p.LightCone == 23019 {
			b.add(pastSelf+buffID(id), int(p.cone[2]), 0, 0, p.cone[1])
			if p.BreakEffect >= p.cone[3] {
				b.sp = min(b.team.spCap, b.sp+1)
			}
		}
	case "A":
		b.sp = min(b.team.spCap, b.sp+1)
		b.attackEnergy()
	}
	if id == flex && b.team.ceria && !a.DisableDamage && (a.Skill == "A" || a.Skill == "Q") {
		x, n, label := p.a[0], 1, "刻律德菈普攻"
		if a.Skill == "Q" {
			x, n, label = p.q[0], b.team.config.EnemyCount, "刻律德菈终结技"
			if p.Eidolon >= 4 {
				x += p.ranks[4][0]
			}
		}
		atk := b.cerydraAttack()
		b.record(a, label, b.uniform(x), n, atk, b.cerydraFactors(atk), b.whiteLabels())
	} else {
		b.stateRow(a, b.team.cid(id)+a.Skill+"后增益")
	}
}

func (b *battle) phainon(a Action) {
	w := &b.team.actors[white]
	target := b.team.targetIndex
	if a.TargetIndex != nil {
		target = *a.TargetIndex
	}
	hit := func(a Action, detail string, mult hitTargets) {
		if a.DisableDamage {
			mult = hitTargets{}
		}
		b.whiteHit(a, detail, mult, false)
	}
	if !a.Domain {
		switch a.Skill {
		case "Q":
			if b.meritTarget == white && !b.meritQUsed && b.merits < int(b.team.actors[flex].e[2]) {
				b.gainMerit(1)
				b.meritQUsed = true
			}
			b.enterDomain(a)
			b.stateRow(a, "终结技·展开境界（此时无直接伤害）")
		case "E":
			b.spend(a, white)
			b.seeds = min(15, b.seeds+int(w.e[2]))
			hit(a, "普通战技", b.blast(target, w.e[0], w.e[1]))
		case "A":
			b.sp = min(b.team.spCap, b.sp+1)
			hit(a, "普通普攻", b.blast(target, w.a[0], 0))
		}
		return
	}
	if !b.domain {
		b.warn(a, "需要先施放白厄终结技")
		return
	}
	if a.Ruin != nil {
		b.ruin = *a.Ruin
	}
	n := b.team.config.EnemyCount
	if a.Final {
		remaining := max(0, int(w.q[3])-a.Turn)
		x := w.q[0] * max(0, 1-float64(remaining)*b.team.domainTalent[2])
		index := len(b.rows)
		hit(a, "最后一击", b.uniform(x/float64(n)))
		b.domain = false
		b.selfStacks = min(int(w.t3[1]), b.selfStacks+1)
		b.seeds = min(15, b.overflow+int(w.t1[0]))
		b.overflow = 0
		for i := index; i < len(b.rows); i++ {
			b.rows[i].Seeds, b.rows[i].SeedOverflow = b.seeds, 0
		}
		return
	}
	if a.Skill == "E" || a.Skill == "EA" || a.Skill == "EW" {
		p := b.team.meteor
		spent := min(b.ruin, int(p[3]))
		if spent == 0 {
			b.warn(a, "毁伤为0")
			return
		}
		b.ruin -= spent
		x := float64(spent) * p[2] * p[1]
		full := spent == int(p[3])
		if full {
			x += p[0]
		}
		combined := len(a.Skill) == 2
		eligible := w.Eidolon >= 2 && full
		if combined != eligible {
			b.warn(a, "EA/EW 必须由2魂消耗4毁伤的战技触发")
			return
		}
		meteor := a
		meteor.Skill = "E"
		if combined {
			meteor.Key += "-damage-E"
		}
		hit(meteor, fmt.Sprintf("死星天裁·消耗%d毁伤", spent), b.uniform(x/float64(n)))
		if !combined {
			return
		}
		a.Skill = a.Skill[1:]
		a.Key += "-damage-extra-" + a.Skill
	}
	if a.Skill == "A" {
		p := b.team.attack
		b.ruin = min(7, b.ruin+int(p[2]))
		hit(a, "创生·强化普攻", b.blast(target, p[0], p[1]))
	} else {
		p := b.team.counter
		stacks := n + 1
		if a.CounterStacks != nil {
			stacks = *a.CounterStacks
		}
		b.ruin = min(7, b.ruin+n)
		x := (p[0] + p[2]*p[3]/float64(n)) * (1 + float64(stacks)*p[4])
		hit(a, fmt.Sprintf("弑魂焚诏·反击%d层", stacks), b.uniform(x))
	}
}
