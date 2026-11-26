package phainon

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"hsractionsequence/internal/sequence"
)

type Search struct {
	EnemySpeed float64  `json:"enemySpeed,omitempty"`
	Policies   []Policy `json:"policies,omitempty"`
}

type Policy struct {
	BronyaSkillEvery      int     `json:"bronyaSkillEvery"`
	SupportSkillEvery     int     `json:"supportSkillEvery"`
	SupportQBeforePhainon bool    `json:"supportQBeforePhainon,omitempty"`
	FirstRobinMinAV       float64 `json:"firstRobinMinAv,omitempty"`
	WhiteStartRuin        int     `json:"whiteStartRuin,omitempty"`
	ReserveRuin           bool    `json:"reserveRuin,omitempty"`
	CounterMultiple       bool    `json:"counterMultiple,omitempty"`
}

type SearchResult struct {
	Policy    Policy   `json:"policy"`
	Evaluated int      `json:"evaluated"`
	Qualified int      `json:"qualified"`
	Actions   []Action `json:"actions"`
	Result
}

var labels = map[string]string{"1408": "白厄", "1101": "布洛妮娅", "1306": "花火", "1412": "刻律德菈", "1309": "知更鸟"}

func (t *Team) Search(s Search, catalog sequence.Catalog, allowExpected bool) (SearchResult, error) {
	return t.SearchContext(context.Background(), s, catalog, allowExpected)
}

func (t *Team) SearchContext(ctx context.Context, s Search, catalog sequence.Catalog, allowExpected bool) (SearchResult, error) {
	if s.EnemySpeed == 0 {
		s.EnemySpeed = 200
	}
	if !(s.EnemySpeed > 0 && s.EnemySpeed <= 1000) {
		return SearchResult{}, fmt.Errorf("invalid Phainon enemy speed")
	}
	save := sequence.Save{DefaultSkillTargets: map[string]string{}, MeritTarget: t.config.MeritTarget}
	if save.MeritTarget == "" {
		save.MeritTarget = t.ids[white]
	}
	for i, id := range t.ids {
		p := t.actors[i].Panel
		if !(p.Speed > 0 && p.Speed <= 1000) {
			return SearchResult{}, fmt.Errorf("search requires a valid speed for %s", id)
		}
		a := sequence.ScheduledCharacter(id, labels[id], "角色", p.Speed)
		a.Vonwacq = p.Sets[308] >= 2 && p.Speed >= 120
		a.Wind = p.Sets[110] >= 4
		a.Messenger = p.Sets[114] >= 4
		a.Eidolon, a.Cone, a.Refinement, a.Technique = p.Eidolon, p.LightCone, p.Refinement, p.Technique
		save.Characters = append(save.Characters, a)
		if slot(i) == bronya || slot(i) == flex {
			save.DefaultSkillTargets[id] = t.ids[white]
		}
	}
	save.Characters = append(save.Characters, sequence.ScheduledCharacter("enemy", "验证敌人（群攻）", "敌人", s.EnemySpeed))
	policies := s.Policies
	if len(policies) == 0 {
		policies = t.defaultPolicies()
	}
	if len(policies) > 10000 {
		return SearchResult{}, fmt.Errorf("at most 10000 Phainon policies")
	}
	best := SearchResult{Evaluated: len(policies)}
	bestScore := -1.0
	firstRejection := ""
	for i, p := range policies {
		if err := ctx.Err(); err != nil {
			return SearchResult{}, err
		}
		if p.BronyaSkillEvery < 1 || p.SupportSkillEvery < 1 || p.WhiteStartRuin < 0 || p.WhiteStartRuin > 4 || !finite(p.FirstRobinMinAV) || p.FirstRobinMinAV < 0 {
			return SearchResult{}, fmt.Errorf("invalid Phainon policy %d", i+1)
		}
		planner := axisPlanner{battle: t.start(false), policy: p, actions: make([]Action, 0, 64)}
		planner.battle.open()
		axis, err := sequence.Plan(save, catalog, t.config.Limit, &planner)
		if err != nil {
			return SearchResult{}, err
		}
		if len(axis.Warnings) > 0 {
			return SearchResult{}, fmt.Errorf("Phainon scheduler: %s", strings.Join(axis.Warnings, "；"))
		}
		b := &planner.battle
		if b.issue != "" || !allowExpected && b.minCrit < 1-1e-12 {
			if firstRejection == "" {
				firstRejection = b.issue
				if b.issue == "" {
					firstRejection = fmt.Sprintf("%s %s reaches %.4f%% effective crit", b.minCritActor, b.minCritSkill, 100*b.minCrit)
				}
			}
			continue
		}
		best.Qualified++
		if b.total > bestScore {
			bestScore = b.total
			best.Actions, best.Policy = planner.actions, p
		}
	}
	if best.Qualified == 0 {
		return SearchResult{}, fmt.Errorf("no qualifying Phainon policy: %s", firstRejection)
	}
	result, err := t.Replay(best.Actions, allowExpected, true)
	if err != nil {
		return SearchResult{}, fmt.Errorf("verify Phainon winner: %w", err)
	}
	if math.Abs(result.Total-bestScore) > max(1e-7, math.Abs(bestScore)*1e-11) {
		return SearchResult{}, fmt.Errorf("Phainon search and replay diverge: %.8f / %.8f", bestScore, result.Total)
	}
	best.Result = result
	return best, nil
}

func (t *Team) defaultPolicies() []Policy {
	policies := make([]Policy, 0, 324)
	for _, bronyaEvery := range []int{1, 2, 3} {
		for _, supportEvery := range []int{1, 2, 3} {
			for _, before := range []bool{false, true} {
				for _, robinAV := range []float64{0, 35, 60} {
					for _, ruin := range []int{0, 4} {
						for _, reserve := range []bool{false, true} {
							policies = append(policies, Policy{BronyaSkillEvery: bronyaEvery, SupportSkillEvery: supportEvery, SupportQBeforePhainon: before, FirstRobinMinAV: robinAV, WhiteStartRuin: ruin, ReserveRuin: reserve, CounterMultiple: t.config.EnemyCount >= 3})
						}
					}
				}
			}
		}
	}
	return policies
}

type axisPlanner struct {
	battle  battle
	policy  Policy
	actions []Action
	robinQ  int
}

func (p *axisPlanner) BeginTurn(characterID string) { p.battle.begin(p.battle.team.actor(characterID)) }

func (p *axisPlanner) Skill(_ string, characterID string, turn int, domain bool) string {
	b, q := &p.battle, p.policy
	t := b.team
	id := t.actor(characterID)
	if domain {
		if b.ruin >= int(t.meteor[3]) {
			if q.ReserveRuin && turn == int(t.actors[white].q[3])-1 && b.ruin == int(t.meteor[3]) && t.actors[white].Eidolon < 2 {
				return "A"
			}
			if t.actors[white].Eidolon < 2 {
				return "E"
			}
			if q.CounterMultiple && t.config.EnemyCount >= 3 {
				return "EW"
			}
			return "EA"
		}
		if b.ruin > 0 && !q.ReserveRuin && turn == int(t.actors[white].q[3])-1 {
			return "E"
		}
		if q.CounterMultiple && t.config.EnemyCount >= 3 {
			return "W"
		}
		return "A"
	}
	if id >= enemy {
		return ""
	}
	if b.sp == 0 {
		return "A"
	}
	switch id {
	case white:
		return "E"
	case bronya:
		if (turn-1)%q.BronyaSkillEvery == 0 {
			return "E"
		}
	case flex:
		if (turn-1)%q.SupportSkillEvery == 0 {
			return "E"
		}
	case robin:
		if b.robinSkillExpiry < b.turns[robin] {
			return "E"
		}
	}
	return "A"
}

func (p *axisPlanner) NextUltimate(_ string, actor, timing string, av float64) string {
	b, q := &p.battle, p.policy
	if b.domain || b.issue != "" {
		return ""
	}
	t := b.team
	ready := func(id slot) bool { return b.energy[id].Current+1e-7 >= b.energy[id].Maximum }
	front := timing == "before"
	if !front && !b.robinActive && ready(robin) && (p.robinQ > 0 || av >= q.FirstRobinMinAV) {
		return t.ids[robin]
	}
	canWhiteQ := b.seeds >= int(t.actors[white].q[1])
	if front && q.SupportQBeforePhainon && actor == t.ids[white] || !front && (!q.SupportQBeforePhainon || canWhiteQ || av >= t.config.Limit-10) {
		for _, id := range []slot{bronya, flex} {
			if ready(id) {
				return t.ids[id]
			}
		}
	}
	if !front && canWhiteQ && min(7, b.ruin+int(t.domainTalent[0])) >= q.WhiteStartRuin {
		return t.ids[white]
	}
	return ""
}

func (p *axisPlanner) OnAction(row sequence.Action) {
	a := Action{Key: row.Key, Actor: row.CharacterID, AV: row.AV, Skill: row.Skill, Turn: row.ActionNo, Domain: row.Domain, Final: row.Final}
	id := p.battle.team.actor(a.Actor)
	if id == noActor {
		return
	}
	if row.Timing == "before" {
		if pos := strings.LastIndex(row.Key, "-before-interrupt-"); pos >= 0 {
			if _, err := strconv.Atoi(row.Key[pos+len("-before-interrupt-"):]); err == nil {
				a.Before = row.Key[:pos]
			}
		}
	}
	if id == robin && a.Skill == "Q" {
		p.robinQ++
	}
	p.actions = append(p.actions, a)
	p.battle.act(a, id)
}
