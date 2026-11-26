package phainon

import "fmt"

type Energy struct {
	Current      float64 `json:"current"`
	Maximum      float64 `json:"maximum"`
	Regeneration float64 `json:"regeneration"`
}

type EnergyEvent struct {
	Actor  string  `json:"actor"`
	Source string  `json:"source"`
	Base   float64 `json:"base"`
	Amount float64 `json:"amount"`
	Fixed  bool    `json:"fixed"`
}

type Merit struct {
	Target    string `json:"target,omitempty"`
	Charges   int    `json:"charges"`
	Crowned   bool   `json:"crowned"`
	ExtraHits int    `json:"extraHits"`
}

type buffID int

const (
	healing buffID = iota
	targetTalent
	captain
	eidolon1
	dawn
	bronyaTechnique
	bronyaE
	bronyaQ
	bronyaCone
	sparkleE
	sparkleQ
	pastSelf
	buffCount = pastSelf + buffID(enemy)
)

var buffNames = [buffCount]string{"行迹·治疗增伤", "此身为炬·暴伤", "船长·助力", "1魂·暴伤", "烈阳", "布洛妮娅秘技", "作战再部署", "布洛妮娅终结技", "但战斗还未结束", "梦游鱼·人造花", "谜诡", "镜中故我", "镜中故我", "镜中故我", "镜中故我"}

type buff struct {
	expiry          int
	atk, cd, damage float64
}

type battle struct {
	team                                                          *Team
	energy                                                        [enemy]Energy
	energyEvents                                                  []EnergyEvent
	rows                                                          []Row
	trace                                                         bool
	total                                                         float64
	issue                                                         string
	minCrit                                                       float64
	minCritActor, minCritSkill                                    string
	owner, pendingCone, meritTarget                               slot
	domain, robinActive, meritQUsed                               bool
	turns                                                         [enemy]int
	buffs                                                         [buffCount]buff
	seeds, overflow, ruin, sp, selfStacks, helps                  int
	sparkleStacks, sparkleExpiry, spOverflow                      int
	priestStacks, priestExpiry, robinSkillExpiry                  int
	merits, meritHits, songStacks, cerydraExpiry, bronyaUltimates int
}

func (t *Team) start(trace bool) battle {
	b := battle{team: t, trace: trace, owner: noActor, pendingCone: noActor, meritTarget: noActor, minCrit: 1,
		seeds: int(t.actors[white].t1[1]), sp: t.initialSP, selfStacks: 1, sparkleExpiry: 2, priestExpiry: -1, robinSkillExpiry: -1, cerydraExpiry: -1}
	if !t.ceria {
		b.sparkleStacks = t.config.InitialSparkleStacks
	}
	for i := range b.buffs {
		b.buffs[i].expiry = -1
	}
	for id := bronya; id < enemy; id++ {
		p := &t.actors[id]
		energy := p.cap / 2
		if p.InitialEnergy != nil {
			energy = *p.InitialEnergy
		}
		b.energy[id] = Energy{Current: energy, Maximum: p.cap, Regeneration: 1 + p.EnergyRegen}
	}
	return b
}

func (b *battle) active(id buffID) bool { return b.buffs[id].expiry >= b.turns[white] }

func (b *battle) add(id buffID, duration int, atk, cd, damage float64) {
	b.buffs[id] = buff{b.turns[white] + duration, atk, cd, damage}
}

func (b *battle) warn(action Action, text string) {
	if b.issue == "" {
		b.issue = fmt.Sprintf("%s at %.6g AV: %s", action.Key, action.AV, text)
	}
}

func (b *battle) gain(id slot, amount float64, fixed bool, source string) {
	if id < bronya || id >= enemy {
		return
	}
	e := &b.energy[id]
	actual := amount
	if !fixed {
		actual *= e.Regeneration
	}
	e.Current = min(e.Maximum, max(0, e.Current+actual))
	if b.trace {
		b.energyEvents = append(b.energyEvents, EnergyEvent{Actor: b.team.cid(id), Source: source, Base: amount, Amount: actual, Fixed: fixed})
	}
}

func (b *battle) attackEnergy() {
	b.gain(robin, 2, false, "知更鸟天赋·攻击回能")
	p := &b.team.actors[flex]
	if b.team.ceria && p.LightCone == 23026 && b.songStacks < int(p.cone[1]) {
		b.songStacks++
		b.energy[flex].Regeneration += p.cone[0]
	}
}

func (b *battle) moveEnergy(id slot, a Action) {
	p := &b.team.actors[id]
	index := 0
	switch a.Skill {
	case "Q":
		e := &b.energy[id]
		if e.Current+1e-7 < e.Maximum {
			b.warn(a, fmt.Sprintf("能量不足（%.3f/%.3f）", e.Current, e.Maximum))
		}
		b.gain(id, -e.Maximum, true, "终结技消耗")
		index = 2
	case "E":
		index = 1
	}
	b.gain(id, p.energies[index], false, a.Skill+"基础回能")
	if id == flex && !b.team.ceria && a.Skill == "A" {
		b.gain(id, 10, false, "花火·岁时记")
	}
	if id == robin && a.Skill == "E" {
		b.gain(id, 5, false, "知更鸟·模进乐段")
	}
}

func (b *battle) gainTarget() {
	b.seeds = min(15, b.seeds+1)
	b.helps = min(2, b.helps+1)
	p := b.team.actors[white].talent
	b.add(targetTalent, int(p[1]), 0, p[0], 0)
}

func (b *battle) spend(a Action, id slot) {
	if b.sp == 0 {
		b.warn(a, "战技点不足")
	} else {
		b.sp--
	}
	if b.team.ceria {
		return
	}
	f := &b.team.actors[flex]
	tick := b.turns[white]
	if f.Enhanced {
		tick = b.turns[flex]
	}
	if b.sparkleExpiry < tick {
		b.sparkleStacks = 0
	}
	b.sparkleStacks = min(3, b.sparkleStacks+1)
	b.sparkleExpiry = tick + 2
	if f.Enhanced && id == white && b.active(sparkleE) {
		b.gain(flex, f.t1[1], false, "花火·岁时记耗点回能")
	}
}

func (b *battle) assignMerit(id slot) {
	if id != b.meritTarget {
		b.merits = 0
		b.meritTarget = id
	}
}

func (b *battle) gainMerit(n int) { b.merits = min(int(b.team.actors[flex].e[2]), b.merits+n) }
func (b *battle) crowned() bool   { return b.team.ceria && b.merits >= int(b.team.actors[flex].e[3]) }

func (b *battle) cerydraSkill(id slot) {
	p := &b.team.actors[flex]
	b.assignMerit(id)
	b.gainMerit(int(p.e[1]))
	if id == white {
		b.gainTarget()
	}
	if p.Eidolon >= 1 {
		b.gain(id, p.ranks[1][2], false, "刻律德菈1魂·战技回能")
	}
}

func (b *battle) merit() *Merit {
	if !b.team.ceria {
		return nil
	}
	return &Merit{Target: b.team.cid(b.meritTarget), Charges: b.merits, Crowned: b.crowned(), ExtraHits: b.meritHits}
}

func (b *battle) enterDomain(a Action) {
	p := &b.team.actors[white]
	cost := int(p.q[1])
	if b.seeds < cost {
		b.warn(a, fmt.Sprintf("火种不足（%d/%d）", b.seeds, cost))
	}
	b.overflow = min(int(p.talent[2]), max(0, b.seeds-cost))
	b.seeds, b.domain = 0, true
	if p.Sets[126] >= 4 && b.helps == 2 {
		b.helps = 0
		b.add(captain, 1, .48, 0, 0)
	}
	if p.Eidolon >= 1 {
		b.add(eidolon1, int(p.ranks[1][2]), 0, p.ranks[1][1], 0)
	}
	if p.LightCone == 23044 {
		b.add(dawn, 0, 0, 0, p.cone[2])
	}
	b.ruin = min(7, b.ruin+int(b.team.domainTalent[0]))
	if b.owner == white {
		for i := range b.buffs {
			if b.active(buffID(i)) {
				b.buffs[i].expiry++
			}
		}
	}
}

func (b *battle) begin(id slot) {
	if b.domain {
		return
	}
	if b.owner == white {
		for i := range b.buffs {
			if b.buffs[i].expiry <= b.turns[white] {
				b.buffs[i].expiry = -1
			}
		}
		if b.priestExpiry <= b.turns[white] {
			b.priestExpiry = -1
		}
		if !b.team.actors[flex].Enhanced && b.sparkleExpiry <= b.turns[white] {
			b.sparkleExpiry = -1
		}
	}
	b.owner = id
	if id < enemy {
		b.turns[id]++
	}
	if id == white {
		b.buffs[dawn].expiry = -1
	}
	if id == robin {
		b.robinActive = false
	}
	if b.pendingCone != noActor && id < enemy && id != b.pendingCone {
		if id == white {
			b.add(bronyaCone, 0, 0, 0, b.team.actors[b.pendingCone].cone[1])
		}
		b.pendingCone = noActor
	}
}

func (b *battle) open() {
	w, f, r, duck := &b.team.actors[white], &b.team.actors[flex], &b.team.actors[robin], &b.team.actors[bronya]
	for id := bronya; id < enemy; id++ {
		if w.Technique {
			b.gain(id, w.technique[2], false, "白厄秘技")
		}
	}
	for _, p := range b.team.actors {
		if p.LightCone == 23019 {
			for id := bronya; id < enemy; id++ {
				b.gain(id, p.cone[4], false, "镜中故我·开场")
			}
			break
		}
	}
	if !b.team.ceria && f.Technique && f.Enhanced {
		b.gain(flex, f.technique[1], false, "花火强化秘技")
	}
	if r.Technique {
		b.gain(robin, 5, false, "知更鸟秘技")
	}
	if b.team.config.HealingTrace {
		b.add(healing, int(w.t2[1]), 0, 0, w.t2[0])
	}
	if duck.Technique {
		b.add(bronyaTechnique, int(duck.technique[1]), duck.technique[0], 0, 0)
	}
	if f.Technique {
		if b.team.ceria {
			b.gain(flex, 30, false, "刻律德菈·秘技自动战技")
			target := white
			if b.team.config.MeritTarget != "" {
				target = b.team.actor(b.team.config.MeritTarget)
			}
			b.cerydraSkill(target)
		} else {
			b.sp = min(b.team.spCap, b.sp+int(f.technique[0]))
		}
	}
	if w.Technique {
		b.ruin = int(w.technique[1])
		b.sp = min(b.team.spCap, b.sp+int(w.technique[3]))
		b.whiteHit(Action{Key: "phainon-technique", Actor: b.team.cid(white), Skill: "秘技"}, "秘技·每波次开场伤害（首波）", b.uniform(w.technique[0]), false)
	}
}
