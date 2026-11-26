package memory

import (
	"fmt"
	"math"

	"hsractionsequence/internal/combat"
	"hsractionsequence/internal/gamedata"
)

const castoriceID = "1407"

type CastoriceStrategy struct {
	SkillEvery       int      `json:"skillEvery,omitempty"`
	UltOnSummon      *bool    `json:"ultOnSummon,omitempty"`
	Technique        *bool    `json:"technique,omitempty"`
	BreathsPerAction int      `json:"breathsPerAction,omitempty"`
	EnemyHPRatio     *float64 `json:"enemyHpRatio,omitempty"`
	NewbudMax        float64  `json:"newbudMax,omitempty"`
	NewbudMaxRatio   float64  `json:"newbudMaxRatio,omitempty"`
	BasicLevel       int      `json:"basicLevel,omitempty"`
	SkillLevel       int      `json:"skillLevel,omitempty"`
	MemospriteLevel  int      `json:"memospriteLevel,omitempty"`
}

type castoriceState struct {
	member                           Member
	strategy                         CastoriceStrategy
	owner, sprite                    Actor
	newbud, newbudMax, pendingNewbud float64
	ownerHP, dragonHP, dragonHPMax   float64
	turns, dragonTurns, ignis        int
	breathIndex, westWind            int
	talentStacks, talentTurns        int
	summonTurns, mihuaTurns          int
	onField, techniquePending        bool
	mihuaUsed, deathUsed             bool
	healConverted                    map[string]float64
	allyIDs                          []string
	enemyHPRatio                     float64
	applyRankOne                     bool

	basic, skill, enhanced, ult, talent, technique []float64
	claw, breath, summon, death                    []float64
	healTrace, swiftTrace, westWindTrace           []float64
	rankOne, rankTwo, rankFour, rankSix, cone      []float64
}

func newCastorice(data *gamedata.DamageMetadata, member Member) (adapter, error) {
	s := &castoriceState{member: member, owner: character(castoriceID), sprite: memosprite(castoriceID),
		ownerHP: member.Panel.HP, newbudMax: 34000, enemyHPRatio: 1, healConverted: make(map[string]float64)}
	if member.Castorice != nil {
		s.strategy = *member.Castorice
	}
	if s.strategy.NewbudMax > 0 {
		s.newbudMax = s.strategy.NewbudMax
	} else if s.strategy.NewbudMaxRatio > 0 {
		s.newbudMax = s.strategy.NewbudMaxRatio * member.Panel.HP
	}
	if s.strategy.EnemyHPRatio != nil {
		s.enemyHPRatio = *s.strategy.EnemyHPRatio
	}
	if !finite(s.newbudMax) || s.enemyHPRatio < 0 || s.enemyHPRatio > 1 || s.strategy.NewbudMax < 0 || s.strategy.NewbudMaxRatio < 0 || s.strategy.BreathsPerAction > 100 {
		return adapter{}, fmt.Errorf("invalid Castorice newbud cap, enemy HP ratio or breath limit")
	}
	if s.strategy.BreathsPerAction == 0 {
		s.strategy.BreathsPerAction = 3
	}
	if err := s.load(data); err != nil {
		return adapter{}, err
	}
	if s.strategy.Technique == nil || *s.strategy.Technique {
		s.prepareDragon()
		s.dragonHP = s.newbudMax * s.technique[1]
		s.techniquePending = true
	} else {
		s.newbud = s.newbudMax * s.technique[3]
	}
	return adapter{
		begin: func(b *battle) {
			for _, actor := range b.actors {
				s.allyIDs = append(s.allyIDs, actor.member.CID)
			}
		},
		act: s.act, actSprite: s.actSprite, speed: s.speed, spriteSpeed: s.ult[0], spriteOnField: func() bool { return s.onField },
		selfFactors: s.factors, onHeal: s.onHeal,
		allyAct: func(_ *battle, _ Actor) { clear(s.healConverted) },
		forceUltimate: func(b *battle) {
			if !s.onField {
				b.event("activatedUlt", "被昔涟激活，提前召唤死龙")
				b.notifySkill(s.owner)
				s.summonDragon(b)
			}
		},
	}, nil
}

func (s *castoriceState) load(data *gamedata.DamageMetadata) error {
	basicLevel, skillLevel, spriteLevel := s.strategy.BasicLevel, s.strategy.SkillLevel, s.strategy.MemospriteLevel
	if s.member.imported != nil {
		basicLevel, skillLevel = importedSkill(s.member, 0, basicLevel), importedSkill(s.member, 1, skillLevel)
	}
	if basicLevel == 0 {
		basicLevel = 6
	}
	if skillLevel == 0 {
		skillLevel = 15
	}
	if spriteLevel == 0 {
		spriteLevel = 6
	}
	for _, item := range []struct {
		out      *[]float64
		id       string
		level, n int
	}{{&s.basic, "01", basicLevel, 1}, {&s.skill, "02", skillLevel, 3}, {&s.enhanced, "09", skillLevel, 3},
		{&s.ult, "03", skillLevel, 4}, {&s.talent, "04", skillLevel, 4}, {&s.technique, "07", 1, 4}} {
		values, err := data.Skill(castoriceID, item.id, item.level, item.n)
		if err != nil {
			return err
		}
		*item.out = values
	}
	for _, item := range []struct {
		out *[]float64
		id  string
		n   int
	}{{&s.claw, "1140701", 1}, {&s.breath, "1140702", 5}, {&s.summon, "1140705", 2}, {&s.death, "1140706", 4}} {
		values, err := data.MemospriteSkill(castoriceID, item.id, spriteLevel, item.n)
		if err != nil {
			return err
		}
		*item.out = values
	}
	for _, item := range []struct {
		out *[]float64
		id  string
		n   int
	}{{&s.healTrace, "101", 2}, {&s.swiftTrace, "102", 2}, {&s.westWindTrace, "103", 2}} {
		values, err := data.Trace(castoriceID, item.id, item.n)
		if err != nil {
			return err
		}
		*item.out = values
	}
	for _, item := range []struct {
		out     *[]float64
		rank, n int
	}{{&s.rankOne, 1, 4}, {&s.rankTwo, 2, 3}, {&s.rankFour, 4, 1}, {&s.rankSix, 6, 2}} {
		if s.member.Eidolon >= item.rank {
			values, err := data.Rank(castoriceID, item.rank, item.n)
			if err != nil {
				return err
			}
			*item.out = values
		}
	}
	if cone := s.member.Lightcone; cone.ID == 23040 {
		values, err := data.Cone(cone.ID, max(1, cone.Superimpose), 4)
		if err != nil {
			return err
		}
		s.cone = values
	}
	if s.ult[0] <= 0 || s.ult[1] < 1 || s.ult[2] <= 0 {
		return fmt.Errorf("invalid Pollux speed, duration or HP coefficient")
	}
	return nil
}

func (s *castoriceState) speed() float64 {
	if s.ownerHP >= s.member.Panel.HP*s.swiftTrace[0] {
		return s.member.Speed * (1 + s.swiftTrace[1])
	}
	return s.member.Speed
}

func (s *castoriceState) consumeHP(b *battle, ratio float64) float64 {
	lost := 0.0
	for _, cid := range s.allyIDs {
		before := b.hp[cid]
		b.hp[cid] = max(1, before*(1-ratio))
		lost += before - b.hp[cid]
	}
	s.ownerHP = b.hp[castoriceID]
	return lost
}

func (s *castoriceState) gainMihua() {
	if s.cone != nil {
		s.mihuaTurns = int(s.cone[2])
	}
}

func (s *castoriceState) gainNewbud(amount float64) {
	s.newbud = min(s.newbudMax, s.newbud+max(0, amount))
}

func (s *castoriceState) prepareDragon() {
	s.dragonHPMax = s.newbudMax * s.ult[2]
	s.dragonHP, s.dragonTurns = s.dragonHPMax, int(s.ult[1])
	s.onField, s.deathUsed, s.mihuaUsed = true, false, false
	s.breathIndex, s.westWind = 0, 0
	if s.rankTwo != nil {
		s.ignis = int(s.rankTwo[1])
		s.pendingNewbud = s.newbudMax * s.rankTwo[2]
	}
	s.summonTurns = int(s.summon[1])
}

func (s *castoriceState) summonDragon(b *battle) {
	s.newbud = 0
	s.prepareDragon()
	b.event("memorySummon", fmt.Sprintf("死龙生命上限 %.0f，新蕊上限 %.0f", math.Round(s.dragonHPMax), math.Round(s.newbudMax)))
	if s.ignis > 0 {
		b.schedule(s.owner, b.now, true)
	}
	b.schedule(s.sprite, b.now, true)
}

func (s *castoriceState) settleTechnique(b *battle) {
	if s.techniquePending {
		s.techniquePending = false
		s.consumeHP(b, s.technique[0])
		b.event("memorySummon", fmt.Sprintf("秘技开局召唤：死龙当前生命 %.0f/%.0f", math.Round(s.dragonHP), math.Round(s.dragonHPMax)))
	}
}

func (s *castoriceState) summonIfReady(b *battle) {
	if !s.onField && s.newbud+1e-9 >= s.newbudMax && (s.strategy.UltOnSummon == nil || *s.strategy.UltOnSummon) {
		s.summonDragon(b)
	}
}

func (s *castoriceState) act(b *battle) {
	s.turns++
	s.ownerHP = b.hp[castoriceID]
	s.settleTechnique(b)
	if s.talentTurns > 0 {
		s.talentTurns--
		if s.talentTurns == 0 {
			s.talentStacks = 0
		}
	}
	s.summonTurns = max(0, s.summonTurns-1)
	s.summonIfReady(b)
	if (s.turns-1)%max(1, s.strategy.SkillEvery) != 0 {
		b.dealScaled("hp", hit{s.owner, "哀悼，死海之涟漪", s.basic[0], 1, false, false})
	} else {
		params := s.skill
		if s.onField {
			params = s.enhanced
		}
		lost := s.consumeHP(b, params[0])
		if lost > 0 {
			s.gainMihua()
			s.talentStacks = min(int(s.talent[2]), s.talentStacks+1)
			s.talentTurns = int(s.talent[3])
		}
		if s.onField {
			s.dragonHP = min(s.dragonHPMax, s.dragonHP+lost)
			s.applyRankOne = true
			b.dealScaled("hp", hit{s.owner, "骸爪，冥龙之环拥·遐蝶", params[1], 1, true, false}, hit{s.sprite, "骸爪，冥龙之环拥·死龙", params[2], 1, true, false})
			s.applyRankOne = false
			s.gainNewbud(s.pendingNewbud)
			s.pendingNewbud = 0
		} else {
			s.gainNewbud(lost)
			b.dealScaled("hp", hit{s.owner, "缄默，幽蝶之轻抚·主目标", params[1], 1, false, false}, hit{s.owner, "缄默，幽蝶之轻抚·相邻目标", params[2], 1, false, false})
		}
	}
	s.summonIfReady(b)
	s.mihuaTurns = max(0, s.mihuaTurns-1)
}

func (s *castoriceState) actSprite(b *battle) {
	s.ownerHP = b.hp[castoriceID]
	s.settleTechnique(b)
	s.westWind = 0
	count := 0
	for count < max(1, s.strategy.BreathsPerAction) {
		destruct := s.dragonHP <= s.dragonHPMax*s.breath[4]
		switch {
		case destruct:
			if s.deathUsed {
				return
			}
			s.dragonHP = 1
			s.gainMihua()
		case s.ignis > 0:
			s.ignis--
		case s.dragonHP >= s.breath[0]*s.dragonHPMax:
			s.dragonHP -= s.breath[0] * s.dragonHPMax
			s.gainMihua()
		default:
			if count == 0 {
				s.spriteHit(b, "擘裂冥茫的爪痕", s.claw[0], 1, true, 0)
			}
			s.endSpriteTurn(b)
			return
		}
		count++
		s.breathIndex++
		s.westWind = min(int(s.westWindTrace[1]), s.westWind+1)
		label := fmt.Sprintf("燎尽黯泽的焰息·第%d次", s.breathIndex)
		if s.westWind > 0 {
			label += fmt.Sprintf("（西风%d层）", s.westWind)
		}
		s.spriteHit(b, label, s.breath[min(s.breathIndex, 3)], 1, true, s.westWind)
		if destruct {
			s.leave(b, "焰息自爆，生命值耗尽")
			break
		}
	}
	s.endSpriteTurn(b)
}

func (s *castoriceState) endSpriteTurn(b *battle) {
	if s.onField {
		s.dragonTurns--
		if s.dragonTurns <= 0 {
			s.leave(b, "3 个回合期满")
		}
	}
	s.mihuaTurns = max(0, s.mihuaTurns-1)
}

func (s *castoriceState) spriteHit(b *battle, label string, multiplier float64, hits int, aoe bool, wind int) {
	s.applyRankOne = true
	b.dealModified("hp", float64(min(wind, 6))*.3, false, hit{s.sprite, label, multiplier, hits, aoe, false})
	s.applyRankOne = false
}

func (s *castoriceState) leave(b *battle, reason string) {
	if !s.deathUsed {
		s.deathUsed = true
		hits := int(s.death[1])
		if s.rankSix != nil {
			hits += int(s.rankSix[1])
		}
		s.spriteHit(b, fmt.Sprintf("灼掠幽墟的晦翼·%d段", hits), s.death[0], hits, false, 0)
		s.onField = false
		b.heal("", s.member.Panel.HP*s.death[2]+s.death[3])
		b.event("memoryDeath", fmt.Sprintf("%d 段弹射（%s）", hits, reason))
		if s.cone != nil && s.cone[3] > 0 && !s.mihuaUsed {
			s.mihuaUsed = true
			b.schedule(s.owner, b.now+turnDistance/max(s.speed(), 1)*(1-min(s.cone[3], .99)), true)
			b.event("mihuaAdvance", fmt.Sprintf("行动提前 %.0f%%", s.cone[3]*100))
		}
	}
	s.onField, s.dragonHP, s.dragonTurns, s.ignis, s.westWind = false, 0, 0, 0, 0
	b.event("memoryLeave", reason)
}

func (s *castoriceState) onHeal(b *battle, healed map[string]float64) {
	s.ownerHP = b.hp[castoriceID]
	budget := s.newbudMax * s.healTrace[1]
	receivedScale := 1.0
	if s.rankFour != nil {
		receivedScale += s.rankFour[0]
	}
	amount := 0.0
	for _, cid := range s.allyIDs {
		converted := min(healed[cid]*receivedScale*s.healTrace[0], max(0, budget-s.healConverted[cid]))
		if converted > 0 {
			s.healConverted[cid] += converted
			amount += converted
		}
	}
	if s.onField {
		s.dragonHP = min(s.dragonHPMax, s.dragonHP+amount)
	} else {
		s.gainNewbud(amount)
	}
}

func (s *castoriceState) factors(_ Actor, f *combat.Factors) {
	f.DamageBonus += float64(min(3, s.talentStacks)) * .25
	if s.summonTurns > 0 {
		f.DamageBonus += s.summon[0]
	}
	if s.mihuaTurns > 0 {
		f.DefenseIgnore += s.cone[1]
	}
	if s.onField {
		f.Resistance -= s.ult[3]
	}
	if s.rankSix != nil {
		f.ResistancePenetration += s.rankSix[0]
	}
	if s.rankOne != nil && s.applyRankOne {
		switch {
		case s.enemyHPRatio <= s.rankOne[1]:
			f.IndependentMultiplier *= s.rankOne[3]
		case s.enemyHPRatio <= s.rankOne[0]:
			f.IndependentMultiplier *= s.rankOne[2]
		}
	}
}
