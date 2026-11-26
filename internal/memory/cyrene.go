package memory

import (
	"fmt"
	"sort"

	"hsractionsequence/internal/combat"
	"hsractionsequence/internal/gamedata"
)

const cyreneID = "1415"

type CyreneStrategy struct {
	UltOnReady             *bool  `json:"ultOnReady,omitempty"`
	RepeatUltimateInRipple bool   `json:"repeatUltimateInRipple,omitempty"`
	SkillEvery             int    `json:"skillEvery,omitempty"`
	Technique              *bool  `json:"technique,omitempty"`
	SpriteOpener           string `json:"spriteOpener,omitempty"`
	BasicLevel             int    `json:"basicLevel,omitempty"`
	SkillLevel             int    `json:"skillLevel,omitempty"`
	MemospriteLevel        int    `json:"memospriteLevel,omitempty"`
}

type cyreneState struct {
	member                                   Member
	strategy                                 CyreneStrategy
	owner, sprite                            Actor
	allies                                   []string
	future                                   map[Actor]bool
	sources, buffed                          map[string]bool
	memories, turns, ultimates, story        int
	fieldTurns, poemStacks, triggers         int
	summoned, ripple, pending, blank, poem   bool
	basic, enhanced, skill, ult, talent      []float64
	attack, spriteTalent, storyTalent        []float64
	start, speed, rankOne, rankTwo, rankFour []float64
	rankSix, cone                            []float64
}

func newCyrene(data *gamedata.DamageMetadata, member Member, team []Member) (adapter, error) {
	s := &cyreneState{member: member, owner: character(cyreneID), sprite: memosprite(cyreneID),
		future: make(map[Actor]bool), sources: make(map[string]bool), buffed: make(map[string]bool)}
	if member.Cyrene != nil {
		s.strategy = *member.Cyrene
	}
	if s.strategy.SpriteOpener != "" && s.strategy.SpriteOpener != "attack" && s.strategy.SpriteOpener != "support" {
		return adapter{}, fmt.Errorf("Cyrene sprite opener must be attack or support")
	}
	for _, ally := range team {
		if ally.CID != cyreneID {
			s.allies = append(s.allies, ally.CID)
		}
	}
	sort.Strings(s.allies)
	if err := s.load(data); err != nil {
		return adapter{}, err
	}
	if len(s.allies) != 0 {
		s.memories = int(s.start[min(len(s.allies), len(s.start))-1])
	}
	if s.rankTwo != nil {
		s.memories = min(int(s.talent[2]), s.memories+int(s.rankTwo[0]))
	}
	s.grantFuture()
	if s.strategy.Technique == nil || *s.strategy.Technique {
		s.fieldTurns = int(s.skill[1])
	}
	return adapter{act: s.act, actSprite: s.actSprite, spriteSpeed: 1, spriteOnField: func() bool { return s.summoned },
		allyAct: s.allyAct, teamFactors: s.teamFactors, selfFactors: s.selfFactors, baseScaling: s.baseScaling}, nil
}

func (s *cyreneState) load(data *gamedata.DamageMetadata) error {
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
		dst      *[]float64
		id       string
		level, n int
	}{{&s.basic, "01", basicLevel, 2}, {&s.enhanced, "08", basicLevel, 3}, {&s.skill, "02", skillLevel, 3},
		{&s.ult, "03", skillLevel, 3}, {&s.talent, "04", skillLevel, 5}} {
		values, err := data.Skill(cyreneID, item.id, item.level, item.n)
		if err != nil {
			return err
		}
		*item.dst = values
	}
	for _, item := range []struct {
		dst *[]float64
		id  string
		n   int
	}{{&s.attack, "1141501", 1}, {&s.spriteTalent, "1141503", 1}, {&s.storyTalent, "1141526", 2}} {
		values, err := data.MemospriteSkill(cyreneID, item.id, spriteLevel, item.n)
		if err != nil {
			return err
		}
		*item.dst = values
	}
	for _, item := range []struct {
		dst *[]float64
		id  string
		n   int
	}{{&s.start, "102", 1}, {&s.speed, "103", 4}} {
		values, err := data.Trace(cyreneID, item.id, item.n)
		if err != nil {
			return err
		}
		*item.dst = values
	}
	for _, item := range []struct {
		dst     *[]float64
		rank, n int
	}{{&s.rankOne, 1, 2}, {&s.rankTwo, 2, 4}, {&s.rankFour, 4, 2}, {&s.rankSix, 6, 3}} {
		if s.member.Eidolon >= item.rank {
			values, err := data.Rank(cyreneID, item.rank, item.n)
			if err != nil {
				return err
			}
			*item.dst = values
		}
	}
	if cone := s.member.Lightcone; cone.ID == 23052 {
		parameters, err := data.Cone(cone.ID, max(1, cone.Superimpose), 4)
		if err != nil {
			return err
		}
		s.cone = parameters
	}
	if s.storyTalent[1] < 1 || s.talent[3] < 1 || s.talent[4] < 1 {
		return fmt.Errorf("invalid Cyrene resource thresholds")
	}
	return nil
}

func (s *cyreneState) grantFuture() {
	for _, ally := range s.allies {
		s.future[character(ally)], s.future[memosprite(ally)] = true, true
	}
}

func (s *cyreneState) gain(b *battle, amount float64, reason string) {
	before := s.memories
	s.memories = min(int(s.talent[2]), s.memories+int(amount))
	if s.memories > before {
		b.event("energy", fmt.Sprintf("%s：【追忆】+%d → %d/%g", reason, s.memories-before, s.memories, s.talent[2]))
	}
}

func (s *cyreneState) addStory(b *battle, cause string) {
	s.story++
	b.event("story", fmt.Sprintf("【故事】+1（%s）→ %d", cause, s.story))
	threshold := int(s.storyTalent[1])
	if s.story >= threshold {
		s.story -= threshold
		b.event("story", fmt.Sprintf("【故事】达到 %d 点：德谬歌立即获得额外回合", threshold))
		b.schedule(s.sprite, b.now, true)
	}
}

func (s *cyreneState) ultimate(b *battle, actor Actor) {
	if s.strategy.UltOnReady != nil && !*s.strategy.UltOnReady || s.ultimates > 0 && !s.strategy.RepeatUltimateInRipple {
		return
	}
	cost := int(s.talent[3])
	if s.ripple {
		cost = int(s.talent[4])
	}
	if s.memories < cost {
		return
	}
	s.memories -= cost
	s.ultimates++
	s.ripple, s.fieldTurns = true, 0
	b.event("ultimate", fmt.Sprintf("终结技【诗的「◦」誓约的「∞」】：消耗 %d 点追忆，进入【往昔的涟漪】、结界永久化", cost))
	s.addStory(b, "施放终结技")
	if !s.summoned {
		s.summoned = true
		b.event("summon", "召唤忆灵【德谬歌】：生命上限为昔涟的 100%，立即获得额外回合")
		s.addStory(b, "德谬歌被召唤")
		b.schedule(s.sprite, b.now, true)
	}
	if actor.CID == cyreneID {
		s.pending = false
		b.activateAlliesUltimates(cyreneID)
		b.event("ultimate", "激活全体队友的终结技")
	} else {
		s.pending = true
		b.event("ultimate", "激活全体队友的终结技（延迟到昔涟的回合）")
	}
	if s.rankSix != nil && s.ultimates == 1 {
		b.advanceAllies(s.rankSix[0])
		b.event("advance", fmt.Sprintf("R6：首次终结技，全队行动提前 %.0f%%", s.rankSix[0]*100))
	}
}

func (s *cyreneState) act(b *battle) {
	s.turns++
	if s.fieldTurns > 0 {
		s.fieldTurns--
		if s.fieldTurns == 0 {
			b.event("field", "战技结界持续回合结束")
		}
	}
	if s.pending {
		s.pending = false
		b.activateAlliesUltimates(cyreneID)
		b.event("ultimate", "激活全体队友的终结技（补做）")
	}
	s.ultimate(b, s.owner)
	switch {
	case s.ripple:
		b.dealScaled("hp", hit{s.owner, "向着爱与明天♪·指定目标", s.enhanced[2], 1, false, false},
			hit{s.owner, "向着爱与明天♪·敌方全体", s.enhanced[0], 1, true, false})
		b.event("action", "强化普攻【向着爱与明天♪】")
		s.gain(b, s.enhanced[1], "强化普攻")
	case (s.turns-1)%max(1, s.strategy.SkillEvery) == 0:
		b.event("action", "战技【盛放吧，来世的乐土】")
		s.fieldTurns = int(s.skill[1])
		b.event("field", fmt.Sprintf("展开结界（%d 回合，每次伤害追加 %.0f%% 真实伤害）", s.fieldTurns, s.skill[0]*100))
		s.gain(b, s.skill[2], "战技")
	default:
		b.dealScaled("hp", hit{s.owner, "看，希望的起始！", s.basic[0], 1, false, false})
		b.event("action", "普攻【看，希望的起始！】")
		s.gain(b, s.basic[1], "普攻")
	}
	s.ultimate(b, s.owner)
	s.grantFuture()
}

func (s *cyreneState) actSprite(b *battle) {
	if s.member.Panel.MemospriteHP <= 0 {
		return
	}
	if s.strategy.SpriteOpener == "support" {
		for _, ally := range s.allies {
			if !s.buffed[ally] {
				s.buffed[ally] = true
				detail := ""
				if s.cone != nil {
					s.blank, detail = true, "：获得【空白】"
				}
				b.event("memosprite", fmt.Sprintf("德谬歌施放忆灵技【此诗，献予一切生命】→ %s%s（R2 已增益 %d 名队友）", ally, detail, len(s.buffed)))
				return
			}
		}
	}
	hits := []hit{{s.sprite, "花与箭的舞曲", s.attack[0], 1, true, false}}
	extra := min(3, len(s.sources))
	multiplier := s.storyTalent[0]
	if s.rankFour != nil {
		multiplier *= 1 + s.rankFour[0]*float64(s.poemStacks)
	}
	for i := 0; i < extra; i++ {
		hits = append(hits, hit{s.sprite, "献予「真我」之诗·追加", multiplier, 1, false, false})
	}
	if s.rankOne != nil {
		hits = append(hits, hit{s.sprite, "花与箭的舞曲·R1追加弹射", s.attack[0], 1, true, false})
	}
	s.poem = s.cone != nil
	b.dealScaled("memospriteHp", hits...)
	if s.rankOne != nil {
		s.gain(b, s.rankOne[0], "R1：花与箭的舞曲")
	}
	if s.rankFour != nil {
		s.poemStacks = min(int(s.rankFour[1]), s.poemStacks+1)
	}
	s.triggers++
	if s.rankSix != nil && s.triggers == 1 {
		b.event("debuff", fmt.Sprintf("R6：首次触发【真我之诗】，德谬歌造成的伤害无视 %.0f%% 防御", s.rankSix[1]*100))
	}
	if s.rankSix != nil && s.triggers == 2 {
		b.advanceAllies(s.rankSix[2])
		b.event("advance", fmt.Sprintf("R6：第 2 次触发【真我之诗】，全队行动提前 %.0f%%", s.rankSix[2]*100))
	}
	detail := "德谬歌施放忆灵技【花与箭的舞曲】"
	if extra > 0 {
		detail += fmt.Sprintf("（追加 %d 段）", extra)
	}
	if s.rankOne != nil {
		detail += "（R1 +6 追忆/追加弹射）"
	}
	if s.rankFour != nil {
		detail += fmt.Sprintf("（R4 %d 层）", s.poemStacks)
	}
	if s.cone != nil {
		detail += "：获得【诗行】"
	}
	b.event("memosprite", detail)
}

func (s *cyreneState) allyAct(b *battle, actor Actor) {
	if !s.future[actor] {
		return
	}
	s.future[actor] = false
	s.sources[actor.CID] = true
	s.gain(b, s.talent[0], fmt.Sprintf("队友 %s 消耗【未来】", actor.CID))
	s.ultimate(b, actor)
}

func (s *cyreneState) panelSpeed() float64 {
	if s.member.Panel.Speed > 0 {
		return s.member.Panel.Speed
	}
	return s.member.Speed
}

func (s *cyreneState) teamFactors(b *battle, factors *combat.Factors) {
	factors.DamageBonus += s.talent[1]
	if s.panelSpeed() >= s.speed[0] {
		factors.DamageBonus += s.speed[3]
	}
	if s.cone != nil {
		both := 1.0
		if s.blank && s.poem {
			both += s.cone[3]
		}
		if s.blank {
			factors.Vulnerability += s.cone[2] * both
		}
		if s.poem {
			panel := b.actors[b.index[cyreneID]].member.Panel
			critRate := min(1, max(0, panel.CritRate))
			factors.DamageBonus += critRate * s.cone[1] * both / (1 + critRate*panel.CritDamage)
		}
	}
	if s.ripple || s.fieldTurns > 0 {
		bonus := 0.0
		if s.rankTwo != nil {
			bonus = min(s.rankTwo[2]*float64(len(s.buffed)), s.rankTwo[3])
		}
		factors.IndependentMultiplier *= 1 + s.skill[0]*(1+bonus)
	}
}

func (s *cyreneState) selfFactors(actor Actor, factors *combat.Factors) {
	factors.ResistancePenetration += min(max(0, s.panelSpeed()-s.speed[0]), s.speed[2]) * s.speed[1]
	if s.ripple {
		factors.CritRate += s.ult[2]
	}
	if actor == s.sprite && s.rankSix != nil && s.triggers > 0 {
		factors.DefenseReduction += s.rankSix[1]
	}
}

func (s *cyreneState) baseScaling(scaling string, base float64) float64 {
	if s.summoned && (scaling == "hp" || scaling == "memospriteHp") {
		return base * (1 + s.spriteTalent[0])
	}
	return base
}
