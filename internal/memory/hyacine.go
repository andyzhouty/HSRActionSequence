package memory

import (
	"fmt"
	"math"
	"sort"

	"hsractionsequence/internal/combat"
	"hsractionsequence/internal/gamedata"
)

const hyacineID = "1409"

type HyacineStrategy struct {
	BasicLevel       int   `json:"basicLevel,omitempty"`
	SkillEvery       int   `json:"skillEvery,omitempty"`
	UltOnReady       *bool `json:"ultOnReady,omitempty"`
	TechniqueAtStart *bool `json:"techniqueAtStart,omitempty"`
	MaxExtraTurns    *int  `json:"maxExtraTurns,omitempty"`
}

type hyacineState struct {
	member                                  Member
	strategy                                HyacineStrategy
	owner, sprite                           Actor
	baseSpeed, energy, energyMax, healing   float64
	hpConsumed, advance                     float64
	onField, extraUsed                      bool
	turns, extraTurns, maxExtra             int
	sunny, techniqueTurns, talentStacks     int
	vulnerabilityTurns, speedTurns, summons int
	lastSkill                               string
	hpSeen                                  map[string]float64
	allyIDs                                 []string

	basic, skill, ult, talent, technique              []float64
	attack, healTalent, summon, leave                 []float64
	traceCrit, traceSpeed, rankOne, rankTwo           []float64
	rankFour, rankSix, cone                           []float64
	basicEnergy, skillEnergy, ultEnergy, attackEnergy float64
}

func newHyacine(data *gamedata.DamageMetadata, member Member, limit float64) (adapter, error) {
	s := &hyacineState{member: member, owner: character(hyacineID), sprite: memosprite(hyacineID),
		baseSpeed: member.Panel.Speed, onField: true, maxExtra: 24, hpSeen: make(map[string]float64)}
	if s.baseSpeed <= 0 {
		s.baseSpeed = member.Speed
	}
	if member.Hyacine != nil {
		s.strategy = *member.Hyacine
	}
	if s.strategy.SkillEvery == 0 {
		s.strategy.SkillEvery = 1
	}
	if s.strategy.MaxExtraTurns != nil {
		s.maxExtra = *s.strategy.MaxExtraTurns
	}
	if s.strategy.SkillEvery < 1 || s.maxExtra < 0 {
		return adapter{}, fmt.Errorf("invalid Hyacine action frequency or extra turn cap")
	}
	if err := s.load(data); err != nil {
		return adapter{}, err
	}
	if member.imported != nil && member.imported.Energy != nil {
		if *member.imported.Energy > s.energyMax {
			return adapter{}, fmt.Errorf("Hyacine initial energy outside cap")
		}
		s.energy = *member.imported.Energy
	}
	if s.strategy.TechniqueAtStart == nil || *s.strategy.TechniqueAtStart {
		s.recordHeal(nil, (s.technique[0]*s.hp()+s.technique[1])*s.healFactor(), "秘技", "")
		s.techniqueTurns = int(s.technique[3])
	}
	return adapter{
		begin: func(b *battle) {
			for cid := range b.hp {
				s.allyIDs = append(s.allyIDs, cid)
			}
			sort.Strings(s.allyIDs)
		},
		act: s.act, actSprite: s.actSprite, speed: s.speed, spriteSpeed: turnDistance / (limit*2 + 1),
		spriteOnField: func() bool { return s.onField }, selfFactors: s.factors, baseScaling: s.scaling,
		teamFactors: func(_ *battle, f *combat.Factors) {
			if s.cone != nil && s.vulnerabilityTurns > 0 {
				f.Vulnerability += s.cone[3]
			}
		},
		allyAct: s.allyAct, onDamage: func(b *battle, _ Row, _ bool) { s.observeHP(b, "伤害结算后") },
		restoreEnergy: func(amount float64) float64 {
			before := s.energy
			s.energy = min(s.energyMax, s.energy+amount)
			return s.energy - before
		},
		forceUltimate: func(b *battle) {
			s.extraUsed = false
			s.cast(b, "被激活的终结技", true)
			s.extraTurn(b, "风堇被激活施放终结技后")
		},
	}, nil
}

func (s *hyacineState) load(data *gamedata.DamageMetadata) error {
	basicLevel := s.strategy.BasicLevel
	if s.member.imported != nil {
		basicLevel = importedSkill(s.member, 0, basicLevel)
	}
	if basicLevel == 0 {
		basicLevel = 6
	}
	for _, item := range []struct {
		out      *[]float64
		id       string
		level, n int
	}{{&s.basic, "01", basicLevel, 1}, {&s.skill, "02", 15, 4}, {&s.ult, "03", 15, 7}, {&s.talent, "04", 15, 5}, {&s.technique, "07", 1, 4}} {
		params, err := data.Skill(hyacineID, item.id, item.level, item.n)
		if err != nil {
			return err
		}
		*item.out = params
	}
	for _, item := range []struct {
		out *[]float64
		id  string
		n   int
	}{{&s.attack, "1140901", 2}, {&s.healTalent, "1140903", 5}, {&s.summon, "1140905", 2}, {&s.leave, "1140906", 1}} {
		params, err := data.MemospriteSkill(hyacineID, item.id, 10, item.n)
		if err != nil {
			return err
		}
		*item.out = params
	}
	var err error
	s.traceCrit, err = data.Trace(hyacineID, "101", 1)
	if err != nil {
		return err
	}
	s.traceSpeed, err = data.Trace(hyacineID, "103", 5)
	if err != nil {
		return err
	}
	for _, item := range []struct {
		out     *[]float64
		rank, n int
	}{{&s.rankOne, 1, 2}, {&s.rankTwo, 2, 2}, {&s.rankFour, 4, 2}, {&s.rankSix, 6, 2}} {
		if s.member.Eidolon >= item.rank {
			params, err := data.Rank(hyacineID, item.rank, item.n)
			if err != nil {
				return err
			}
			*item.out = params
		}
	}
	if cone := s.member.Lightcone; cone.ID == 23042 {
		s.cone, err = data.Cone(cone.ID, max(1, cone.Superimpose), 6)
		if err != nil {
			return err
		}
	}
	s.energyMax = float64(data.Characters[hyacineID].UltimateCost)
	s.basicEnergy = data.SkillEnergy(hyacineID, "01")
	s.skillEnergy = data.SkillEnergy(hyacineID, "02")
	s.ultEnergy = data.SkillEnergy(hyacineID, "03")
	s.attackEnergy = data.MemospriteSkillEnergy(hyacineID, "1140901")
	if s.energyMax <= 0 || s.traceSpeed[2] <= 0 || s.rankFour != nil && s.rankFour[0] <= 0 {
		return fmt.Errorf("invalid Hyacine energy or speed coefficients")
	}
	return nil
}

func (s *hyacineState) hp() float64 {
	ratio, flat := 0.0, 0.0
	if s.baseSpeed > s.traceSpeed[0] {
		ratio += s.traceSpeed[1]
	}
	if s.techniqueTurns > 0 {
		ratio += s.technique[2]
	}
	if s.sunny > 0 {
		ratio += s.ult[2]
		flat += s.ult[3]
		if s.rankOne != nil {
			ratio += s.rankOne[0]
		}
	}
	return s.member.Panel.HP + s.member.Panel.BaseHP*ratio + flat
}

func (s *hyacineState) scaling(scaling string, base float64) float64 {
	switch scaling {
	case "hp":
		return s.hp()
	case "memospriteHp":
		return s.hp() * s.talent[0]
	default:
		return base
	}
}

func (s *hyacineState) excessSpeed() float64 {
	return min(s.traceSpeed[4], max(0, s.baseSpeed-s.traceSpeed[0]))
}

func (s *hyacineState) healFactor() float64 {
	return 1 + s.member.Panel.HealingBonus + math.Floor(s.excessSpeed()/s.traceSpeed[2])*s.traceSpeed[3]
}

func (s *hyacineState) speed() float64 {
	speed := s.baseSpeed
	if s.rankTwo != nil && s.speedTurns > 0 {
		speed *= 1 + s.rankTwo[0]
	}
	advance := s.advance
	s.advance = 0
	return speed / (1 - min(.9, advance))
}

func (s *hyacineState) factors(_ Actor, f *combat.Factors) {
	f.CritRate += s.traceCrit[0]
	if s.rankFour != nil {
		f.CritDamage += math.Floor(s.excessSpeed()/s.rankFour[0]) * s.rankFour[1]
	}
	if s.rankSix != nil {
		f.ResistancePenetration += s.rankSix[1]
	}
}

func (s *hyacineState) gain(b *battle, amount float64, fixed bool) {
	if !fixed {
		amount *= s.member.Panel.EnergyRegen
	}
	before := s.energy
	s.energy = min(s.energyMax, s.energy+amount)
	b.energyGained(s.energy - before)
}

func (s *hyacineState) recordHeal(b *battle, amount float64, cause, target string) {
	if amount <= 0 {
		return
	}
	s.healing += amount
	s.talentStacks = min(s.talentStacks+1, int(s.talent[4]))
	if b != nil {
		if actual := b.heal(target, amount); actual > 0 {
			b.event("回血", fmt.Sprintf("%s 实际回复 %.0f", cause, math.Round(actual)))
		}
		b.event("治疗", fmt.Sprintf("%s +%.0f（累计 %.0f）", cause, math.Round(amount), math.Round(s.healing)))
	}
}

func (s *hyacineState) observeHP(b *battle, cause string) {
	for _, cid := range s.allyIDs {
		now := b.hp[cid]
		seen, exists := s.hpSeen[cid]
		if !exists || now > seen {
			s.hpSeen[cid] = now
			continue
		}
		lost := seen - now
		if lost <= 1e-6 {
			continue
		}
		s.hpSeen[cid] = now
		if s.rankTwo != nil {
			before := s.speedTurns
			s.speedTurns = max(s.speedTurns, int(math.Round(s.rankTwo[1])))
			if before == 0 {
				b.event("星魂·R2", fmt.Sprintf("%s：%s 生命值降低 %.0f，速度 +%.0f%% %d 回合", cause, cid, math.Round(lost), s.rankTwo[0]*100, s.speedTurns))
			}
		}
		if !s.onField {
			continue
		}
		hp, healing := s.hp(), s.healFactor()
		targetHeal := (s.healTalent[1]*hp + s.healTalent[2]) * healing
		teamHeal := (s.healTalent[3]*hp + s.healTalent[4]) * healing
		s.recordHeal(b, targetHeal, fmt.Sprintf("1140903 掉血回复（%s）", cid), cid)
		s.recordHeal(b, teamHeal, "1140903 全队额外回复", "")
		b.event("忆灵天赋·治疗", fmt.Sprintf("%s 生命值降低 %.0f：目标 +%.0f、全队 +%.0f（小伊卡自身消耗 %.0f%% 生命上限，忆灵血量未建模）",
			cid, math.Round(lost), math.Round(targetHeal), math.Round(teamHeal), s.healTalent[0]*100))
	}
}

func (s *hyacineState) consumeHP(b *battle, cause string) {
	if s.cone == nil || s.cone[1] <= 0 {
		return
	}
	consumed := 0.0
	for _, cid := range s.allyIDs {
		before := b.hp[cid]
		after := max(0, before-before*s.cone[1])
		b.hp[cid] = after
		consumed += before - after
	}
	if consumed > 0 {
		s.hpConsumed += consumed
		b.event("专武·生命消耗", fmt.Sprintf("%s：全队共消耗 %.0f（待结算 %.0f）", cause, math.Round(consumed), math.Round(s.hpConsumed)))
	}
}

func (s *hyacineState) summonIca(b *battle, cause string) {
	if s.onField {
		return
	}
	amount, which := s.summon[0], "再次召唤"
	if s.summons == 0 {
		amount, which = amount+s.summon[1], "首次召唤"
	}
	s.summons++
	s.onField = true
	s.gain(b, amount, true)
	b.event("忆灵天赋·召唤", fmt.Sprintf("%s召唤小伊卡，风堇回能 %g（%s，当前 %.0f/%g）", cause, amount, which, s.energy, s.energyMax))
}

func (s *hyacineState) cast(b *battle, cause string, free bool) {
	s.consumeHP(b, cause)
	s.observeHP(b, "专武消耗后")
	switch cause {
	case "战技":
		s.summonIca(b, cause)
		hp, heal := s.hp(), s.healFactor()
		s.recordHeal(b, (s.skill[0]*hp+s.skill[1])*heal, "战技（我方）", "")
		s.recordHeal(b, (s.skill[2]*hp+s.skill[3])*heal, "战技（小伊卡）", "")
		s.gain(b, s.skillEnergy, false)
		s.lastSkill = "战技"
		b.event("战技", fmt.Sprintf("召唤 / 治疗小伊卡，能量 %.0f/%g", s.energy, s.energyMax))
	case "普攻":
		b.dealScaled("hp", hit{s.owner, "当微风轻吻云沫", s.basic[0], 1, false, false})
		s.gain(b, s.basicEnergy, false)
		if s.rankOne != nil {
			s.recordHeal(b, s.rankOne[1]*s.hp()*s.healFactor(), "R1 攻击后回复", "")
		}
		s.lastSkill = "普攻"
	default:
		s.summonIca(b, cause)
		hp, heal := s.hp(), s.healFactor()
		s.recordHeal(b, (s.ult[0]*hp+s.ult[1])*heal, "终结技（我方）", "")
		s.recordHeal(b, (s.ult[5]*hp+s.ult[6])*heal, "终结技（小伊卡）", "")
		s.sunny = int(s.ult[4])
		if !free {
			s.energy = max(0, s.energy-s.energyMax)
		}
		s.gain(b, s.ultEnergy, false)
		s.lastSkill = "终结技"
		b.event("终结技", fmt.Sprintf("进入【雨过天晴】%d 回合，生命上限 %.0f", s.sunny, math.Round(s.hp())))
	}
}

func (s *hyacineState) act(b *battle) {
	s.turns++
	s.extraUsed = false
	s.observeHP(b, "回合开始")
	sunny := s.sunny
	s.sunny, s.techniqueTurns = max(0, s.sunny-1), max(0, s.techniqueTurns-1)
	s.talentStacks, s.vulnerabilityTurns, s.speedTurns = max(0, s.talentStacks-1), max(0, s.vulnerabilityTurns-1), max(0, s.speedTurns-1)
	if sunny > 0 && s.sunny == 0 && s.onField {
		s.onField, s.advance = false, s.leave[0]
		b.event("忆灵天赋·消失", fmt.Sprintf("【雨过天晴】结束，小伊卡离场，风堇下一次行动提前 %.0f%%（近似：下一个行动间隔按 70%% 折算）", s.advance*100))
	}
	switch {
	case s.energy >= s.energyMax && (s.strategy.UltOnReady == nil || *s.strategy.UltOnReady):
		s.cast(b, "终结技", false)
	case (s.turns-1)%s.strategy.SkillEvery == 0:
		s.cast(b, "战技", false)
	default:
		s.cast(b, "普攻", false)
	}
}

func (s *hyacineState) extraTurn(b *battle, cause string) {
	if s.sunny <= 0 || s.extraUsed {
		return
	}
	if s.extraTurns >= s.maxExtra {
		b.event("忆灵天赋", fmt.Sprintf("额外回合已达上限 %d", s.maxExtra))
		return
	}
	s.extraTurns++
	s.extraUsed = true
	b.schedule(s.sprite, b.now, true)
	b.event("忆灵天赋", cause+"，小伊卡获得额外回合")
}

func (s *hyacineState) allyAct(b *battle, actor Actor) {
	s.observeHP(b, actor.CID+" 行动后")
	if actor == s.owner && s.lastSkill != "普攻" {
		s.extraTurn(b, "风堇施放"+s.lastSkill+"后")
	}
}

func (s *hyacineState) actSprite(b *battle) {
	if s.healing <= 0 {
		return
	}
	if s.cone != nil {
		duration := int(math.Round(s.cone[4]))
		if s.vulnerabilityTurns < duration {
			b.event("专武·易伤", fmt.Sprintf("敌方全体易伤 +%.0f%%，%d 回合", s.cone[3]*100, duration))
		}
		s.vulnerabilityTurns = max(s.vulnerabilityTurns, duration)
	}
	hp := s.hp()
	b.dealModified("hp", float64(s.talentStacks)*s.talent[2], false, hit{s.sprite, "乌云乌云快走开！", s.attack[0] * s.healing / hp, 1, true, false})
	clearFraction := s.attack[1]
	if s.rankSix != nil {
		clearFraction = s.rankSix[0]
	}
	s.healing *= 1 - clearFraction
	s.gain(b, s.attackEnergy, false)
	if s.cone != nil && s.cone[5] > 0 && s.hpConsumed > 0 {
		ratio := s.cone[5] / 100
		base := s.hpConsumed * ratio
		b.dealModified("memospriteHp", 0, true, hit{s.sprite, "愿虹光永驻天空·虹光", base / s.scaling("memospriteHp", 0), 1, false, false})
		b.event("专武·附加伤害", fmt.Sprintf("消耗总量 %.0f × %.1f%% = %.0f", math.Round(s.hpConsumed), ratio*100, math.Round(base)))
		s.hpConsumed = 0
	}
	if s.rankOne != nil {
		s.recordHeal(b, s.rankOne[1]*hp*s.healFactor(), "R1 忆灵技后回复", "")
	}
}
