package collab

import (
	"fmt"
	"math"

	"hsractionsequence/internal/combat"
	"hsractionsequence/internal/gamedata"
)

type liveSkill struct {
	params []float64
	energy float64
}

const (
	ellenA = iota
	ellenE
	ellenQ
	shark
	ellenStrong
	astraA
	astraE
	astraQ
	astraTalent
	astraEncore
	astraDuet
	skillCount
)

type liveKit struct {
	panel                                [2]Panel
	baseAttack                           [2]float64
	targets                              int
	skills                               [skillCount]liveSkill
	ellenProvider, astraStats, astraSync []float64
	overflowAdvance, encoreEnergy        float64
	overflowLimit, sharkBite             int
	linkedBounce                         []float64
	ranks                                [2][7][]float64
	ellenTechnique                       []float64
}

func loadLiveKit(data *gamedata.DamageMetadata, cfg Config) (*liveKit, error) {
	kit := &liveKit{panel: [2]Panel{cfg.Ellen, cfg.Astra}, targets: cfg.EnemyCount}
	for i, cid := range [2]string{ellen, astra} {
		stats := data.Characters[cid].Stats["6"]
		attack := stats.AttackBase + 79*stats.AttackAdd
		if kit.panel[i].BaseAttack != nil {
			attack = *kit.panel[i].BaseAttack
		}
		if !(attack > 0 && !math.IsInf(attack, 0)) {
			return nil, fmt.Errorf("invalid base attack for %s", cid)
		}
		kit.baseAttack[i] = attack
	}
	counts := [2][7]int{{0, 3, 3, 0, 1, 0, 5}, {0, 2, 1, 0, 2, 0, 4}}
	for actor, cid := range [2]string{ellen, astra} {
		for rank, count := range counts[actor] {
			if rank > kit.panel[actor].Rank || count == 0 {
				continue
			}
			params, err := data.Rank(cid, rank, count)
			if err != nil {
				return nil, err
			}
			kit.ranks[actor][rank] = params
		}
	}
	for i, spec := range [skillCount]struct {
		id, suffix   string
		level, count int
	}{
		{ellen, "01", 6, 1}, {ellen, "02", 10, 5}, {ellen, "03", 10, 2},
		{ellen, "04", 10, 2}, {ellen, "08", 6, 3},
		{astra, "01", 6, 1}, {astra, "02", 10, 3}, {astra, "03", 10, 4},
		{astra, "04", 10, 3}, {astra, "08", 6, 1}, {astra, "12", 6, 2},
	} {
		actor := 0
		if spec.id == astra {
			actor = 1
		}
		rank, level := kit.panel[actor].Rank, spec.level
		if rank >= 3 && (spec.suffix == "02" || spec.suffix == "04") {
			level += 2
		}
		if rank >= 5 {
			if spec.suffix == "03" {
				level += 2
			} else if spec.level == 6 {
				level++
			}
		}
		values, err := data.Skill(spec.id, spec.suffix, level, spec.count)
		if err != nil {
			return nil, err
		}
		kit.skills[i] = liveSkill{values, data.Characters[spec.id].Skills[spec.id+spec.suffix].EnergyGain}
	}
	var err error
	if kit.ellenProvider, err = data.Trace(ellen, "101", 2); err != nil {
		return nil, err
	}
	if kit.astraStats, err = data.Trace(astra, "101", 5); err != nil {
		return nil, err
	}
	if kit.astraSync, err = data.Trace(astra, "103", 2); err != nil {
		return nil, err
	}
	advance, err := data.Trace(ellen, "102", 3)
	if err != nil {
		return nil, err
	}
	encore, err := data.Trace(astra, "102", 1)
	if err != nil {
		return nil, err
	}
	kit.overflowAdvance, kit.encoreEnergy = advance[1], encore[0]
	kit.overflowLimit = int(advance[2])
	sharkTrace, err := data.Trace(ellen, "103", 1)
	if err != nil {
		return nil, err
	}
	kit.sharkBite = int(sharkTrace[0])
	if kit.panel[1].Rank >= 1 {
		kit.encoreEnergy = kit.ranks[1][1][1]
	}
	talentLevel := 10
	if kit.panel[0].Rank >= 3 {
		talentLevel += 2
	}
	kit.linkedBounce, err = data.Skill(ellen, "05", talentLevel, 2)
	if err != nil {
		return nil, err
	}
	kit.ellenTechnique, err = data.Skill(ellen, "07", 1, 4)
	if err != nil {
		return nil, err
	}
	return kit, nil
}

type liveBattle struct {
	battle
	astraTurn, skillUntil, fieldUntil, syncUntil       int
	astraFlat, sharkNext                               float64
	pendingAdvance                                     float64
	overflowTriggers                                   int
	snackUntil, drinkUntil, melodyUntil                int
	enhancedCrit, strongAttack                         bool
	basicDamage                                        float64
	extraAstra, extraEllen                             bool
	astraCasts                                         int
	enemyLevel                                         int
	enemyResistance                                    float64
	toughnessIntact                                    bool
	huohuo                                             *huohuoKit
	huo                                                huohuoState
	memory                                             *memoryKit
	mem                                                memoryState
	turns                                              [4]int
	equipment                                          [4]equipment
	attackBuff                                         [4]bool
	attackUntil                                        [4]int
	aeonStacks, turnToken, lastValkyrie, valkyrieUntil int
	rng                                                *combat.RNG
}

func (b *liveBattle) eActive() bool { return b.astraTurn < b.skillUntil }
func (b *liveBattle) field() bool   { return b.astraTurn < b.fieldUntil }

func (b *liveBattle) baseAttackWithBuffs(actor int) float64 {
	k := b.engine.kit
	ratio := 0.0
	if b.attackBuff[actor] {
		ratio += 0.2
	}
	if actor == 0 && len(b.equipment[0].ellenCone) > 0 && b.turns[0] < b.snackUntil {
		ratio += b.equipment[0].ellenCone[1]
	}
	if actor == 0 {
		ratio += float64(b.aeonStacks) * b.equipment[0].aeonAttack
		for _, e := range b.equipment[1:] {
			if e.lushaka {
				ratio += 0.12
			}
		}
	}
	if b.huo.attackBuff[actor] {
		ratio += b.huohuo.attackRatio[actor]
	}
	return k.panel[actor].Attack + k.baseAttack[actor]*ratio
}

func (b *liveBattle) basicStart(actor int) {
	b.basicDamage = 0
	if actor == 0 && len(b.equipment[0].ellenCone) > 0 {
		b.snackUntil = b.turns[0] + 2
	}
	if b.equipment[actor].heretic {
		b.attackBuff[actor] = true
		b.attackUntil[actor] = b.turns[actor] + 2
	}
}

type hitSpread struct {
	primary, secondary float64
	targets, bounces   int
}

type damageVariance struct {
	critActor, critSkill string
	critRate             float64
	bounceSkill          string
}

func (v damageVariance) deterministic() bool { return v.critSkill == "" && v.bounceSkill == "" }

func (v damageVariance) Error() string {
	if v.critSkill != "" {
		return fmt.Sprintf("%s %s reaches %.4f%% effective crit rate; deterministic search requires 100%%", v.critActor, v.critSkill, 100*v.critRate)
	}
	return fmt.Sprintf("%s bounces among targets with different damage; use sampleCrits or identical hit damage", v.bounceSkill)
}

func (b *liveBattle) hit(actor int, label string, primary, secondary float64, targets int, basic bool, bonus float64) {
	b.damage(actor, label, hitSpread{primary: primary, secondary: secondary, targets: targets}, basic, bonus)
}

func (b *liveBattle) bounce(actor int, label string, multiplier float64, count, targets int, basic bool, bonus float64) {
	b.damage(actor, label, hitSpread{primary: multiplier, bounces: count, targets: targets}, basic, bonus)
}

func (b *liveBattle) damage(actor int, label string, spread hitSpread, basic bool, bonus float64) {
	k := b.engine.kit
	panel, attack, cid := Panel{}, 0.0, "1217"
	if actor == 2 {
		panel, attack = b.huohuo.panel, b.huohuo.hp
	} else if actor == 3 {
		panel, attack, cid = b.memory.Panel, b.memory.Attack, memoryID
		if b.huo.attackBuff[actor] {
			attack += b.memory.baseAttack * b.huohuo.attackRatio[actor]
		}
	} else {
		panel, attack, cid = k.panel[actor], b.baseAttackWithBuffs(actor), ellen
	}
	factors := combat.DefaultFactors()
	if b.enemyLevel != 0 {
		factors.EnemyLevel = b.enemyLevel
	}
	factors.Resistance = b.enemyResistance
	factors.ToughnessBroken = !b.toughnessIntact
	factors.DamageBonus = panel.DamageBonus + bonus
	factors.CritRate, factors.CritDamage = panel.CritRate, panel.CritDamage
	if len(b.equipment[1].astraCone) > 0 && b.astraTurn < b.melodyUntil {
		factors.CritDamage += b.equipment[1].astraCone[2]
	}
	if actor == 0 && b.strongAttack {
		rank := b.engine.kit.panel[0].Rank
		if rank >= 1 {
			factors.DefenseIgnore += b.engine.kit.ranks[0][1][2]
		}
		if rank >= 4 {
			factors.ResistancePenetration += k.ranks[0][4][0]
		}
		if rank >= 6 {
			factors.ResistancePenetration += k.ranks[0][6][3]
		}
		if b.enhancedCrit {
			factors.CritDamage += b.engine.kit.ranks[0][2][1]
		}
	}
	if actor == 0 && len(b.equipment[0].ellenCone) > 0 && b.turns[0] < b.drinkUntil && (basic || label == "欢迎来到冰河纪" || label == "欢迎来到冰河纪·咬痕追击") {
		factors.DefenseIgnore += b.equipment[0].ellenCone[2]
		if b.turns[0] < b.snackUntil {
			factors.DefenseIgnore += b.equipment[0].ellenCone[3]
		}
	}
	if b.equipment[actor].banana {
		factors.CritDamage += 0.32
	}
	if b.mem.present {
		factors.CritDamage += b.memory.memCrit
		if actor == 0 && b.mem.support > 0 {
			factors.CritRate += b.memory.supportCrit
		}
		if actor == 3 && b.memory.Rank >= 6 && label == "一起上吧，迷迷！" {
			factors.CritRate = 1
		}
	}
	if b.mem.savior {
		factors.DamageBonus += 0.15
	}
	if b.mem.damageUntil[actor] > 0 {
		factors.DamageBonus += 0.16
	}
	if actor != 2 && b.eActive() {
		attack += b.astraFlat
	}
	if actor == 1 {
		cid = astra
		p := k.astraStats
		factors.CritRate += p[0]
		factors.CritDamage += min(p[4], math.Floor(max(0, attack-p[1])/p[2])*p[3])
	} else if actor == 0 {
		providers := 0
		astraProviding := b.eActive() || b.state.sync > 0 || (len(b.equipment[1].astraCone) > 0 && b.astraTurn < b.melodyUntil)
		if astraProviding {
			providers++
		}
		if b.huo.attackBuff[0] || (b.huo.blessing > 0 && b.huohuo.speedBonus > 0) {
			providers++
		}
		memoryProviding := b.mem.present || b.mem.damageUntil[0] > 0
		if memoryProviding {
			providers++
		}
		if (b.turns[2] < b.valkyrieUntil) && !b.huo.attackBuff[0] && !(b.huo.blessing > 0 && b.huohuo.speedBonus > 0) {
			providers++
		}
		if b.equipment[1].lushaka && !astraProviding {
			providers++
		}
		if b.equipment[2].lushaka && !b.huo.attackBuff[0] && !(b.huo.blessing > 0 && b.huohuo.speedBonus > 0) && b.turns[2] >= b.valkyrieUntil {
			providers++
		}
		if b.equipment[3].lushaka && !memoryProviding {
			providers++
		}
		providers = min(providers, 2)
		factors.CritDamage += float64(providers) * k.ellenProvider[0]
		if providers == 2 {
			factors.DamageBonus += k.ellenProvider[1]
		}
	}
	if b.turns[2] < b.valkyrieUntil {
		factors.CritDamage += 0.15
	}
	if basic && b.equipment[actor].heretic {
		factors.DamageBonus += 0.36
	}
	if b.equipment[actor].arena && factors.CritRate >= 0.7 && (basic || label == "暴风雪特调") {
		factors.DamageBonus += 0.2
	}
	if b.state.sync > 0 {
		factors.DamageBonus += k.astraSync[0]
		if basic || b.engine.kit.panel[1].Rank >= 2 {
			factors.DamageBonus += float64(b.state.sync) * k.skills[astraTalent].params[0]
		}
	}
	if b.field() {
		factors.Vulnerability = k.skills[astraQ].params[2]
		if k.panel[1].Rank >= 6 {
			factors.ResistancePenetration += k.ranks[1][6][0]
		}
	}
	primaryFactors := factors
	if basic {
		primaryFactors.Vulnerability += k.skills[ellenE].params[4]
	}
	if b.rng == nil {
		v := &b.result.variance
		// Tolerate floating point noise when gear and a live buff add to 100%.
		if factors.CritRate >= 1-1e-12 {
			factors.CritRate, primaryFactors.CritRate = 1, 1
		}
		if factors.CritRate < 1 && factors.CritDamage > 0 && (v.critSkill == "" || factors.CritRate < v.critRate) {
			v.critActor, v.critSkill, v.critRate = cid, label, factors.CritRate
		}
		if spread.bounces > 0 && spread.targets > 1 && v.bounceSkill == "" && primaryFactors.ExpectedMultiplier() != factors.ExpectedMultiplier() {
			v.bounceSkill = label
		}
	}
	damage := b.damageWithCrit(attack, spread, primaryFactors, factors)
	b.recordLive(cid, label, damage)
	if basic {
		b.basicDamage += damage
	}
	if actor == 0 && b.mem.support > 0 && damage > 0 {
		b.recordLive(memoryID, "迷迷的声援·真实伤害", damage*b.memory.echo)
	}
}

func (b *liveBattle) damageWithCrit(attack float64, spread hitSpread, main, other combat.Factors) float64 {
	if b.rng == nil || (main.CritRate <= 0 || main.CritRate >= 1 || main.CritDamage == 0) && spread.bounces == 0 {
		primary, others := spread.primary, spread.secondary*float64(spread.targets-1)
		if spread.bounces > 0 {
			total := primary * float64(spread.bounces)
			primary = total / float64(spread.targets)
			others = total - primary
		}
		if main == other {
			return attack * (primary + others) * main.ExpectedMultiplier()
		}
		return attack * (primary*main.ExpectedMultiplier() + others*other.ExpectedMultiplier())
	}
	critRate, critDamage := main.CritRate, main.CritDamage
	main.CritRate, other.CritRate = 0, 0
	mainDamage, otherDamage := attack*main.ExpectedMultiplier(), attack*other.ExpectedMultiplier()
	if spread.bounces > 0 {
		var total float64
		for range spread.bounces {
			base := mainDamage
			if spread.targets > 1 && mainDamage != otherDamage && b.rng.Float64() >= 1/float64(spread.targets) {
				base = otherDamage
			}
			total += spread.primary * base * b.rng.Crit(critRate, critDamage)
		}
		return total
	}
	total := spread.primary * mainDamage * b.rng.Crit(critRate, critDamage)
	for i := 1; i < spread.targets; i++ {
		if spread.secondary != 0 {
			total += spread.secondary * otherDamage * b.rng.Crit(critRate, critDamage)
		}
	}
	return total
}

func (b *liveBattle) recordLive(cid, label string, damage float64) {
	b.record(cid, label, damage)
	if !b.trace {
		return
	}
	row := &b.result.Rows[len(b.result.Rows)-1]
	if b.huohuo != nil {
		energy, blessing := b.huo.energy, b.huo.blessing
		row.HuohuoEnergy, row.BlessingTurns = &energy, &blessing
	}
	if b.memory != nil {
		energy := b.mem.energy
		row.MemoryEnergy = &energy
		if b.mem.present {
			charge := b.mem.charge
			row.MemCharge = &charge
		}
	}
}

func (b *liveBattle) gainEnergy(ellen, astra float64) {
	oldEllen, oldAstra := b.state.ellenEnergy, b.state.astraEnergy
	b.battle.gainEnergy(ellen, astra)
	b.memEnergy(b.state.ellenEnergy - oldEllen)
	b.memEnergy(b.state.astraEnergy - oldAstra)
}

func (b *liveBattle) beginEllenExtra() {
	b.extraEllen = false
	for i := 0; i < int(b.engine.kit.ranks[0][6][2]); i++ {
		b.gainBite()
	}
}

func (b *liveBattle) startEllenTurn(extra bool) {
	if !extra {
		b.turns[0]++
	}
	if b.engine.kit.panel[0].Rank >= 1 {
		p := b.engine.kit.ranks[0][1]
		for i := 0; i < int(p[1]); i++ {
			b.gainBite()
		}
	}
}

func (b *liveBattle) startAstraTurn(extra bool) {
	if extra {
		return
	}
	b.astraTurn++
	b.turns[1]++
	if b.astraTurn >= b.syncUntil {
		b.state.sync = 0
	}
}

func (b *liveBattle) gainBite() {
	if b.state.bite < 6 {
		b.state.bite++
	} else if b.overflowTriggers < b.engine.kit.overflowLimit {
		b.overflowTriggers++
		b.pendingAdvance += b.engine.kit.overflowAdvance
	}
}

func (b *liveBattle) afterAttack(actor int, bite, basic bool, targets int) {
	k := b.engine.kit
	if actor == 0 {
		b.aeonStacks = min(b.equipment[0].aeonCap, b.aeonStacks+1)
	}
	if bite {
		b.gainBite()
	}
	points := 1
	if basic {
		points += int(k.astraSync[1])
	}
	b.state.sync = min(int(k.skills[astraTalent].params[2]), b.state.sync+points)
	b.syncUntil = b.astraTurn + int(k.skills[astraTalent].params[1])
	if basic && b.field() {
		mult := k.skills[astraQ].params[3]
		b.hit(1, "结界·普攻附加", mult, mult, targets, false, 0)
		if k.panel[1].Rank >= 1 {
			ratio := b.engine.kit.ranks[1][1][0]
			b.recordLive(astra, "星魂·真实伤害", b.basicDamage*ratio)
		}
	}
}

func (b *liveBattle) enhanced(linked bool, bonus float64) {
	s, k := &b.state, b.engine.kit
	consumed, label := 0, "零号连线·冰海潜游式"
	if !linked {
		consumed, label = s.bite, "冰海潜游式"
		s.bite = 0
	}
	p := k.skills[ellenStrong].params
	b.basicStart(0)
	b.strongAttack = true
	targets := min(3, k.targets)
	b.hit(0, label, p[0], p[1], targets, true, bonus)
	count, multiplier, bounceLabel := max(0, consumed-3), p[2], "冰海潜游式·额外段"
	if linked {
		count, multiplier, bounceLabel = int(k.linkedBounce[1]), k.linkedBounce[0], "零号连线·额外弹射"
	}
	if k.panel[0].Rank >= 6 && !linked {
		count += int(k.ranks[0][6][4])
	}
	if count > 0 {
		b.bounce(0, bounceLabel, multiplier, count, targets, true, bonus)
	}
	if linked && k.panel[0].Rank >= 6 {
		b.bounce(0, "冰海潜游式·星魂弹射", p[2], int(k.ranks[0][6][4]), targets, true, bonus)
	}
	b.strongAttack = false
	b.enhancedCrit = false
	b.afterAttack(0, false, true, targets)
	b.gainEnergy(k.skills[ellenStrong].energy, 0)
	if k.panel[0].Rank >= 1 && consumed == 6 {
		b.pendingAdvance += b.engine.kit.ranks[0][1][0]
	}
	if k.panel[0].Rank >= 2 {
		b.sharkAttack()
	}
}

func (b *liveBattle) sharkAttack() {
	k := b.engine.kit
	b.hit(0, "鲨牙布·追加攻击", k.skills[shark].params[1], 0, 1, false, 0)
	b.afterAttack(0, false, false, 1)
	b.gainEnergy(k.skills[shark].energy, 0)
	// A triggered attack also acts, without resetting Sharkboo's natural timer.
	for i := 0; i < k.sharkBite; i++ {
		b.gainBite()
	}
	if k.panel[0].Rank >= 2 {
		p := b.engine.kit.ranks[0][2]
		b.gainEnergy(p[0], 0)
		for i := 0; i < int(p[2]); i++ {
			b.gainBite()
		}
		b.enhancedCrit = true
	}
}

func (b *liveBattle) song(skill int, label string) {
	k := b.engine.kit
	p, targets := k.skills[skill].params, k.targets
	secondary, energy := p[0], k.skills[skill].energy
	if skill == astraDuet {
		targets = min(3, targets)
		secondary = p[1]
	} else {
		energy += k.encoreEnergy
		if k.panel[1].Rank >= 4 {
			secondary *= 1 + k.ranks[1][4][1]
		}
	}
	b.basicStart(1)
	primary := p[0]
	if skill == astraEncore {
		primary = secondary
	}
	b.hit(1, label, primary, secondary, targets, true, 0)
	b.afterAttack(1, true, true, targets)
	b.gainEnergy(0, energy)
}

func (b *liveBattle) perform(kind string) {
	s, k := &b.state, b.engine.kit
	switch kind {
	case "ellenBasic":
		b.basicStart(0)
		b.hit(0, "利齿修剪法", k.skills[ellenA].params[0], 0, 1, true, 0)
		b.afterAttack(0, true, true, 1)
		b.gainEnergy(k.skills[ellenA].energy, 0)
	case "ellenSkill":
		p := k.skills[ellenE].params
		for i := 0; i < int(p[2]); i++ {
			b.gainBite()
		}
		b.hit(0, "暴风雪特调", p[0], p[1], min(3, k.targets), false, 0)
		b.afterAttack(0, true, false, min(3, k.targets))
		b.gainEnergy(k.skills[ellenE].energy, 0)
	case "ellenEnhanced":
		b.enhanced(false, 0)
	case "ellenUltimate":
		s.ellenEnergy = 0
		if len(b.equipment[0].ellenCone) > 0 {
			b.drinkUntil = b.turns[0] + 3
		}
		b.gainEnergy(k.skills[ellenQ].energy, 0)
		p := k.skills[ellenQ].params
		b.hit(0, "欢迎来到冰河纪", p[0], p[0], k.targets, false, 0)
		b.hit(0, "欢迎来到冰河纪·咬痕追击", p[1], 0, 1, false, 0)
		b.afterAttack(0, true, false, 1)
		b.enhanced(true, 0)
		b.song(astraDuet, "共舞，跃动轻音")
		b.extraAstra = true
		b.extraEllen = k.panel[0].Rank >= 6
	case "sharkboo":
		b.sharkAttack()
	case "astraBasic":
		if b.eActive() {
			b.song(astraEncore, "高歌，倾落华彩")
			return
		}
		b.basicStart(1)
		b.hit(1, "旋足，跃动轻音", k.skills[astraA].params[0], 0, 1, true, 0)
		b.afterAttack(1, true, true, 1)
		b.gainEnergy(0, k.skills[astraA].energy)
	case "astraSkill":
		p := k.skills[astraE].params
		ratio := p[0]
		if k.panel[1].Rank >= 2 {
			ratio += b.engine.kit.ranks[1][2][0]
		}
		b.astraFlat = b.baseAttackWithBuffs(1)*ratio + p[2]
		b.skillUntil = b.astraTurn + int(p[1])
		b.gainEnergy(0, k.skills[astraE].energy)
	case "astraUltimate":
		s.astraEnergy = 0
		b.gainEnergy(0, k.skills[astraQ].energy)
		p := k.skills[astraQ].params
		b.fieldUntil = b.astraTurn + int(p[1])
		multiplier := p[0]
		if k.panel[1].Rank >= 4 {
			multiplier *= 1 + k.ranks[1][4][0]
		}
		b.hit(1, "星夜的安可曲", multiplier, multiplier, k.targets, false, 0)
		b.afterAttack(1, true, false, 1)
		if len(b.equipment[1].astraCone) > 0 {
			b.melodyUntil = b.astraTurn + int(b.equipment[1].astraCone[3])
		}
		b.song(astraEncore, "高歌，倾落华彩")
		b.basicStart(0)
		b.hit(0, "零号连线·利齿修剪法", k.skills[ellenA].params[0], 0, 1, true, 0)
		b.afterAttack(0, true, true, 1)
		b.gainEnergy(k.skills[ellenA].energy, 0)
		b.gainBite()
		b.enhanced(true, 0)
		if k.panel[1].Rank >= 6 {
			rank := k.ranks[1][6]
			if b.astraCasts%int(rank[2]) == 0 {
				restored := min(rank[1], b.engine.astraCost-s.astraEnergy)
				s.astraEnergy += restored
				b.memEnergy(restored)
			}
		}
		b.astraCasts++
	case "ellenTechnique":
		p := k.ellenTechnique
		for i := 0; i < int(p[1]); i++ {
			b.gainBite()
		}
		b.gainEnergy(p[2], 0)
		b.hit(0, "巡游秘技", p[3], p[3], k.targets, false, 0)
		b.afterAttack(0, false, false, k.targets)
	}
}
