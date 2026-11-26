package collab

import (
	"fmt"
	"math"

	"hsractionsequence/internal/gamedata"
)

const memoryID = "8007"

type MemoryTrailblazer struct {
	Panel
	Speed         float64  `json:"speed"`
	BaseSpeed     float64  `json:"baseSpeed,omitempty"`
	MemSpeed      float64  `json:"memSpeed,omitempty"`
	InitialEnergy *float64 `json:"initialEnergy,omitempty"`
	EnergyRegen   float64  `json:"energyRegen,omitempty"`
	Rank          int      `json:"rank,omitempty"`
	Technique     bool     `json:"technique,omitempty"`
	Vonwacq       bool     `json:"vonwacq,omitempty"`
}

type memoryKit struct {
	MemoryTrailblazer
	start, cap, baseAttack, interval                                                    float64
	basic, skillCharge, ultimate, ultCharge, strong, strongMem, strongCharge, technique float64
	openingAdvance, summonCharge, tickEnergy, memCrit, turnCharge                       float64
	memoBounce, memoAOE, supportAdvance, supportCrit, echo                              float64
	techniqueDelay                                                                      float64
	memoBounceCount                                                                     int
	supportTurns, epicCap                                                               int
}

type memoryState struct {
	energy, next, charge, remainder float64
	present, savior                 bool
	support, epic                   int
	damageUntil                     [4]int
}

func loadMemory(data *gamedata.DamageMetadata, input *MemoryTrailblazer, ellenCap float64) (*memoryKit, error) {
	if input == nil {
		return nil, nil
	}
	m := *input
	if m.BaseSpeed == 0 {
		m.BaseSpeed = 103
	}
	validSpeed := func(value float64) bool { return value > 0 && value <= 1000 }
	if !validSpeed(m.Speed) || !validSpeed(m.BaseSpeed) || (m.MemSpeed != 0 && !validSpeed(m.MemSpeed)) ||
		!(m.EnergyRegen >= 0 && m.EnergyRegen <= 1) || m.Rank < 0 || m.Rank > 6 ||
		!(m.Attack > 0 && !math.IsInf(m.Attack, 0)) || !(m.CritDamage >= 0 && !math.IsInf(m.CritDamage, 0)) ||
		math.IsNaN(m.CritRate) || math.IsInf(m.CritRate, 0) || math.IsNaN(m.DamageBonus) || math.IsInf(m.DamageBonus, 0) {
		return nil, fmt.Errorf("invalid Remembrance Trailblazer panel")
	}
	c := data.Characters[memoryID]
	k := &memoryKit{MemoryTrailblazer: m, cap: float64(c.UltimateCost)}
	k.start = k.cap / 2
	if m.InitialEnergy != nil {
		k.start = *m.InitialEnergy
	}
	if !(k.cap > 0 && k.start >= 0 && k.start <= k.cap) {
		return nil, fmt.Errorf("invalid Remembrance Trailblazer energy")
	}
	stats := c.Stats["6"]
	k.baseAttack = stats.AttackBase + 79*stats.AttackAdd
	if m.BaseAttack != nil {
		k.baseAttack = *m.BaseAttack
	}
	if !(k.baseAttack > 0 && !math.IsInf(k.baseAttack, 0)) {
		return nil, fmt.Errorf("invalid Remembrance Trailblazer base attack")
	}
	for _, spec := range []struct {
		suffix string
		level  int
		assign func([]float64)
		count  int
	}{
		{"01", 6, func(p []float64) { k.basic = p[0] }, 1},
		{"02", 10, func(p []float64) { k.skillCharge = p[1] }, 2},
		{"03", 10, func(p []float64) { k.ultimate, k.ultCharge = p[0], p[1] }, 2},
		{"04", 10, func(p []float64) {
			k.tickEnergy = p[2]
			if m.MemSpeed == 0 {
				m.MemSpeed = p[0]
			}
		}, 3},
		{"08", 6, func(p []float64) { k.strong, k.strongMem, k.strongCharge = p[0], p[1], p[2] }, 3},
		{"07", 1, func(p []float64) { k.techniqueDelay, k.technique = p[1], p[2] }, 3},
	} {
		p, err := data.Skill(memoryID, spec.suffix, spec.level, spec.count)
		if err != nil {
			return nil, err
		}
		spec.assign(p)
	}
	for _, spec := range []struct {
		id     string
		count  int
		assign func([]float64)
	}{
		{"1800701", 3, func(p []float64) { k.memoBounce, k.memoAOE, k.memoBounceCount = p[0], p[2], int(p[1]) }},
		{"1800703", 2, func(p []float64) { k.memCrit = m.CritDamage*p[0] + p[1] }},
		{"1800705", 1, func(p []float64) { k.summonCharge = p[0] }},
		{"1800707", 3, func(p []float64) { k.echo, k.supportTurns, k.supportAdvance = p[0], int(p[1]), p[2] }},
	} {
		p, err := data.MemospriteSkill(memoryID, spec.id, 6, spec.count)
		if err != nil {
			return nil, err
		}
		spec.assign(p)
	}
	for _, spec := range []struct {
		suffix string
		count  int
		assign func([]float64)
	}{
		{"101", 2, func(p []float64) { k.openingAdvance = p[0]; k.summonCharge += p[1] }},
		{"102", 1, func(p []float64) { k.turnCharge = p[0] }},
		{"103", 4, func(p []float64) { k.echo += min(p[3], math.Floor(max(0, ellenCap-p[0])/p[1])*p[2]) }},
		{"501", 1, func(p []float64) { k.epicCap = int(p[0]) }},
	} {
		p, err := data.Trace(memoryID, spec.suffix, spec.count)
		if err != nil {
			return nil, err
		}
		spec.assign(p)
	}
	if m.Rank >= 1 {
		p := c.Ranks["1"].Parameters
		if len(p) == 0 {
			return nil, fmt.Errorf("missing Remembrance Trailblazer rank 1 parameters")
		}
		k.supportCrit = p[0]
	}
	if !validSpeed(m.MemSpeed) || !(k.tickEnergy > 0) {
		return nil, fmt.Errorf("invalid Mem speed or charge unit")
	}
	k.interval = 10000 / m.MemSpeed
	return k, nil
}

func (b *liveBattle) addMemCharge(amount float64) {
	if b.mem.present {
		b.mem.charge = min(1, b.mem.charge+amount)
	}
}

func (b *liveBattle) memReady() {
	if b.mem.present && b.mem.charge >= 1-1e-9 {
		b.mem.next = min(b.mem.next, b.av)
	}
}

func (b *liveBattle) memEnergy(restored float64) {
	if !b.mem.present || restored <= 0 {
		return
	}
	total := b.mem.remainder + restored
	ticks := math.Floor((total + 1e-9) / b.memory.tickEnergy)
	b.mem.remainder = max(0, total-ticks*b.memory.tickEnergy)
	b.addMemCharge(ticks * 0.01)
	b.memReady()
}

func (b *liveBattle) gainMemory(amount float64) {
	if b.memory == nil {
		return
	}
	before := b.mem.energy
	b.mem.energy = min(b.memory.cap, before+amount*(1+b.memory.EnergyRegen))
	b.memEnergy(b.mem.energy - before)
}

func (b *liveBattle) summonMem() bool {
	if b.mem.present {
		return false
	}
	b.mem.present = true
	b.mem.next = b.av + b.memory.interval
	b.addMemCharge(b.memory.summonCharge)
	return true
}

func (b *liveBattle) memoryAction(kind string) {
	m := b.memory
	targets := b.engine.kit.targets
	switch kind {
	case "memorySkill":
		if !b.summonMem() {
			b.addMemCharge(m.skillCharge)
		}
		b.mem.savior = b.equipment[3].hero
		if b.equipment[3].memoryCone {
			for actor, turn := range b.turns {
				b.mem.damageUntil[actor] = turn + 3
			}
		}
		b.gainMemory(30)
		b.memReady()
	case "memoryUltimate":
		b.mem.energy = 0
		b.summonMem()
		b.addMemCharge(m.ultCharge)
		b.mem.epic = min(m.epicCap, b.mem.epic+1)
		b.hit(3, "一起上吧，迷迷！", m.ultimate, m.ultimate, targets, false, 0)
		b.afterAttack(3, true, false, targets)
		b.gainMemory(5)
		b.memReady()
	case "memoryEnhanced":
		b.mem.epic--
		b.basicStart(3)
		b.hit(3, "明天，一同写下！·开拓者", m.strong, m.strong, targets, true, 0)
		b.hit(3, "明天，一同写下！·迷迷", m.strongMem, m.strongMem, targets, true, 0)
		b.afterAttack(3, true, true, targets)
		b.mem.savior = b.equipment[3].hero
		b.addMemCharge(m.strongCharge)
		b.gainMemory(30)
	case "memoryBasic":
		b.basicStart(3)
		b.hit(3, "包在我身上！", m.basic, 0, 1, true, 0)
		b.afterAttack(3, true, true, 1)
		b.mem.savior = b.mem.present && b.equipment[3].hero
		b.gainMemory(20)
	case "memoryTechnique":
		b.hit(3, "记忆如往日重现", m.technique, m.technique, targets, false, 0)
		b.afterAttack(3, false, false, targets)
	case "memAttack":
		b.bounce(3, "坏人！麻烦！·弹射", m.memoBounce, m.memoBounceCount, min(3, targets), false, 0)
		b.hit(3, "坏人！麻烦！·全体", m.memoAOE, m.memoAOE, targets, false, 0)
		b.afterAttack(3, false, false, targets)
		b.addMemCharge(m.turnCharge)
		b.gainMemory(10)
	}
}
