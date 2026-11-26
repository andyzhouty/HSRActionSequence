package elation

import (
	"context"
	"fmt"
	"math"

	"hsractionsequence/internal/axissearch"
	"hsractionsequence/internal/gamedata"
)

const (
	TeamName    = "wolf-sparxie-pearl-star"
	YaoTeamName = "wolf-yao-pearl-star"
)

// Lineup resolves the named presets used by the CLI and checks their rosters.
// The four slots are also the order of energy and applause in a trace row.
func Lineup(name string) ([]string, bool) {
	switch name {
	case TeamName:
		return []string{"1506", "1501", "1503", "1511"}, true
	case YaoTeamName:
		return []string{"1506", "1502", "1503", "1511"}, true
	default:
		return nil, false
	}
}

type actorID int

const (
	wolf actorID = iota
	support
	pearl
	star
	actorCount
	system = actorCount
)

var names = [actorCount + 1]string{"银狼LV.999", "火花", "真珠", "虚照", "系统"}

type Profile struct {
	CID           string      `json:"cid"`
	Eidolon       int         `json:"eidolon"`
	BaseSpeed     float64     `json:"baseSpeed"`
	Speed         float64     `json:"speed"`
	Attack        float64     `json:"attack"`
	Defense       float64     `json:"defense"`
	CritRate      float64     `json:"critRate"`
	CritDamage    float64     `json:"critDamage"`
	Elation       float64     `json:"elation"`
	EffectRes     float64     `json:"effectRes,omitempty"`
	DamageBonus   float64     `json:"damageBonus,omitempty"`
	EnergyRegen   float64     `json:"energyRegen,omitempty"`
	InitialEnergy *float64    `json:"initialEnergy,omitempty"`
	BasicLevel    int         `json:"basicLevel,omitempty"`
	SkillLevel    int         `json:"skillLevel,omitempty"`
	UltimateLevel int         `json:"ultimateLevel,omitempty"`
	TalentLevel   int         `json:"talentLevel,omitempty"`
	ElationLevel  int         `json:"elationLevel,omitempty"`
	LightCone     int         `json:"lightCone,omitempty"`
	Refinement    int         `json:"refinement,omitempty"`
	Technique     bool        `json:"technique,omitempty"`
	Sets          map[int]int `json:"sets,omitempty"`
}

type Scenario struct {
	Profiles             []Profile `json:"profiles"`
	Limit                float64   `json:"limit,omitempty"`
	EnemyLevel           int       `json:"enemyLevel,omitempty"`
	EnemyCount           int       `json:"enemyCount,omitempty"`
	EnemySpeed           float64   `json:"enemySpeed,omitempty"`
	EnemyMaxHP           float64   `json:"enemyMaxHp,omitempty"`
	EnemyAttackDamage    float64   `json:"enemyAttackDamage,omitempty"`
	Resistance           float64   `json:"resistance,omitempty"`
	HiddenCap            int       `json:"hiddenCap,omitempty"`
	Box                  BoxConfig `json:"box,omitempty"`
	BasicPauseCuts       []int     `json:"basicPauseCuts,omitempty"`
	BoxCountsAsAttack    bool      `json:"boxCountsAsAttack,omitempty"`
	AhaBaseSpeedRule     string    `json:"ahaBaseSpeedRule,omitempty"`
	AhaDebt              bool      `json:"ahaDebt,omitempty"`
	ApplauseBeforeSkills bool      `json:"applauseBeforeSkills,omitempty"`
	AlwaysCrit           bool      `json:"alwaysCrit,omitempty"`
	ToughnessBroken      bool      `json:"toughnessBroken,omitempty"`
}

// Policy parameters are evaluated only against the current battle state.
type Policy struct {
	WolfUltMinScore   int       `json:"wolfUltMinScore,omitempty"`
	WolfUltPlan       []int     `json:"wolfUltPlan,omitempty"`
	WolfUltAt         []float64 `json:"wolfUltAt,omitempty"`
	WolfUltHold       *WolfHold `json:"wolfUltHold,omitempty"`
	WolfUltRushWindow float64   `json:"wolfUltRushWindow,omitempty"`
	SparxieJackpots   int       `json:"sparxieJackpots,omitempty"`
	PearlSkillEvery   int       `json:"pearlSkillEvery,omitempty"`
	StarSkillEvery    int       `json:"starSkillEvery,omitempty"`
	Blueprint         string    `json:"blueprint,omitempty"`
	Envoy             string    `json:"envoy,omitempty"`
	BlueprintApplause bool      `json:"blueprintApplause,omitempty"`
	WolfUltBeforeAha  bool      `json:"wolfUltBeforeAha,omitempty"`
	YaoUltTiming      string    `json:"yaoUltTiming,omitempty"`
}

type WolfHold struct {
	RequireAscended bool     `json:"requireAscended,omitempty"`
	MinDelayAV      float64  `json:"minDelayAv,omitempty"`
	MaxHoldAV       *float64 `json:"maxHoldAv,omitempty"`
}

type policy struct {
	Policy
	blueprint, envoy actorID
}

type Team struct {
	scenario  Scenario
	setup     [actorCount]actorSetup
	order     [actorCount]actorID
	rules     ResourceRules
	baseAha   float64
	withYao   bool
	pauseCuts [3]int
}

func (t *Team) name(id actorID) string {
	if id == support && t.withYao {
		return "爻光"
	}
	return names[id]
}

type actorSetup struct {
	Profile
	maximum                                                                               float64
	a, e, q, talent, technique, enhanced, interaction, elation, elation2, ascension, debt []float64
	t1, t2, t3, cone                                                                      []float64
	rank                                                                                  [7][]float64
}

func (p actorSetup) set(id, pieces int) bool { return p.Sets[id] >= pieces }

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

func NewTeam(data *gamedata.DamageMetadata, scenario Scenario) (*Team, error) {
	return NewNamedTeam(data, TeamName, scenario)
}

func NewNamedTeam(data *gamedata.DamageMetadata, name string, scenario Scenario) (*Team, error) {
	cids, ok := Lineup(name)
	if !ok {
		return nil, fmt.Errorf("unsupported elation team %q", name)
	}
	if scenario.Limit == 0 {
		scenario.Limit = 300
	}
	if scenario.EnemyLevel == 0 {
		scenario.EnemyLevel = 95
	}
	if scenario.EnemyCount == 0 {
		scenario.EnemyCount = 1
	}
	if scenario.EnemySpeed == 0 {
		scenario.EnemySpeed = 132
	}
	if scenario.Limit <= 0 || scenario.Limit > 1200 || scenario.EnemyLevel < 1 || scenario.EnemyLevel > 150 || scenario.EnemyCount < 1 || scenario.EnemyCount > 5 || scenario.EnemySpeed <= 0 || scenario.EnemySpeed > 1000 ||
		!finite(scenario.Limit) || !finite(scenario.EnemySpeed) || !finite(scenario.Resistance) || !finite(scenario.EnemyMaxHP) || scenario.EnemyMaxHP < 0 || !finite(scenario.EnemyAttackDamage) || scenario.EnemyAttackDamage < 0 {
		return nil, fmt.Errorf("invalid elation training dummy or AV window")
	}
	if len(scenario.Profiles) != int(actorCount) {
		return nil, fmt.Errorf("%s needs four profiles", name)
	}
	t := Team{scenario: scenario, baseAha: 80, withYao: name == YaoTeamName}
	t.pauseCuts = [3]int{25, 50, 75}
	if len(scenario.BasicPauseCuts) > 0 {
		if len(scenario.BasicPauseCuts) != 3 {
			return nil, fmt.Errorf("basicPauseCuts needs three ascending hit counts below 100")
		}
		previous := 0
		for i, cut := range scenario.BasicPauseCuts {
			if cut <= previous || cut >= 100 {
				return nil, fmt.Errorf("basicPauseCuts needs three ascending hit counts below 100")
			}
			t.pauseCuts[i], previous = cut, cut
		}
	}
	var seen [actorCount]bool
	var errorFromData error
	load := func(p []float64, err error) []float64 {
		if err != nil && errorFromData == nil {
			errorFromData = err
		}
		return p
	}
	for index, p := range scenario.Profiles {
		id := actorCount
		for i, cid := range cids {
			if p.CID == cid {
				id = actorID(i)
				break
			}
		}
		if id == actorCount || seen[id] {
			return nil, fmt.Errorf("unsupported or duplicate elation profile %q", p.CID)
		}
		seen[id], t.order[index] = true, id
		if p.Eidolon < 0 || p.Eidolon > 6 || p.Speed <= 0 || p.Speed > 1000 || p.BaseSpeed <= 0 || p.Attack <= 0 || (id == pearl && p.Defense <= 0) || p.EnergyRegen < 0 || p.CritRate < 0 || p.CritDamage < 0 || p.Elation < 0 || p.EffectRes < 0 || p.DamageBonus < 0 {
			return nil, fmt.Errorf("invalid panel for %s", p.CID)
		}
		for _, v := range []float64{p.Speed, p.BaseSpeed, p.Attack, p.Defense, p.EnergyRegen, p.CritRate, p.CritDamage, p.Elation, p.EffectRes, p.DamageBonus} {
			if !finite(v) {
				return nil, fmt.Errorf("non-finite stat for %s", p.CID)
			}
		}
		if p.InitialEnergy != nil && (!finite(*p.InitialEnergy) || *p.InitialEnergy < 0) {
			return nil, fmt.Errorf("invalid initial energy for %s", p.CID)
		}
		if p.BasicLevel == 0 {
			p.BasicLevel = 6
			if p.Eidolon >= 3 {
				p.BasicLevel++
			}
		}
		if p.SkillLevel == 0 {
			p.SkillLevel = 10
			if p.Eidolon >= 3 && id < pearl || p.Eidolon >= 5 && id >= pearl {
				p.SkillLevel += 2
			}
		}
		if p.UltimateLevel == 0 {
			p.UltimateLevel = 10
			if p.Eidolon >= 5 && id < pearl || p.Eidolon >= 3 && id >= pearl {
				p.UltimateLevel += 2
			}
		}
		if p.TalentLevel == 0 {
			p.TalentLevel = 10
			if p.Eidolon >= 5 {
				p.TalentLevel += 2
			}
		}
		if p.ElationLevel == 0 {
			p.ElationLevel = 10
			if p.Eidolon >= 3 {
				p.ElationLevel++
			}
			if p.Eidolon >= 5 {
				p.ElationLevel++
			}
		}
		a := &t.setup[id]
		a.Profile = p
		a.maximum = float64(data.Characters[p.CID].UltimateCost)
		if a.maximum <= 0 && (id == support || id == pearl) {
			return nil, fmt.Errorf("missing ultimate cost for %s", p.CID)
		}
		skill := func(suffix string, level, n int) []float64 { return load(data.Skill(p.CID, suffix, level, n)) }
		trace := func(suffix string, n int) []float64 { return load(data.Trace(p.CID, suffix, n)) }
		switch id {
		case wolf:
			a.a, a.e, a.q, a.talent = skill("01", p.BasicLevel, 1), skill("02", p.SkillLevel, 2), skill("03", p.UltimateLevel, 7), skill("04", p.TalentLevel, 6)
			a.enhanced, a.elation2, a.t1 = skill("08", p.BasicLevel, 8), skill("21", p.ElationLevel, 2), trace("101", 5)
		case support:
			if t.withYao {
				a.a, a.e, a.q, a.talent = skill("01", p.BasicLevel, 2), skill("02", p.SkillLevel, 3), skill("03", p.UltimateLevel, 4), skill("04", p.TalentLevel, 1)
				a.elation, a.t1 = skill("20", p.ElationLevel, 6), trace("101", 5)
			} else {
				a.a, a.q, a.talent = skill("01", p.BasicLevel, 1), skill("03", p.UltimateLevel, 3), skill("04", p.TalentLevel, 4)
				a.technique, a.enhanced, a.interaction = skill("07", 1, 2), skill("08", p.BasicLevel, 2), skill("09", 10, 5)
				a.elation, a.t1, a.t3 = skill("20", p.ElationLevel, 4), trace("101", 4), trace("103", 2)
			}
		case pearl:
			a.a, a.e, a.q, a.talent = skill("01", p.BasicLevel, 1), skill("02", p.SkillLevel, 3), skill("03", p.UltimateLevel, 8), skill("04", p.TalentLevel, 5)
			a.technique, a.enhanced, a.elation = skill("07", 1, 2), skill("08", p.BasicLevel, 5), skill("20", p.ElationLevel, 4)
			a.t1, a.t2, a.t3 = trace("101", 6), trace("102", 3), trace("103", 1)
		case star:
			a.a, a.e, a.q, a.talent = skill("01", p.BasicLevel, 1), skill("02", p.SkillLevel, 2), skill("03", p.UltimateLevel, 6), skill("04", p.TalentLevel, 11)
			a.technique, a.elation, a.debt = skill("07", 1, 1), skill("20", p.ElationLevel, 2), skill("31", 1, 3)
			a.t1, a.t3 = trace("101", 3), trace("103", 5)
		}
		for _, rank := range [...]int{1, 2, 4, 6} {
			if p.Eidolon >= rank {
				a.rank[rank] = load(data.Rank(p.CID, rank, 0))
			}
		}
		if p.LightCone != 0 {
			if p.Refinement <= 0 || p.Refinement > 5 {
				return nil, fmt.Errorf("invalid refinement for %s", p.CID)
			}
			var n int
			switch p.LightCone {
			case 23057:
				n = 4
			case 23053:
				if id != support || t.withYao {
					return nil, fmt.Errorf("23053 party effect requires Sparxie as the wearer")
				}
				n = 7
			case 23055:
				if id != pearl {
					return nil, fmt.Errorf("23055 effect requires Pearl as the wearer")
				}
				n = 5
			case 23065:
				if id != star {
					return nil, fmt.Errorf("23065 effect requires Star Aha as the wearer")
				}
				n = 4
			case 23054:
				n = 6
			case 23044:
				n = 1 // Static base SPD is already in the supplied panel.
			case 23058, 21064:
				n = 3
			default:
				return nil, fmt.Errorf("elation cone %d is not migrated; use 0 for a stat-only panel", p.LightCone)
			}
			a.cone = load(data.Cone(p.LightCone, p.Refinement, n))
		}
	}
	if errorFromData != nil {
		return nil, errorFromData
	}
	ascension := 1
	if t.setup[star].Eidolon >= 2 {
		ascension = 2
	}
	ascensionCounts := [actorCount]int{3, 5, 3, 3}
	if t.withYao {
		ascensionCounts[support] = 4
	}
	for id, n := range ascensionCounts {
		t.setup[id].ascension = load(data.Skill(cids[id], "29", ascension, n))
	}
	if errorFromData != nil {
		return nil, errorFromData
	}
	switch scenario.AhaBaseSpeedRule {
	case "", "fixed80":
	case "starInParty":
		t.baseAha = t.setup[star].BaseSpeed
	default:
		return nil, fmt.Errorf("unknown Aha base speed rule %q", scenario.AhaBaseSpeedRule)
	}
	w, f := t.setup[wolf], t.setup[support]
	rc := ResourceConfig{WolfEidolon: w.Eidolon, SparxieEidolon: f.Eidolon, StarEidolon: t.setup[star].Eidolon, Participants: 4, HiddenCap: scenario.HiddenCap, Box: scenario.Box,
		WolfUltimateLevel: w.UltimateLevel, WolfElationLevel: w.ElationLevel, SparxieUltimateLevel: f.UltimateLevel, SparxieElationLevel: f.ElationLevel, OmitSparxie: t.withYao}
	if w.LightCone == 23057 {
		rc.WolfRefinement = w.Refinement
	}
	if f.LightCone == 23053 {
		rc.SparxieRefinement = f.Refinement
	}
	var err error
	t.rules, err = NewResourceRules(data, rc)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (t *Team) compilePolicy(p Policy) (policy, error) {
	if p.WolfUltMinScore == 0 {
		p.WolfUltMinScore = t.rules.wolfCost
	}
	if t.withYao {
		if p.SparxieJackpots != 0 {
			return policy{}, fmt.Errorf("sparxieJackpots requires the Sparxie lineup")
		}
		if p.YaoUltTiming == "" {
			p.YaoUltTiming = "immediate"
		}
		if p.YaoUltTiming != "immediate" && p.YaoUltTiming != "score240" {
			return policy{}, fmt.Errorf("unknown Yao ultimate timing %q", p.YaoUltTiming)
		}
	} else if p.WolfUltBeforeAha || p.YaoUltTiming != "" {
		return policy{}, fmt.Errorf("wolfUltBeforeAha and yaoUltTiming require the Yao lineup")
	} else if p.SparxieJackpots == 0 {
		p.SparxieJackpots = 1
	}
	if p.PearlSkillEvery == 0 {
		p.PearlSkillEvery = 3
	}
	if p.StarSkillEvery == 0 {
		p.StarSkillEvery = 1
	}
	if p.WolfUltMinScore < t.rules.wolfCost || p.WolfUltMinScore > t.rules.ascendedHiddenCap || (!t.withYao && (p.SparxieJackpots < 1 || p.SparxieJackpots > 3)) || p.PearlSkillEvery < 1 || p.StarSkillEvery < 1 || !finite(p.WolfUltRushWindow) || p.WolfUltRushWindow < 0 {
		return policy{}, fmt.Errorf("invalid policy thresholds or intervals")
	}
	for _, value := range p.WolfUltPlan {
		if value < t.rules.wolfCost || value > t.rules.ascendedHiddenCap {
			return policy{}, fmt.Errorf("invalid Wolf Q threshold %d", value)
		}
	}
	for _, av := range p.WolfUltAt {
		if !finite(av) || av < 0 {
			return policy{}, fmt.Errorf("invalid Wolf Q AV %g", av)
		}
	}
	if h := p.WolfUltHold; h != nil {
		if !finite(h.MinDelayAV) || h.MinDelayAV < 0 || h.MaxHoldAV != nil && (!finite(*h.MaxHoldAV) || *h.MaxHoldAV < 0) {
			return policy{}, fmt.Errorf("invalid Wolf Q delays")
		}
	}
	if len(p.WolfUltAt) > 0 && (len(p.WolfUltPlan) > 0 || p.WolfUltHold != nil || p.WolfUltRushWindow > 0) {
		return policy{}, fmt.Errorf("wolfUltAt takes the place of wolfUltPlan, wolfUltHold, and wolfUltRushWindow")
	}
	resolve := func(cid string, fallback, caster actorID) (actorID, error) {
		if cid == "" {
			return fallback, nil
		}
		for i, member := range t.setup {
			if member.CID == cid && actorID(i) != caster {
				return actorID(i), nil
			}
		}
		return 0, fmt.Errorf("invalid target %s for %s", cid, t.setup[caster].CID)
	}
	b, e := resolve(p.Blueprint, star, pearl)
	if e != nil {
		return policy{}, e
	}
	v, e := resolve(p.Envoy, wolf, star)
	return policy{Policy: p, blueprint: b, envoy: v}, e
}

type Row struct {
	AV             float64             `json:"av"`
	Actor          string              `json:"actor"`
	Skill          string              `json:"skill"`
	Detail         string              `json:"detail"`
	Damage         float64             `json:"damage"`
	Resources      ResourceSnapshot    `json:"resources"`
	Energy         [actorCount]float64 `json:"energy"`
	Applause       [actorCount]float64 `json:"applause"`
	Will           float64             `json:"will"`
	AscensionTurns int                 `json:"ascensionTurns"`
	PearlExtra     bool                `json:"pearlExtra,omitempty"`
	Extra          bool                `json:"extra,omitempty"`
}

type Result struct {
	Total        float64            `json:"total"`
	ByActor      map[string]float64 `json:"byActor"`
	Rows         []Row              `json:"rows"`
	AhaBaseSpeed float64            `json:"ahaBaseSpeed"`
	Events       int                `json:"events"`
	Distribution *axissearch.Report `json:"distribution,omitempty"`
}

func (t *Team) Replay(p Policy, seed uint32) (Result, error) {
	compiled, err := t.compilePolicy(p)
	if err != nil {
		return Result{}, err
	}
	return t.run(compiled, seed, true)
}

func (t *Team) Search(policies []Policy, options axissearch.Options) (Policy, Result, int, error) {
	return t.SearchContext(context.Background(), policies, options)
}

func (t *Team) SearchContext(ctx context.Context, policies []Policy, options axissearch.Options) (Policy, Result, int, error) {
	if len(policies) == 0 {
		for _, threshold := range []int{60, 120, 180, 240, 300, 420} {
			if threshold > t.rules.ascendedHiddenCap {
				continue
			}
			if t.withYao {
				for _, interval := range []int{2, 3, 4} {
					base := Policy{WolfUltMinScore: threshold, WolfUltRushWindow: 45, PearlSkillEvery: interval}
					for _, timing := range []string{"immediate", "score240"} {
						for _, insert := range []bool{false, true} {
							p := base
							p.YaoUltTiming, p.WolfUltBeforeAha = timing, insert
							policies = append(policies, p)
						}
					}
				}
			} else {
				for target := 1; target <= 3; target++ {
					for _, interval := range []int{2, 3, 4} {
						policies = append(policies, Policy{WolfUltMinScore: threshold, WolfUltRushWindow: 45, PearlSkillEvery: interval, SparxieJackpots: target})
					}
				}
			}
		}
	}
	if len(policies) > 512 {
		return Policy{}, Result{}, 0, fmt.Errorf("at most 512 candidate policies")
	}
	sampler, err := axissearch.NewContext(ctx, options)
	if err != nil {
		return Policy{}, Result{}, 0, err
	}
	var simulationErr error
	simulate := func(p policy) func(uint32) float64 {
		return func(seed uint32) float64 {
			result, err := t.run(p, seed, false)
			if err != nil {
				simulationErr = fmt.Errorf("seed %d: %w", seed, err)
				return math.NaN()
			}
			return result.Total
		}
	}
	var winner policy
	best := -1.0
	for i, p := range policies {
		c, err := t.compilePolicy(p)
		if err != nil {
			return Policy{}, Result{}, 0, fmt.Errorf("policy %d: %w", i+1, err)
		}
		d, err := sampler.Score(simulate(c))
		if err != nil {
			if simulationErr != nil {
				return Policy{}, Result{}, 0, fmt.Errorf("policy %d: %w", i+1, simulationErr)
			}
			return Policy{}, Result{}, 0, err
		}
		if d > best {
			best, winner = d, c
		}
	}
	distribution, err := sampler.Report(simulate(winner))
	if err != nil {
		if simulationErr != nil {
			return Policy{}, Result{}, 0, fmt.Errorf("held-out replay: %w", simulationErr)
		}
		return Policy{}, Result{}, 0, err
	}
	result, err := t.run(winner, distribution.SampleSeed, true)
	result.Distribution = &distribution
	return winner.Policy, result, len(policies), err
}
