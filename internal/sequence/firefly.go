package sequence

import (
	"math"
	"strconv"
	"strings"
)

type combustionRule struct {
	Name         string  `json:"countdownName"`
	Speed        float64 `json:"countdownSpeed"`
	SpeedBonus   float64 `json:"speedBonus"`
	DelayPercent float64 `json:"breakDelayPercent"`
	DelayLimit   int     `json:"maxBreakDelayTriggers"`
	ExtraEidolon int     `json:"eidolonExtraTurn"`
}

type combustion struct {
	countdown      int
	start          float64
	breaks, delays int
}

func (r *run) activateCombustion(idx int) bool {
	a := &r.actors[idx]
	if a.effect("Q") != "fireflyCombustion" || a.combustion != nil {
		return false
	}
	rule := a.rule.combustion
	if rule.Speed <= 0 {
		r.warning("流萤缺少完全燃烧倒计时速度")
		return false
	}
	id := a.ID + "-combustion-countdown"
	countdown, exists := r.ids[id]
	if exists && r.actors[countdown].combustionOwner != a.ID {
		r.warning("完全燃烧倒计时 ID 冲突：" + id)
		return false
	}
	r.activationOrder++
	state := actor{Character: ScheduledCharacter(id, rule.Name, "倒计时", rule.Speed), base: rule.Speed, speed: rule.Speed, turn: 1, next: r.now + 10000/rule.Speed, combustionOwner: a.ID, ordered: r.activationOrder}
	if exists {
		r.actors[countdown] = state
	} else {
		countdown = len(r.actors)
		r.ids[id] = countdown
		r.actors = append(r.actors, state)
	}
	a.combustion = &combustion{countdown: countdown, start: r.now}
	a.speed += rule.SpeedBonus
	a.next = r.now
	return true
}

func (r *run) endCombustion(idx int, key string) {
	a := &r.actors[idx]
	if owner, ok := r.ids[a.combustionOwner]; ok {
		p := &r.actors[owner]
		p.speed -= p.rule.combustion.SpeedBonus
		p.combustion = nil
	}
	r.emit(Action{Key: key, CharacterID: a.ID, DisplayName: a.Name, TargetKind: a.Kind, ActionNo: 1, AV: r.now, Speed: a.speed, Combustion: true})
	a.next = math.Inf(1)
}

func (r *run) checkFireflyBreak(idx int, key string, turn int) {
	a := &r.actors[idx]
	c := a.combustion
	if c == nil || !r.save.FireflyBreaks[key] {
		return
	}
	rule := a.rule.combustion
	delay := func() {
		if c.delays >= rule.DelayLimit {
			return
		}
		c.delays++
		interval := 10000 / rule.Speed
		r.actors[c.countdown].next = c.start + interval + interval*(rule.DelayPercent/100)*float64(c.delays)
	}
	delay()
	if a.Eidolon < rule.ExtraEidolon || strings.Contains(key, "-break-extra-") {
		return
	}
	c.breaks++
	extraKey := key + "-break-extra-" + strconv.Itoa(c.breaks)
	skill := r.save.Skills[extraKey]
	assist := -1
	assistCount := strings.Count(skill, "F")
	if assistCount > 0 {
		assist = r.findAssist(idx)
		r.emitAssists(assist, extraKey, assistCount, false, false)
	}
	skill = strings.ReplaceAll(skill, "F", "")
	if skill == "" {
		skill = "A"
	}
	if assist < 0 || r.actors[assist].Eidolon >= 2 && assistCount < 2 {
		r.emit(Action{Key: extraKey, CharacterID: a.ID, ActionNo: turn, AV: r.now, Skill: skill, Speed: a.speed, Combustion: true, AssistFollowUp: assist >= 0, group: key})
	}
	if r.save.FireflyBreaks[extraKey] {
		delay()
	}
}
