package memory

import (
	"fmt"
	"math"
	"strconv"

	"hsractionsequence/internal/combat"
	"hsractionsequence/internal/gamedata"
)

const robinID = "1512"

type RobinStrategy struct {
	UltOnReady      *bool    `json:"ultOnReady,omitempty"`
	Technique       *bool    `json:"technique,omitempty"`
	SkillEvery      int      `json:"skillEvery,omitempty"`
	InviteTarget    string   `json:"inviteTarget,omitempty"`
	RhythmStacks    *int     `json:"rhythmStacks,omitempty"`
	EnergyPerBasic  *float64 `json:"energyPerBasic,omitempty"`
	EnergyPerSkill  *float64 `json:"energyPerSkill,omitempty"`
	BasicLevel      int      `json:"basicLevel,omitempty"`
	SkillLevel      int      `json:"skillLevel,omitempty"`
	MemospriteLevel int      `json:"memospriteLevel,omitempty"`
}

type robinBuff struct {
	turns int
	delta float64
}

type robinState struct {
	member                                 Member
	strategy                               RobinStrategy
	owner, sprite                          Actor
	live                                   *Member
	energy, energyMax                      float64
	atmosphere, countdown                  float64
	basicEnergy, skillEnergy, spriteEnergy float64
	recorded                               float64
	stage, turns, rhythm                   int
	invitedTurns                           int
	invited                                string
	fever, pending, entry, firstFever      bool
	entryBuff, critBuff                    map[string]robinBuff
	baseSpeeds                             map[string]float64

	basic, skill, ult, talent, technique      []float64
	attack, spriteTalent, summon, leave       []float64
	traceAttack, traceRhythm, traceCrit       []float64
	rankOne, rankTwo, rankFour, rankSix, cone []float64
}

func newRobin(data *gamedata.DamageMetadata, member Member) (adapter, error) {
	s := &robinState{member: member, owner: character(robinID), sprite: memosprite(robinID),
		entryBuff: make(map[string]robinBuff), critBuff: make(map[string]robinBuff),
		baseSpeeds: make(map[string]float64), rhythm: 12, basicEnergy: 20, skillEnergy: 30}
	if member.Robin != nil {
		s.strategy = *member.Robin
	}
	if err := s.load(data); err != nil {
		return adapter{}, err
	}
	if member.imported != nil && member.imported.Energy != nil {
		if *member.imported.Energy < 0 || *member.imported.Energy > s.energyMax {
			return adapter{}, fmt.Errorf("Robin initial energy outside cap")
		}
		s.energy = *member.imported.Energy
	}
	if s.strategy.RhythmStacks != nil {
		s.rhythm = max(0, min(12, *s.strategy.RhythmStacks))
	}
	s.rhythm = min(s.rhythm, int(s.traceRhythm[2]))
	if s.strategy.EnergyPerBasic != nil {
		s.basicEnergy = *s.strategy.EnergyPerBasic
	}
	if s.strategy.EnergyPerSkill != nil {
		s.skillEnergy = *s.strategy.EnergyPerSkill
	}
	if s.basicEnergy < 0 || s.skillEnergy < 0 {
		return adapter{}, fmt.Errorf("Robin energy gain must be nonnegative")
	}
	if s.strategy.Technique == nil || *s.strategy.Technique {
		s.atmosphere = min(s.atmosphereCap(), s.technique[0])
	}
	return adapter{
		prepare: func(b *battle) {
			s.live = &b.actors[b.index[robinID]].member
			if s.cone == nil {
				return
			}
			s.entry = true
			for i := range b.actors {
				member := &b.actors[i].member
				bonus := s.baseSpeeds[member.CID] * s.cone[2]
				member.Speed += bonus
				s.entryBuff[member.CID] = robinBuff{int(s.cone[3]), bonus}
			}
		},
		act: s.act, actSprite: s.actSprite,
		speed: func() float64 {
			if s.entry {
				return s.live.Speed / max(.01, 1-s.cone[1])
			}
			return s.live.Speed
		},
		dynamicSpriteSpeed: s.spriteSpeed, spriteOnField: func() bool { return s.fever && s.stage > 0 },
		allyAct: s.allyAct, teamFactors: s.teamFactors, selfFactors: s.selfFactors,
		restoreEnergy: s.restore,
		forceUltimate: s.forceUltimate,
		onDamage: func(_ *battle, row Row, trueDamage bool) {
			if !trueDamage {
				s.recorded += row.Damage
			}
		},
	}, nil
}

func (s *robinState) load(data *gamedata.DamageMetadata) error {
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
		spriteLevel = 10
	}
	for _, item := range []struct {
		out      *[]float64
		id       string
		level, n int
	}{
		{&s.basic, "01", basicLevel, 1}, {&s.skill, "02", skillLevel, 2}, {&s.ult, "03", skillLevel, 3},
		{&s.talent, "04", skillLevel, 9}, {&s.technique, "07", 1, 1},
	} {
		values, err := data.Skill(robinID, item.id, item.level, item.n)
		if err != nil {
			return err
		}
		*item.out = values
	}
	for _, item := range []struct {
		out *[]float64
		id  string
		n   int
	}{
		{&s.attack, "1151201", 2}, {&s.spriteTalent, "1151203", 10}, {&s.summon, "1151205", 1}, {&s.leave, "1151206", 1},
	} {
		values, err := data.MemospriteSkill(robinID, item.id, spriteLevel, item.n)
		if err != nil {
			return err
		}
		*item.out = values
	}
	for _, item := range []struct {
		out *[]float64
		id  string
		n   int
	}{
		{&s.traceAttack, "101", 5}, {&s.traceRhythm, "102", 3}, {&s.traceCrit, "103", 1},
	} {
		values, err := data.Trace(robinID, item.id, item.n)
		if err != nil {
			return err
		}
		*item.out = values
	}
	for _, item := range []struct {
		out     *[]float64
		rank, n int
	}{
		{&s.rankOne, 1, 4}, {&s.rankTwo, 2, 3}, {&s.rankFour, 4, 3}, {&s.rankSix, 6, 2},
	} {
		if s.member.Eidolon >= item.rank {
			values, err := data.Rank(robinID, item.rank, item.n)
			if err != nil {
				return err
			}
			*item.out = values
		}
	}
	if cone := s.member.Lightcone; cone.ID == 23063 {
		values, err := data.Cone(cone.ID, max(1, cone.Superimpose), 4)
		if err != nil {
			return err
		}
		s.cone = values
	}
	for _, cid := range []string{"1407", "1409", "1413", "1415", "1512", "8007", "8008"} {
		s.baseSpeeds[cid] = data.Characters[cid].Stats["0"].Speed
	}
	s.energyMax = float64(data.Characters[robinID].UltimateCost)
	s.spriteEnergy = data.MemospriteSkillEnergy(robinID, "1151201")
	if s.energyMax <= 0 || s.spriteTalent[8] <= 0 || s.spriteTalent[5] <= 0 {
		return fmt.Errorf("invalid Robin energy or Fever countdown")
	}
	return nil
}

func (s *robinState) spriteSpeed() float64 {
	ratio := s.talent[1]
	if s.rankFour != nil {
		ratio += s.rankFour[1] + s.atmosphere*s.rankFour[2]
	}
	return max(1, ratio*s.live.Speed)
}

func (s *robinState) atmosphereCap() float64 {
	if s.rankTwo != nil {
		return s.talent[4] + s.rankTwo[0]
	}
	return s.talent[4]
}

func (s *robinState) restore(amount float64) float64 {
	cap := s.energyMax
	if s.fever && s.rankSix != nil {
		cap *= 2
	}
	before := s.energy
	s.energy = min(cap, s.energy+amount)
	return max(0, s.energy-before)
}

func (s *robinState) gainEnergy(b *battle, amount float64, reason string, fixed bool) {
	if !fixed {
		amount *= s.member.Panel.EnergyRegen
	}
	if received := s.restore(amount); received > 0 {
		b.energyGained(received)
		b.event("energy", fmt.Sprintf("%s：能量 +%.1f → %.1f/%g", reason, received, s.energy, s.energyMax))
	}
}

func (s *robinState) enterFever(b *battle) {
	if s.fever {
		return
	}
	s.fever = true
	if s.rankFour != nil && s.rankFour[0] > 0 {
		before := s.atmosphere
		s.atmosphere = min(s.atmosphereCap(), before+s.rankFour[0])
		b.event("atmosphere", fmt.Sprintf("R4：进入【Fever】立即 +%g 气氛值 → %g", s.atmosphere-before, s.atmosphere))
	}
	if s.rankSix != nil && !s.firstFever {
		s.firstFever = true
		s.gainEnergy(b, s.rankSix[1], "R6：首次进入【Fever】", true)
	}
	interval := turnDistance / s.spriteTalent[8]
	s.countdown = b.now + interval
	b.event("fever", fmt.Sprintf("三位晴空乐手全部登场，进入【Fever】（气氛值 %g，倒计时每 %.1f AV 扣除）", s.atmosphere, interval))
	b.schedule(s.sprite, b.now+turnDistance/s.spriteSpeed(), true)
}

func (s *robinState) tickFever(b *battle) {
	for guard := 0; s.fever && b.now >= s.countdown-1e-9 && guard < 64; guard++ {
		before := s.atmosphere
		s.atmosphere = min(s.talent[4], max(0, before-max(s.spriteTalent[5], before*s.spriteTalent[9])))
		b.event("atmosphere", fmt.Sprintf("Fever 倒计时：气氛值 -%.1f → %.1f", before-s.atmosphere, s.atmosphere))
		s.countdown += turnDistance / s.spriteTalent[8]
		if s.rankSix != nil {
			s.gainEnergy(b, s.rankSix[1], "R6：Fever 倒计时回合", true)
		}
		if s.atmosphere <= 0 {
			s.fever, s.stage = false, 0
			b.event("fever", "气氛值归零，退出【Fever】，晴空乐手全部退场")
			b.schedule(s.owner, b.now+s.leave[0]*turnDistance/max(1, s.live.Speed), true)
		}
	}
}

func (s *robinState) checkSummon(b *battle) {
	for _, cue := range []struct {
		stage     int
		threshold float64
		name      string
	}{{1, s.talent[5], "啾米"}, {2, s.talent[6], "派丁"}} {
		if s.stage == cue.stage && s.atmosphere >= cue.threshold {
			s.stage++
			b.event("summon", fmt.Sprintf("气氛值达到 %g：召唤「晴空乐手」%s", cue.threshold, cue.name))
			s.gainEnergy(b, s.summon[0], "召唤"+cue.name, true)
		}
	}
	if s.stage >= 3 {
		s.enterFever(b)
	}
}

func decimal(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }

func (s *robinState) gainAtmosphere(b *battle, amount float64, reason string, ally bool) {
	extra := ""
	if ally && s.rankTwo != nil {
		amount += s.rankTwo[1]
		extra = "（R2 额外 +2）"
	}
	before := s.atmosphere
	s.atmosphere = min(s.atmosphereCap(), before+amount)
	if s.atmosphere <= before {
		return
	}
	b.event("atmosphere", fmt.Sprintf("%s：气氛值 +%s → %s/%g%s", reason, decimal(s.atmosphere-before), decimal(s.atmosphere), s.atmosphereCap(), extra))
	if s.rhythm > 0 {
		s.rhythm--
		s.gainEnergy(b, s.traceRhythm[1], "律动", true)
	}
	s.checkSummon(b)
}

func (s *robinState) castUltimate(b *battle, reason string) {
	b.event("ultimate", "终结技【跃入这片蔚蓝狂想】："+reason)
	invited := s.strategy.InviteTarget
	if _, ok := b.index[invited]; !ok {
		invited = ""
		bestHP := 0.0
		for _, a := range b.actors {
			if a.member.CID != robinID && (a.member.Panel.HP > bestHP || a.member.Panel.HP == bestHP && a.member.CID < invited) {
				invited, bestHP = a.member.CID, a.member.Panel.HP
			}
		}
	}
	if invited == "" {
		return
	}
	s.invited, s.invitedTurns = invited, 2
	b.event("advance", fmt.Sprintf("指定 %s 为【特邀嘉宾】：行动提前 %.0f%%，攻击额外 +%g 气氛值", invited, s.ult[0]*100, s.ult[1]))
	b.schedule(character(invited), b.now, true)
	if restored := float64(b.data.Characters[invited].UltimateCost) * s.ult[2]; restored > 0 {
		b.grantEnergy(invited, restored)
		b.event("energy", fmt.Sprintf("终结技为 %s 恢复 %.1f 点能量（%.0f%% 上限）", invited, restored, s.ult[2]*100))
	}
}

func (s *robinState) ultimate(b *battle) {
	if s.energy >= s.energyMax && (s.strategy.UltOnReady == nil || *s.strategy.UltOnReady) {
		s.energy -= s.energyMax
		s.castUltimate(b, fmt.Sprintf("消耗 %.0f 点能量", s.energyMax))
	}
}

func (s *robinState) forceUltimate(b *battle) {
	s.entry = false
	s.castUltimate(b, "被昔涟终结技激活（不消耗能量）")
	if s.stage < 3 {
		s.stage = 3
		b.event("summon", "激活终结技：晴空乐手全员登场")
	}
	s.atmosphere = max(s.talent[6], s.atmosphere)
	s.enterFever(b)
}

func (s *robinState) act(b *battle) {
	s.turns++
	s.entry, s.pending = false, false
	s.tickFever(b)
	s.ultimate(b)
	if s.fever {
		b.event("fever", "Fever 期间晴歌不进入自己的回合，本次行动跳过")
		return
	}
	err := s.member.Panel.EnergyRegen
	if (s.turns-1)%max(1, s.strategy.SkillEvery) == 0 {
		if s.stage == 0 {
			s.stage = 1
			b.event("summon", "战技召唤「晴空乐手」贝茜")
			s.gainEnergy(b, s.skillEnergy*err, "战技", false)
			s.gainEnergy(b, s.summon[0], "召唤贝茜", true)
			s.checkSummon(b)
		} else {
			b.event("skill", "战技：为「晴空乐手」治疗")
			s.gainEnergy(b, s.skillEnergy*err, "战技", false)
			s.gainAtmosphere(b, s.skill[1], fmt.Sprintf("战技治疗 %d 位晴空乐手", s.stage), false)
		}
	} else {
		b.dealScaled("hp", hit{s.owner, "音浪，为海风定调", s.basic[0], 1, false, false})
		b.event("action", "普攻【音浪，为海风定调】")
		s.gainEnergy(b, s.basicEnergy*err, "普攻", false)
	}
	s.pending = true
	s.ultimate(b)
}

func (s *robinState) actSprite(b *battle) {
	s.tickFever(b)
	if !s.fever || s.stage < 1 || s.member.Panel.MemospriteHP <= 0 {
		return
	}
	recorded := s.recorded
	bonus := s.spriteTalent[0] + s.atmosphere*s.spriteTalent[1]
	multiplier := s.attack[1]
	if s.rankSix != nil {
		multiplier *= 1 + s.rankSix[0]
	}
	b.dealModified("memospriteHp", bonus, false, hit{s.sprite, "叽叽啾啾四重奏", multiplier, 1, true, false})
	s.gainEnergy(b, s.spriteEnergy, "忆灵技", false)
	if s.rankOne != nil && recorded > 0 {
		ratio := s.rankOne[0] + s.atmosphere*s.rankOne[1]
		amount := recorded * ratio
		b.record(s.sprite, "夏日离群飞鸟·记录真实伤害", amount, true)
		s.recorded = recorded * (1 - s.rankOne[3])
		b.event("memosprite", fmt.Sprintf("R1：追加记录真实伤害（记录 %.0f × %.1f%% ≈ %.0f），记录值清空 50%%", recorded, ratio*100, amount))
	}
	b.event("memosprite", fmt.Sprintf("「晴空乐手」施放忆灵技【叽叽啾啾四重奏】（%d 位乐手）", s.stage))
}

func (s *robinState) allyAct(b *battle, actor Actor) {
	member := &b.actors[b.index[actor.CID]].member
	if actor.Kind == "character" {
		if buff, ok := s.entryBuff[actor.CID]; ok {
			if buff.turns <= 1 {
				member.Speed = max(0, member.Speed-buff.delta)
				delete(s.entryBuff, actor.CID)
			} else {
				buff.turns--
				s.entryBuff[actor.CID] = buff
			}
		}
		if buff, ok := s.critBuff[actor.CID]; ok {
			if buff.turns <= 1 {
				member.Panel.CritDamage = max(0, member.Panel.CritDamage-buff.delta)
				delete(s.critBuff, actor.CID)
			} else {
				buff.turns--
				s.critBuff[actor.CID] = buff
			}
		}
	}
	s.tickFever(b)
	if actor.CID == robinID {
		if !s.pending {
			return
		}
		s.pending = false
	}
	amount := 1.0
	if s.invited == actor.CID {
		amount += s.ult[1]
		if actor.Kind == "character" {
			s.invitedTurns--
			if s.invitedTurns <= 0 {
				s.invited = ""
				b.event("buff", "【特邀嘉宾】效果结束")
			}
		}
	}
	before := s.atmosphere
	s.gainAtmosphere(b, amount, "队友 "+actor.CID+" 行动", actor.CID != robinID)
	if actor.CID != robinID && s.atmosphere > before {
		if member.Panel.ATK <= s.live.Panel.ATK {
			delta := s.traceAttack[2] + s.atmosphere*s.traceAttack[3]
			member.Panel.CritDamage = math.Max(0, member.Panel.CritDamage-s.critBuff[actor.CID].delta) + delta
			s.critBuff[actor.CID] = robinBuff{int(s.traceAttack[4]), delta}
			b.event("buff", fmt.Sprintf("1512101：%s 暴伤 +%.1f%%（%g 回合）", actor.CID, delta*100, s.traceAttack[4]))
		} else {
			b.event("buff", fmt.Sprintf("1512101：%s 攻击力高于晴歌，攻击力分支未建模", actor.CID))
		}
	}
	s.ultimate(b)
}

func (s *robinState) teamFactors(_ *battle, f *combat.Factors) {
	if s.stage > 0 {
		f.Vulnerability += s.spriteTalent[s.stage+1]
	}
	if s.fever {
		f.DefenseIgnore += s.talent[7] + s.atmosphere*s.talent[8]
	}
	if s.rankTwo != nil {
		f.ResistancePenetration += s.rankTwo[2]
	}
}

func (s *robinState) selfFactors(_ Actor, f *combat.Factors) { f.CritRate += s.traceCrit[0] }
