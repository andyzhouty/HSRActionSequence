package memory

import (
	"fmt"
	"math"
	"slices"

	"hsractionsequence/internal/combat"
	"hsractionsequence/internal/gamedata"
)

const evernightID = "1413"

type EvernightStrategy struct {
	BasicLevel    int   `json:"basicLevel,omitempty"`
	SkillEvery    int   `json:"skillEvery,omitempty"`
	UltOnReady    *bool `json:"ultOnReady,omitempty"`
	EnableSprite  *bool `json:"memospriteOnField,omitempty"`
	MaxExtraTurns *int  `json:"maxMemospriteExtraTurns,omitempty"`
}

type evernightState struct {
	member                                    Member
	strategy                                  EvernightStrategy
	owner, sprite                             Actor
	teamSize, enemies                         int
	hp, energy, energyMax, leaveSpeed         float64
	memories, charges, turns, extraTurns      int
	maxExtraTurns, skillCritTurns, traceTurns int
	hpLossTimers                              []int
	spriteEnabled, onField, armed             bool
	leaveSpeedUsed, nightfall                 bool

	basic, skill, ultimate, talent, attack, dream, spriteTalent, leave   []float64
	traceCrit, traceResource, traceTeam, rankOne, rankTwo, rankSix, cone []float64
	basicEnergy, skillEnergy, ultEnergy, attackEnergy, dreamEnergy       float64
}

func newEvernight(data *gamedata.DamageMetadata, member Member, config Config) (adapter, error) {
	s := &evernightState{member: member, owner: character(evernightID), sprite: memosprite(evernightID),
		teamSize: len(config.Members), enemies: config.EnemyCount, hp: member.Panel.HP, armed: true,
		maxExtraTurns: 24}
	if member.Evernight != nil {
		s.strategy = *member.Evernight
	}
	if s.strategy.SkillEvery == 0 {
		s.strategy.SkillEvery = 2
	}
	if s.strategy.MaxExtraTurns != nil {
		s.maxExtraTurns = *s.strategy.MaxExtraTurns
	}
	if s.strategy.SkillEvery < 1 || s.maxExtraTurns < 0 {
		return adapter{}, fmt.Errorf("invalid Evernight action frequency or extra turn cap")
	}
	s.spriteEnabled = member.Panel.MemospriteHP > 0 && (s.strategy.EnableSprite == nil || *s.strategy.EnableSprite)
	s.onField = s.spriteEnabled && member.MemospriteOnField
	if err := s.load(data); err != nil {
		return adapter{}, err
	}
	s.energy = min(s.energyMax, s.traceResource[1]*member.Panel.EnergyRegen)
	if member.imported != nil && member.imported.Energy != nil {
		if *member.imported.Energy > s.energyMax {
			return adapter{}, fmt.Errorf("Evernight initial energy outside cap")
		}
		s.energy = *member.imported.Energy
	}
	s.gainMemories(s.traceResource[0])
	return adapter{
		act: s.act, actSprite: s.actSprite, spriteSpeed: s.talent[3], spriteOnField: func() bool { return s.onField },
		speed: func() float64 { return member.Speed * (1 + s.leaveSpeed) }, selfFactors: s.factors,
		allyAct: s.allyAct,
		restoreEnergy: func(amount float64) float64 {
			before := s.energy
			s.energy = min(s.energyMax, s.energy+amount)
			return s.energy - before
		},
	}, nil
}

func (s *evernightState) load(data *gamedata.DamageMetadata) error {
	basicLevel := s.strategy.BasicLevel
	if s.member.imported != nil {
		basicLevel = importedSkill(s.member, 0, basicLevel)
	}
	if basicLevel == 0 {
		basicLevel = 6
	}
	for _, item := range []struct {
		dst      *[]float64
		id       string
		level, n int
	}{
		{&s.basic, "01", basicLevel, 1}, {&s.skill, "02", 15, 6},
		{&s.ultimate, "03", 15, 4}, {&s.talent, "04", 15, 4},
	} {
		values, err := data.Skill(evernightID, item.id, item.level, item.n)
		if err != nil {
			return err
		}
		*item.dst = values
	}
	for _, item := range []struct {
		dst *[]float64
		id  string
		n   int
	}{{&s.attack, "1141301", 4}, {&s.spriteTalent, "1141303", 1}, {&s.leave, "1141306", 3}, {&s.dream, "1141307", 3}} {
		values, err := data.MemospriteSkill(evernightID, item.id, 10, item.n)
		if err != nil {
			return err
		}
		*item.dst = values
	}
	for _, item := range []struct {
		dst *[]float64
		id  string
		n   int
	}{{&s.traceCrit, "101", 4}, {&s.traceResource, "102", 4}, {&s.traceTeam, "103", 4}} {
		values, err := data.Trace(evernightID, item.id, item.n)
		if err != nil {
			return err
		}
		*item.dst = values
	}
	for _, item := range []struct {
		dst     *[]float64
		rank, n int
	}{{&s.rankOne, 1, 4}, {&s.rankTwo, 2, 3}, {&s.rankSix, 6, 2}} {
		if s.member.Eidolon >= item.rank {
			values, err := data.Rank(evernightID, item.rank, item.n)
			if err != nil {
				return err
			}
			*item.dst = values
		}
	}
	if lightcone := s.member.Lightcone; lightcone.ID == 23049 {
		superimpose := lightcone.Superimpose
		if superimpose == 0 {
			superimpose = 1
		}
		values, err := data.Cone(lightcone.ID, superimpose, 4)
		if err != nil {
			return err
		}
		s.cone = values
	}
	s.energyMax = float64(data.Characters[evernightID].UltimateCost)
	s.basicEnergy = data.SkillEnergy(evernightID, "01")
	s.skillEnergy = data.SkillEnergy(evernightID, "02")
	s.ultEnergy = data.SkillEnergy(evernightID, "03")
	s.attackEnergy = data.MemospriteSkillEnergy(evernightID, "1141301")
	s.dreamEnergy = data.MemospriteSkillEnergy(evernightID, "1141307")
	if s.energyMax <= 0 || s.talent[3] <= 0 || s.attack[2] <= 0 || s.dream[2] <= 0 {
		return fmt.Errorf("invalid Evernight energy, speed or skill thresholds")
	}
	return nil
}

func (s *evernightState) gainMemories(amount float64) {
	if s.rankTwo != nil {
		amount += s.rankTwo[0]
	}
	s.memories += int(amount)
}

func (s *evernightState) gainEnergy(b *battle, amount float64) {
	before := s.energy
	s.energy = min(s.energyMax, before+amount*s.member.Panel.EnergyRegen)
	b.energyGained(s.energy - before)
}

func (s *evernightState) hpLoss(b *battle, source string) {
	before := s.memories
	s.gainMemories(s.talent[0])
	s.hpLossTimers = append(s.hpLossTimers, int(s.talent[2]))
	b.event("生命降低", fmt.Sprintf("%s：忆质 %d → %d，暴伤层 %d", source, before, s.memories, len(s.hpLossTimers)))
}

func (s *evernightState) summon(b *battle) bool {
	if !s.spriteEnabled || s.onField {
		return false
	}
	s.onField = true
	s.extraTurns++
	b.schedule(s.sprite, b.now, true)
	b.event("忆灵召唤", "「长夜」被召唤，立即行动（1141305）")
	return true
}

func (s *evernightState) checkDream(b *battle, source string) {
	if !s.onField || !s.armed || s.memories < int(s.dream[2]) {
		return
	}
	if s.extraTurns >= s.maxExtraTurns {
		b.event("忆质阈值", fmt.Sprintf("忆灵立即行动已达上限 %d", s.maxExtraTurns))
		return
	}
	s.armed = false
	s.extraTurns++
	b.schedule(s.sprite, b.now, true)
	b.event("忆质阈值", fmt.Sprintf("【忆质】%d ≥ %g，「长夜」立即行动（%s）", s.memories, s.dream[2], source))
}

func (s *evernightState) act(b *battle) {
	s.turns++
	s.skillCritTurns, s.traceTurns = max(0, s.skillCritTurns-1), max(0, s.traceTurns-1)
	for i := range s.hpLossTimers {
		s.hpLossTimers[i]--
	}
	s.hpLossTimers = slices.DeleteFunc(s.hpLossTimers, func(turns int) bool { return turns == 0 })
	if s.leaveSpeedUsed {
		s.leaveSpeed, s.leaveSpeedUsed = 0, false
	}
	summoned := false
	switch {
	case s.energy >= s.energyMax && (s.strategy.UltOnReady == nil || *s.strategy.UltOnReady):
		summoned = s.summon(b)
		b.dealScaled("memospriteHp", hit{s.sprite, "晚安，全世界无眠", s.ultimate[0], 1, true, false})
		before := s.memories
		s.gainMemories(s.traceResource[0])
		s.charges += int(s.ultimate[1])
		if s.rankTwo != nil {
			s.charges += int(s.rankTwo[1])
		}
		s.energy = max(0, s.energy-s.energyMax)
		s.gainEnergy(b, s.ultEnergy)
		s.traceTurns = int(s.traceCrit[3])
		b.event("终结技", fmt.Sprintf("进入【至暗之谜】：充能 %d，忆质 %d → %d", s.charges, before, s.memories))
		s.hpLoss(b, "终结技施放吞星")
	case s.charges > 0 || (s.turns-1)%s.strategy.SkillEvery == 0:
		s.hp *= (1 - s.skill[5]) * (1 - s.traceCrit[1])
		s.gainEnergy(b, s.skillEnergy)
		summoned = s.summon(b)
		before := s.memories
		amount := s.skill[2] + s.traceResource[0]
		if s.charges > 0 {
			amount += s.skill[4]
		}
		s.gainMemories(amount)
		s.skillCritTurns, s.traceTurns = int(s.skill[1]), int(s.traceCrit[3])
		b.event("战技", fmt.Sprintf("忆质 %d → %d，至暗之谜剩余充能 %d，生命 %.0f", before, s.memories, s.charges, math.Round(s.hp)))
		s.hpLoss(b, "战技消耗生命值")
	default:
		b.dealScaled("hp", hit{s.owner, "从此岁月朦胧", s.basic[0], 1, false, false})
		s.gainEnergy(b, s.basicEnergy)
		s.gainMemories(s.traceResource[0])
	}
	s.leaveSpeedUsed = s.leaveSpeed > 0
	if !summoned {
		s.checkDream(b, "长夜月行动结束")
	}
}

func (s *evernightState) actSprite(b *battle) {
	if s.memories >= int(s.dream[2]) {
		s.castDream(b)
		return
	}
	hits := []hit{{s.sprite, "追忆，蹁跹，如雨", s.attack[0], 1, false, false}}
	if count := int(float64(s.memories) / s.attack[2]); count > 0 {
		hits = append(hits, hit{s.sprite, fmt.Sprintf("追忆，蹁跹，如雨·忆质追加 %d 段", count), s.attack[1], count, false, false})
	}
	b.dealScaled("memospriteHp", hits...)
	s.gainEnergy(b, s.attackEnergy)
	s.gainEnergy(b, s.traceResource[3])
	s.gainMemories(s.attack[3] + s.traceResource[0])
	s.grantNightfall(b, "忆灵技")
	s.checkDream(b, "忆灵技获得忆质")
}

func (s *evernightState) castDream(b *battle) {
	spent := s.memories
	hits := []hit{{s.sprite, "迷梦，流失，如露·主目标", s.dream[0], spent, false, false}}
	if s.enemies > 1 {
		hits = append(hits, hit{s.sprite, "迷梦，流失，如露·其他目标", s.dream[1], spent, true, false})
	}
	b.dealScaled("memospriteHp", hits...)
	s.memories = 0
	if s.rankSix != nil {
		s.memories = int(math.Floor(float64(spent) * s.rankSix[0]))
	}
	s.onField, s.armed = false, true
	s.grantNightfall(b, "迷梦")
	previous := s.charges
	s.charges = max(0, s.charges-1)
	s.leaveSpeed = s.leave[0] + s.leave[1]*min(float64(spent), s.leave[2])
	s.leaveSpeedUsed = false
	if s.nightfall && s.cone[3] > 0 {
		before := s.energy
		s.gainEnergy(b, s.cone[3])
		b.event("夜色", fmt.Sprintf("「长夜」消失：恢复能量 %.0f（%g × %.2f）", s.energy-before, s.cone[3], s.member.Panel.EnergyRegen))
	}
	s.gainEnergy(b, s.dreamEnergy)
	s.gainEnergy(b, s.traceResource[3])
	b.event("迷梦", fmt.Sprintf("消耗 %d 点忆质（%d 段），「长夜」消失，速度 +%.0f%%，至暗之谜充能 %d → %d", spent, spent, s.leaveSpeed*100, previous, s.charges))
	s.hpLoss(b, "迷梦消耗「长夜」生命值")
}

func (s *evernightState) grantNightfall(b *battle, source string) {
	if s.cone == nil || s.nightfall {
		return
	}
	s.nightfall = true
	b.event("夜色", fmt.Sprintf("忆灵施放%s：获得【夜色】，增伤 +%.0f%%、无视防御 %.0f%%", source, s.cone[2]*100, s.cone[1]*100))
}

func (s *evernightState) allyAct(b *battle, actor Actor) {
	if actor.Kind != "memosprite" || actor == s.sprite {
		return
	}
	before := s.memories
	s.gainMemories(s.traceResource[0])
	s.gainEnergy(b, s.traceResource[3])
	b.event("行迹 1413102", fmt.Sprintf("我方忆灵 %s 施放技能：忆质 %d → %d，能量 %.0f", actor.CID, before, s.memories, s.energy))
	s.checkDream(b, "行迹 1413102")
}

func (s *evernightState) factors(actor Actor, factors *combat.Factors) {
	if s.onField {
		factors.DamageBonus += s.spriteTalent[0]
	}
	if s.nightfall {
		factors.DamageBonus += s.cone[2]
		factors.DefenseIgnore += s.cone[1]
	}
	if s.charges > 0 {
		factors.DamageBonus += s.ultimate[2]
		factors.Vulnerability += s.ultimate[3]
	}
	factors.CritRate += s.traceCrit[0]
	factors.CritDamage += float64(len(s.hpLossTimers)) * s.talent[1]
	if s.traceTurns > 0 {
		factors.CritDamage += s.traceCrit[2]
	}
	if s.rankTwo != nil {
		factors.CritDamage += s.rankTwo[2]
	}
	if s.rankSix != nil {
		factors.ResistancePenetration += s.rankSix[1]
	}
	if actor.Kind == "memosprite" {
		if s.rankOne != nil {
			factors.IndependentMultiplier *= s.rankOne[max(0, 4-s.enemies)]
		}
		if s.skillCritTurns > 0 {
			factors.CritDamage += s.member.Panel.CritDamage*s.skill[0] + s.traceTeam[s.teamSize-1]
		}
	}
}
