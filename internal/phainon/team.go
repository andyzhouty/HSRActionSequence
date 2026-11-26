// Package phainon settles Phainon's attacks, domain and supported ally buffs.
package phainon

import (
	"fmt"
	"math"

	"hsractionsequence/internal/combat"
	"hsractionsequence/internal/gamedata"
)

const TeamName = "phainon-bronya-sparkle-robin"
const CerydraTeamName = "phainon-bronya-cerydra-robin"

type slot int

const (
	white slot = iota
	bronya
	flex
	robin
	enemy
	noActor
)

type Panel struct {
	Speed         float64     `json:"speed,omitempty"`
	Attack        float64     `json:"attack"`
	BaseAttack    float64     `json:"baseAttack"`
	CritRate      float64     `json:"critRate"`
	CritDamage    float64     `json:"critDamage"`
	DamageBonus   float64     `json:"damageBonus,omitempty"`
	Eidolon       int         `json:"eidolon,omitempty"`
	Technique     bool        `json:"technique,omitempty"`
	Enhanced      bool        `json:"enhanced,omitempty"`
	LightCone     int         `json:"lightCone,omitempty"`
	Refinement    int         `json:"refinement,omitempty"`
	Sets          map[int]int `json:"sets,omitempty"`
	BreakEffect   float64     `json:"breakEffect,omitempty"`
	EnergyRegen   float64     `json:"energyRegen,omitempty"`
	InitialEnergy *float64    `json:"initialEnergy,omitempty"`
	BasicLevel    int         `json:"basicLevel,omitempty"`
	SkillLevel    int         `json:"skillLevel,omitempty"`
	UltimateLevel int         `json:"ultimateLevel,omitempty"`
	TalentLevel   int         `json:"talentLevel,omitempty"`
}

type Config struct {
	Phainon               Panel    `json:"phainon"`
	Bronya                Panel    `json:"bronya"`
	Support               Panel    `json:"support"`
	Robin                 Panel    `json:"robin"`
	EnemyCount            int      `json:"enemyCount,omitempty"`
	TargetIndex           *int     `json:"targetIndex,omitempty"`
	EnemyLevel            int      `json:"enemyLevel,omitempty"`
	AttackerLevel         int      `json:"attackerLevel,omitempty"`
	Resistance            float64  `json:"resistance,omitempty"`
	ResistancePenetration float64  `json:"resistancePenetration,omitempty"`
	Vulnerability         float64  `json:"vulnerability,omitempty"`
	Weaken                float64  `json:"weaken,omitempty"`
	DamageReduction       float64  `json:"damageReduction,omitempty"`
	DefenseReduction      float64  `json:"defenseReduction,omitempty"`
	DefenseIgnore         float64  `json:"defenseIgnore,omitempty"`
	IndependentMultiplier *float64 `json:"independentMultiplier,omitempty"`
	ToughnessBroken       bool     `json:"toughnessBroken,omitempty"`
	InitialSkillPoints    *int     `json:"initialSkillPoints,omitempty"`
	InitialSparkleStacks  int      `json:"initialSparkleStacks,omitempty"`
	HealingTrace          bool     `json:"healingTrace,omitempty"`
	MeritTarget           string   `json:"meritTarget,omitempty"`
	Limit                 float64  `json:"limit,omitempty"`
}

// Action is an ordered event. Before identifies a same-AV natural action whose
// turn has begun when the inserted Q resolves. Other inserted actions have
// Turn zero; domain turns use Domain and never tick allies' buff clocks.
type Action struct {
	Key           string  `json:"key"`
	AV            float64 `json:"av"`
	Actor         string  `json:"actor"`
	Skill         string  `json:"skill"`
	Turn          int     `json:"turn,omitempty"`
	Before        string  `json:"before,omitempty"`
	Domain        bool    `json:"domain,omitempty"`
	Final         bool    `json:"final,omitempty"`
	Target        string  `json:"target,omitempty"`
	TargetIndex   *int    `json:"targetIndex,omitempty"`
	Ruin          *int    `json:"ruin,omitempty"`
	CounterStacks *int    `json:"counterStacks,omitempty"`
	DisableDamage bool    `json:"disableDamage,omitempty"`
	NoSkillTarget bool    `json:"noSkillTarget,omitempty"`
}

type setup struct {
	Panel
	cap                                          float64
	a, e, q, talent, technique, t1, t2, t3, cone []float64
	energies                                     [3]float64
	ranks                                        [7][]float64
}

type Team struct {
	config                                Config
	actors                                [enemy]setup
	ids                                   [enemy]string
	ceria                                 bool
	attack, counter, meteor, domainTalent []float64
	factors                               combat.Factors
	targetIndex, spCap, initialSP         int
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

func New(data *gamedata.DamageMetadata, team string, c Config) (*Team, error) {
	ids := [enemy]string{"1408", "1101", "1306", "1309"}
	withCerydra := team == CerydraTeamName
	if withCerydra {
		ids[flex] = "1412"
	} else if team != TeamName {
		return nil, fmt.Errorf("unknown Phainon lineup %q", team)
	}
	if c.Limit == 0 {
		c.Limit = 300
	}
	if c.EnemyCount == 0 {
		c.EnemyCount = 1
	}
	if c.EnemyLevel == 0 {
		c.EnemyLevel = 95
	}
	if !finite(c.Limit) || c.Limit <= 0 || c.Limit > 3000 || c.EnemyCount < 1 || c.EnemyCount > 5 || c.EnemyLevel < 1 || c.EnemyLevel > 200 || c.AttackerLevel < 0 || c.AttackerLevel > 80 || c.InitialSparkleStacks < 0 || c.InitialSparkleStacks > 3 {
		return nil, fmt.Errorf("invalid Phainon scenario")
	}
	t := &Team{config: c, ids: ids, ceria: withCerydra, initialSP: 3, spCap: 7, targetIndex: c.EnemyCount / 2}
	if c.MeritTarget != "" && (!withCerydra || t.actor(c.MeritTarget) >= enemy) {
		return nil, fmt.Errorf("invalid opening merit target %q", c.MeritTarget)
	}
	if withCerydra {
		t.spCap = 5
	}
	if c.TargetIndex != nil {
		t.targetIndex = *c.TargetIndex
	}
	if c.InitialSkillPoints != nil {
		t.initialSP = *c.InitialSkillPoints
	}
	if t.targetIndex < 0 || t.targetIndex >= c.EnemyCount || t.initialSP < 0 || t.initialSP > t.spCap {
		return nil, fmt.Errorf("invalid target or initial skill points")
	}
	t.factors = combat.DefaultFactors()
	f := &t.factors
	f.EnemyLevel, f.ToughnessBroken = c.EnemyLevel, c.ToughnessBroken
	if c.AttackerLevel > 0 {
		f.AttackerLevel = c.AttackerLevel
	}
	f.Resistance, f.ResistancePenetration, f.Vulnerability = c.Resistance, c.ResistancePenetration, c.Vulnerability
	f.DefenseIgnore, f.DefenseReduction, f.Weaken, f.DamageReduction = c.DefenseIgnore, c.DefenseReduction, c.Weaken, c.DamageReduction
	if c.IndependentMultiplier != nil {
		f.IndependentMultiplier = *c.IndependentMultiplier
	}
	if !finite(f.Resistance) {
		return nil, fmt.Errorf("invalid enemy resistance")
	}
	for _, n := range []float64{f.ResistancePenetration, f.Vulnerability, f.DefenseReduction, f.DefenseIgnore, f.Weaken, f.DamageReduction, f.IndependentMultiplier} {
		if !finite(n) || n < 0 {
			return nil, fmt.Errorf("invalid enemy factors")
		}
	}
	var firstError error
	load := func(p []float64, err error) []float64 {
		if err != nil && firstError == nil {
			firstError = err
		}
		return p
	}
	rankLimits := [enemy]int{2, 4, 0, 1}
	if withCerydra {
		rankLimits[flex] = 6
	}
	for i, p := range [enemy]Panel{c.Phainon, c.Bronya, c.Support, c.Robin} {
		id := ids[i]
		for _, n := range []float64{p.Attack, p.BaseAttack, p.CritRate, p.CritDamage, p.DamageBonus, p.EnergyRegen, p.BreakEffect} {
			if !finite(n) || n < 0 {
				return nil, fmt.Errorf("invalid panel for %s", id)
			}
		}
		if p.Eidolon < 0 || p.Eidolon > rankLimits[i] || p.Enhanced && id != "1306" || ((i == int(white) || i == int(robin) || i == int(flex) && withCerydra) && (p.Attack <= 0 || p.BaseAttack <= 0)) {
			return nil, fmt.Errorf("invalid panel or unsupported eidolon for %s", id)
		}
		if p.BasicLevel == 0 {
			p.BasicLevel = 6
		}
		if p.SkillLevel == 0 {
			p.SkillLevel = 10
			if id == "1412" && p.Eidolon >= 3 {
				p.SkillLevel += 2
			}
		}
		if p.UltimateLevel == 0 {
			p.UltimateLevel = 10
			if id == "1101" && p.Eidolon >= 3 || id == "1412" && p.Eidolon >= 5 {
				p.UltimateLevel += 2
			}
		}
		if p.TalentLevel == 0 {
			p.TalentLevel = 10
			if id == "1101" && p.Eidolon >= 3 || id == "1412" && p.Eidolon >= 5 {
				p.TalentLevel += 2
			}
		}
		s := &t.actors[i]
		s.Panel = p
		s.cap = float64(data.Characters[id].UltimateCost)
		if s.cap <= 0 || p.InitialEnergy != nil && (!finite(*p.InitialEnergy) || *p.InitialEnergy < 0 || *p.InitialEnergy > s.cap) {
			return nil, fmt.Errorf("invalid energy for %s", id)
		}
		prefix := id
		if p.Enhanced {
			prefix = "11306"
		}
		skill := func(n string, level, count int) []float64 { return load(data.Skill(prefix, n, level, count)) }
		trace := func(n string, count int) []float64 { return load(data.Trace(prefix, n, count)) }
		loadRank := func(r, n int) {
			if p.Eidolon >= r {
				s.ranks[r] = load(data.Rank(id, r, n))
			}
		}
		for j, suffix := range []string{"01", "02", "03"} {
			s.energies[j] = data.SkillEnergy(prefix, suffix)
		}
		switch slot(i) {
		case white:
			s.a, s.e, s.q, s.talent = skill("01", p.BasicLevel, 1), skill("02", p.SkillLevel, 3), skill("03", p.UltimateLevel, 4), skill("04", p.TalentLevel, 4)
			s.technique, s.t1, s.t2, s.t3 = skill("07", 1, 4), trace("101", 2), trace("102", 2), trace("103", 2)
			t.attack, t.counter, t.meteor, t.domainTalent = skill("08", p.BasicLevel, 3), skill("09", p.SkillLevel, 5), skill("11", p.SkillLevel, 4), skill("05", p.TalentLevel, 4)
			loadRank(1, 5)
			loadRank(2, 2)
		case bronya:
			s.e, s.q, s.technique, s.t3 = skill("02", p.SkillLevel, 4), skill("03", p.UltimateLevel, 4), skill("07", 1, 2), trace("103", 1)
		case flex:
			if withCerydra {
				s.a, s.e, s.q, s.talent = skill("01", p.BasicLevel, 1), skill("02", p.SkillLevel, 5), skill("03", p.UltimateLevel, 2), skill("04", p.TalentLevel, 4)
				s.t1, s.t2, s.t3 = trace("101", 4), trace("102", 1), trace("103", 1)
				loadRank(1, 3)
				loadRank(2, 2)
				loadRank(4, 1)
				loadRank(6, 2)
			} else {
				qn, tn := 4, 4
				if p.Enhanced {
					qn, tn = 5, 2
					s.t1 = trace("101", 2)
				}
				s.e, s.q, s.talent, s.technique, s.t3 = skill("02", p.SkillLevel, 4), skill("03", p.UltimateLevel, qn), skill("04", p.TalentLevel, 4), skill("07", 1, 2), trace("103", tn)
			}
		case robin:
			s.e, s.q, s.talent = skill("02", p.SkillLevel, 2), skill("03", p.UltimateLevel, 6), skill("04", p.TalentLevel, 2)
			loadRank(1, 1)
		}
		if p.LightCone != 0 {
			if p.Refinement < 1 || p.Refinement > 5 {
				return nil, fmt.Errorf("invalid refinement for %s", id)
			}
			n := 0
			switch p.LightCone {
			case 23044:
				n = 3
			case 23003:
				n = 3
			case 23026:
				n = 5
			case 23019:
				n = 5
			case 21018, 21027, 21015: // already in static panel, or affects scheduling only
			default:
				return nil, fmt.Errorf("light cone %d is unsupported in Phainon replay; supply a stat-only panel with lightCone omitted", p.LightCone)
			}
			if n > 0 {
				s.cone = load(data.Cone(p.LightCone, p.Refinement, n))
			}
		}
	}
	if firstError != nil {
		return nil, firstError
	}
	return t, nil
}

func (t *Team) actor(cid string) slot {
	if cid == "enemy" {
		return enemy
	}
	for i, id := range t.ids {
		if id == cid {
			return slot(i)
		}
	}
	return noActor
}

func (t *Team) cid(id slot) string {
	if id == enemy {
		return "enemy"
	}
	if id >= noActor {
		return ""
	}
	return t.ids[id]
}
