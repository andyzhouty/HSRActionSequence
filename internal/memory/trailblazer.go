package memory

import (
	"fmt"
	"math"

	"hsractionsequence/internal/gamedata"
)

type TrailblazerStrategy struct {
	BasicLevel      int      `json:"basicLevel,omitempty"`
	SkillLevel      int      `json:"skillLevel,omitempty"`
	UltimateLevel   int      `json:"ultimateLevel,omitempty"`
	MemospriteLevel int      `json:"memospriteLevel,omitempty"`
	SupportTarget   *Actor   `json:"supportTarget,omitempty"`
	InitialEnergy   *float64 `json:"initialEnergy,omitempty"`
	Technique       *bool    `json:"technique,omitempty"`
	SkillEvery      int      `json:"skillEvery,omitempty"`
	UltimateOnReady *bool    `json:"ultimateOnReady,omitempty"`
}

type trailblazerState struct {
	member   Member
	strategy TrailblazerStrategy
	owner    Actor
	sprite   Actor
	target   Actor

	energy, charge, chargeRemainder float64
	turns, epic, supportTurns       int
	summoned, casting, rankTwoUsed  bool

	basic, skill, ult, enhanced, talent, spriteAttack, spriteCrit, spriteSupport []float64
	spriteEcho, initialSummon                                                    float64
	firstTrace, attackTrace, supportTrace, epicTrace, technique                  []float64
	rankOne, rankTwo, rankFour                                                   []float64
	attackEnergy, supportEnergy                                                  float64
}

func newTrailblazer(data *gamedata.DamageMetadata, m Member, team []Member) (adapter, error) {
	s := &trailblazerState{member: m, owner: character(m.CID), sprite: memosprite(m.CID), target: character(m.CID), energy: 80}
	firstAlly := ""
	for _, ally := range team {
		// The legacy adapter reads the values of an object keyed by numeric CIDs.
		if ally.CID != m.CID && (firstAlly == "" || ally.CID < firstAlly) {
			firstAlly = ally.CID
		}
	}
	if firstAlly != "" {
		s.target = character(firstAlly)
	}
	if m.Trailblazer != nil {
		s.strategy = *m.Trailblazer
	}
	if s.strategy.InitialEnergy != nil {
		s.energy = *s.strategy.InitialEnergy
	}
	if s.strategy.SupportTarget != nil {
		s.target = *s.strategy.SupportTarget
	}
	validTarget := false
	for _, ally := range team {
		validTarget = validTarget || ally.CID == s.target.CID
	}
	if !validTarget || s.target.Kind != "character" && s.target.Kind != "memosprite" {
		return adapter{}, fmt.Errorf("memory support target must be a team member or their memosprite")
	}
	if !finite(s.energy) || s.energy < 0 || s.energy > 160 || s.strategy.SkillEvery < 0 {
		return adapter{}, fmt.Errorf("invalid trailblazer starting energy or skill frequency")
	}
	if err := s.load(data); err != nil {
		return adapter{}, err
	}
	if m.MemospriteOnField {
		s.summon()
	}
	return adapter{
		begin: s.begin, act: s.act, actSprite: s.actSprite,
		initial: s.firstTrace[0], spriteSpeed: s.talent[0], spriteOnField: func() bool { return s.summoned },
		energyGain: s.onEnergy, turnStart: s.turnStart, turnEnd: s.turnEnd,
		allyAct: s.allyAct, skillUsed: s.skillUsed, critDamage: s.critDamage, critRate: s.critRate, onDamage: s.onDamage,
		forceUltimate: func(b *battle) { s.castUltimate(b, true) },
		restoreEnergy: func(amount float64) float64 {
			before := s.energy
			s.energy = min(160, s.energy+amount)
			return s.energy - before
		},
	}, nil
}

func (s *trailblazerState) load(data *gamedata.DamageMetadata) error {
	const spritePrefix = "18007"
	cid := s.member.CID
	level := func(v, fallback int) int {
		if v == 0 {
			return fallback
		}
		return v
	}
	basicLevel := level(s.strategy.BasicLevel, 6)
	skillLevel := level(s.strategy.SkillLevel, 10)
	ultLevel := level(s.strategy.UltimateLevel, skillLevel)
	spriteAttackLevel := level(s.strategy.MemospriteLevel, 6)
	spriteSupportLevel := level(s.strategy.MemospriteLevel, 10)
	spriteCritLevel := level(s.strategy.MemospriteLevel, 6)
	var err error
	load := func(target *[]float64, params []float64, e error) {
		*target = params
		if err == nil {
			err = e
		}
	}
	for _, row := range []struct {
		out      *[]float64
		suffix   string
		level, n int
	}{{&s.basic, "01", basicLevel, 1}, {&s.skill, "02", skillLevel, 2}, {&s.ult, "03", ultLevel, 2}, {&s.talent, "04", skillLevel, 3},
		{&s.enhanced, "08", basicLevel, 3}, {&s.technique, "07", 1, 3}} {
		params, e := data.Skill(cid, row.suffix, row.level, row.n)
		load(row.out, params, e)
	}
	for _, row := range []struct {
		out    *[]float64
		suffix string
		n      int
	}{{&s.firstTrace, "101", 2}, {&s.attackTrace, "102", 1}, {&s.supportTrace, "103", 4}, {&s.epicTrace, "501", 1}} {
		params, e := data.Trace(cid, row.suffix, row.n)
		load(row.out, params, e)
	}
	for _, row := range []struct {
		out      *[]float64
		suffix   string
		level, n int
	}{{&s.spriteAttack, "01", spriteAttackLevel, 3}, {&s.spriteCrit, "03", spriteCritLevel, 2}, {&s.spriteSupport, "07", spriteSupportLevel, 3}} {
		params, e := data.MemospriteSkill(cid, spritePrefix+row.suffix, row.level, row.n)
		load(row.out, params, e)
	}
	for _, row := range []struct {
		out     *[]float64
		rank, n int
	}{{&s.rankOne, 1, 1}, {&s.rankTwo, 2, 1}, {&s.rankFour, 4, 2}} {
		if s.member.Eidolon >= row.rank {
			params, e := data.Rank(cid, row.rank, row.n)
			load(row.out, params, e)
		}
	}
	s.attackEnergy = data.MemospriteSkillEnergy(cid, spritePrefix+"01")
	s.supportEnergy = data.MemospriteSkillEnergy(cid, spritePrefix+"07")
	summon, summonErr := data.MemospriteSkill(cid, spritePrefix+"05", spriteSupportLevel, 1)
	echo, echoErr := data.MemospriteSkill(cid, spritePrefix+"07", spriteAttackLevel, 1)
	if err != nil {
		return err
	}
	if summonErr != nil {
		return summonErr
	}
	if echoErr != nil {
		return echoErr
	}
	if s.talent[0] <= 0 || s.talent[2] <= 0 || s.supportTrace[1] <= 0 {
		return fmt.Errorf("invalid trailblazer speed or conversion coefficients")
	}
	s.spriteEcho, s.initialSummon = echo[0], summon[0]
	return nil
}

func (s *trailblazerState) summon() bool {
	if s.summoned {
		return false
	}
	s.summoned = true
	s.addCharge(s.firstTrace[1] + s.initialSummon)
	return true
}

func (s *trailblazerState) addCharge(delta float64) {
	if s.summoned {
		s.charge = min(1, s.charge+delta)
	}
}

func (s *trailblazerState) ready(b *battle) {
	if s.charge >= 1-1e-9 {
		b.advance(s.sprite, 1)
	}
}

func (s *trailblazerState) gain(b *battle, base float64) {
	before := s.energy
	s.energy = min(160, s.energy+base*s.member.Panel.EnergyRegen)
	amount := s.energy - before
	b.event("energy", fmt.Sprintf("记忆主回能%.3f，当前%.3f/160", amount, s.energy))
	b.energyGained(amount)
}

func (s *trailblazerState) ultimate(b *battle) {
	s.castUltimate(b, false)
}

func (s *trailblazerState) castUltimate(b *battle, forced bool) {
	if s.casting || !forced && (s.energy < 160-1e-9 || s.strategy.UltimateOnReady != nil && !*s.strategy.UltimateOnReady) || b.err != nil {
		return
	}
	s.casting = true
	if !forced {
		s.energy -= 160
	}
	s.summon()
	s.addCharge(s.ult[1])
	s.epic = min(int(s.epicTrace[0]), s.epic+1)
	b.event("记忆主Q", fmt.Sprintf("史诗%d，迷迷充能%.1f%%", s.epic, s.charge*100))
	b.deal(hit{s.sprite, "一起上吧，迷迷！", s.ult[0], 1, true, s.member.Eidolon >= 6})
	s.gain(b, 5)
	s.ready(b)
	s.casting = false
}

func (s *trailblazerState) begin(b *battle) {
	if s.strategy.Technique == nil || *s.strategy.Technique {
		b.deal(hit{s.owner, "记忆如往日重现", s.technique[2], 1, true, false})
		b.event("记忆主秘技", "敌方行动延后50%；无敌方行动队列时仅记录效果")
	}
	s.ultimate(b)
}

func (s *trailblazerState) act(b *battle) {
	s.turns++
	s.ultimate(b)
	switch {
	case s.epic > 0 && s.summoned:
		s.epic--
		b.deal(hit{s.owner, "明天，一同写下！·开拓者", s.enhanced[0], 1, true, false}, hit{s.sprite, "明天，一同写下！·迷迷", s.enhanced[1], 1, true, false})
		s.addCharge(s.enhanced[2])
		s.gain(b, 30)
	case !s.summoned || (s.turns-1)%max(1, s.strategy.SkillEvery) == 0:
		if !s.summon() {
			s.addCharge(s.skill[1])
		}
		b.event("记忆主E", fmt.Sprintf("召唤/治疗迷迷，充能%.1f%%", s.charge*100))
		s.gain(b, 30)
	default:
		b.deal(hit{s.owner, "包在我身上！", s.basic[0], 1, false, false})
		s.gain(b, 20)
	}
	s.ultimate(b)
	s.ready(b)
}

func (s *trailblazerState) actSprite(b *battle) {
	if s.charge >= 1-1e-9 {
		s.charge, s.supportTurns = 0, int(s.spriteSupport[1])
		b.event("迷迷声援", fmt.Sprintf("目标%s:%s，持续%d回合", s.target.CID, s.target.Kind, s.supportTurns))
		if s.target != s.sprite {
			b.advance(s.target, s.spriteSupport[2])
		}
		s.gain(b, s.supportEnergy)
	} else {
		b.deal(hit{s.sprite, "坏人！麻烦！·弹射", s.spriteAttack[0], int(s.spriteAttack[1]), false, false},
			hit{s.sprite, "坏人！麻烦！·全体", s.spriteAttack[2], 1, true, false})
		s.addCharge(s.attackTrace[0])
		s.gain(b, s.attackEnergy)
	}
	s.ultimate(b)
	s.ready(b)
}

func (s *trailblazerState) onEnergy(b *battle, amount float64) {
	if s.summoned {
		energy := s.chargeRemainder + amount
		unit := s.talent[2]
		ticks := math.Floor((energy + 1e-9) / unit)
		s.chargeRemainder = max(0, energy-ticks*unit)
		s.addCharge(ticks * .01)
	}
	s.ready(b)
	s.ultimate(b)
}

func (s *trailblazerState) critDamage(b *battle) float64 {
	if !s.summoned {
		return 0
	}
	return b.actors[b.index[s.member.CID]].member.Panel.CritDamage*s.spriteCrit[0] + s.spriteCrit[1]
}

func (s *trailblazerState) supported(actor Actor) bool {
	return s.supportTurns > 0 && actor.CID == s.target.CID && (actor.Kind == s.target.Kind || s.member.Eidolon >= 1)
}

func (s *trailblazerState) critRate(actor Actor) float64 {
	if s.member.Eidolon >= 1 && s.supported(actor) {
		return s.rankOne[0]
	}
	return 0
}

func (s *trailblazerState) onDamage(b *battle, row Row, trueDamage bool) {
	if trueDamage || !s.supported(row.Actor) {
		return
	}
	energyMax := float64(b.data.Characters[row.Actor.CID].UltimateCost)
	trace := s.supportTrace
	ratio := min(trace[3], math.Floor(max(0, energyMax-trace[0])/trace[1])*trace[2]) + s.spriteEcho
	if s.member.Eidolon >= 4 && energyMax == 0 {
		ratio += s.rankFour[1]
	}
	b.record(s.sprite, "迷迷的声援·真实伤害", row.Damage*ratio, true)
}

func (s *trailblazerState) turnStart(actor Actor) {
	if actor == s.owner {
		s.rankTwoUsed = false
	}
}

func (s *trailblazerState) turnEnd(actor Actor) {
	if actor == s.target && s.supportTurns > 0 {
		s.supportTurns--
	}
}

func (s *trailblazerState) allyAct(b *battle, actor Actor) {
	if s.member.Eidolon >= 2 && actor.Kind == "memosprite" && actor != s.sprite && !s.rankTwoUsed {
		s.rankTwoUsed = true
		s.gain(b, s.rankTwo[0])
		s.ultimate(b)
	}
}

func (s *trailblazerState) skillUsed(b *battle, actor Actor) {
	if s.member.Eidolon >= 4 && actor.Kind == "character" && b.data.Characters[actor.CID].UltimateCost == 0 {
		s.addCharge(s.rankFour[0])
		s.ready(b)
	}
}
