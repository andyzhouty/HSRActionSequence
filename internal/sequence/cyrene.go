package sequence

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type odeSelection struct {
	Target string `json:"targetId"`
	Code   string `json:"odeCode"`
}

type odeRule struct {
	Code, Label, TargetCID, Duration string
	Turns, Stacks                    int
	Effects                          []string
}

type cyreneRule struct {
	Name    string    `json:"memospriteName"`
	Skill   string    `json:"memospriteSkill"`
	Generic odeRule   `json:"genericOde"`
	Odes    []odeRule `json:"odes"`
}

type activeOde struct {
	rule           odeRule
	remaining      int
	romanceCharged bool
}

func sameOdeCID(left, right string) bool {
	return left == right || (left == "8007" || left == "8008") && (right == "8007" || right == "8008")
}

func (r *run) cyreneMemosprite(idx int, key string, enhanced, epic bool) {
	a := &r.actors[idx]
	row := Action{Key: key, CharacterID: a.ID + "-memosprite", DisplayName: a.rule.cyrene.Name, TargetKind: "忆灵", AV: r.now, Skill: a.rule.cyrene.Skill,
		MemospriteAction: true, MemospriteOwner: a.ID, CyreneEnhanced: enhanced, EpicMemosprite: epic, Locked: enhanced || epic}
	r.emit(row)
}

func (r *run) cyreneUltimate(idx int, source string, front, external bool) {
	a := &r.actors[idx]
	key := source + "-memosprite-Q"
	r.cyreneMemosprite(idx, key, false, false)
	r.applyOde(idx, key)
	a.cyreneQ++
	if a.cyreneQ%3 == 2 {
		r.cyreneMemosprite(idx, a.ID+"-enhancedQ-"+strconv.Itoa(a.cyreneQ), true, false)
		if a.Eidolon >= 6 && a.cyreneQ > 2 {
			for i, p := range r.actors {
				if p.ally() && !math.IsInf(p.next, 1) && (i == idx || a.allyAdvanceBlock == 0) {
					r.advance(i, 2400/p.speed)
				}
			}
		}
	}
	if a.Eidolon < 6 || a.cyreneQ != 1 {
		return
	}
	if !front && !external && !a.blocked {
		a.next = r.now
	}
	var allies []int
	for i, p := range r.actors {
		if p.ally() && !math.IsInf(p.next, 1) && (i != idx || external && !front) && (i == idx || a.allyAdvanceBlock == 0) {
			allies = append(allies, i)
		}
	}
	sort.SliceStable(allies, func(i, j int) bool { return r.actors[allies[i]].next < r.actors[allies[j]].next })
	offset := 0
	if !front && !external {
		offset = 1
	}
	for rank, i := range allies {
		if !r.fullFeverPull(i) && !r.actors[i].blocked {
			r.actors[i].next = r.now + float64(rank+offset)*.0001
		}
	}
}

func (r *run) applyOde(caster int, key string) {
	selection := r.save.OdeSelections[key]
	target, ok := r.ids[selection.Target]
	if !ok || target == caster {
		return
	}
	p := &r.actors[target]
	config := r.actors[caster].rule.cyrene
	rule := config.Generic
	for _, candidate := range config.Odes {
		if candidate.Code == selection.Code {
			rule = candidate
			break
		}
		if sameOdeCID(candidate.TargetCID, p.cid()) {
			rule = candidate
		}
	}
	if rule.TargetCID != "" && !sameOdeCID(rule.TargetCID, p.cid()) {
		return
	}
	if rule.Duration != "extraTurn" {
		remaining := 0
		switch rule.Duration {
		case "nextTurn", "nextAttack":
			remaining = 1
		case "turns":
			remaining = rule.Turns
		case "stacks":
			remaining = rule.Stacks
		}
		p.odes = slices.DeleteFunc(p.odes, func(o activeOde) bool { return o.rule.Code == rule.Code })
		p.odes = append(p.odes, activeOde{rule: rule, remaining: remaining, romanceCharged: slices.Contains(rule.Effects, "odeToRomance")})
	}
	if slices.Contains(rule.Effects, "immediateTurn") && !p.blocked {
		p.next = r.now
	}
	if slices.Contains(rule.Effects, "immediateEnhancedSkill") {
		r.emit(Action{Key: key + "-ode-" + rule.Code, CharacterID: p.ID, AV: r.now, Skill: "E", Speed: p.speed, OdeExtra: true, Locked: true, OdeLabels: []string{rule.Label}, group: originalParent(strings.TrimSuffix(key, "-memosprite-Q"))})
	}
	if slices.Contains(rule.Effects, "odeToRomance") {
		r.garmentStacks(target, true)
	}
}

func (a *actor) consumeOdes(skill string, natural bool) {
	a.odes = slices.DeleteFunc(a.odes, func(ode activeOde) bool {
		return ode.rule.Duration != "battle" && ode.remaining <= 0
	})
	for i := range a.odes {
		ode := &a.odes[i]
		tick := false
		switch ode.rule.Duration {
		case "nextTurn", "turns":
			tick = natural
		case "nextAttack":
			tick = strings.ContainsAny(skill, "AEQ")
		case "stacks":
			tick = ode.rule.Code == "sky" && strings.ContainsAny(skill, "EQ")
		}
		if tick {
			ode.remaining--
		}
	}
	a.odes = slices.DeleteFunc(a.odes, func(ode activeOde) bool { return ode.rule.Duration != "battle" && ode.remaining <= 0 })
}

func (a *actor) raiseEpic() { a.epic, a.epicPending = min(2, a.epic+1), true }

func (r *run) consumeEpic(owner int, key, skill string, usesQ, front bool) {
	a := &r.actors[owner]
	if !a.epicPending || a.epic <= 0 || skill != "" && skill != "A" || usesQ && !front {
		return
	}
	a.epic--
	a.epicPending = false
	if idx := r.findCID("1415"); idx >= 0 {
		for _, ode := range a.odes {
			if ode.rule.Code == "genesis" {
				r.cyreneMemosprite(idx, key+"-epic-memosprite", false, true)
				return
			}
		}
	}
}
