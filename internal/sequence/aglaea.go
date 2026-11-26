package sequence

import "math"

type garmentRule struct {
	Name            string  `json:"memospriteName"`
	Skill           string  `json:"memospriteSkill"`
	SpeedPercent    float64 `json:"memospriteSpeed"`
	CountdownName   string  `json:"countdownName"`
	CountdownSpeed  float64 `json:"countdownSpeed"`
	StackSpeedBonus float64 `json:"stackSpeedBonus"`
	MaxStacks       int     `json:"maxStacks"`
	E4MaxStacks     int     `json:"eidolon4MaxStacks"`
	OwnerStackRatio float64 `json:"aglaeaSpeedBonusRatioPerStack"`
}

type garmentState struct {
	owner      string
	generation int
}

type aglaeaState struct {
	stacks, generation int
	preSupremeSpeed    float64
}

func (r *run) findGarment(owner int) (int, bool) {
	idx, exists := r.ids[r.actors[owner].ID+"-garmentmaker"]
	return idx, exists && !math.IsInf(r.actors[idx].next, 1) && r.actors[idx].garment.owner != ""
}

func (r *run) summonGarment(owner int) bool {
	a := &r.actors[owner]
	if _, exists := r.findGarment(owner); exists {
		return false
	}
	rule := a.rule.garment
	base := a.speed * rule.SpeedPercent / 100
	if base <= 0 {
		r.warning("阿格莱雅缺少衣匠速度")
		return false
	}
	id := a.ID + "-garmentmaker"
	idx, exists := r.ids[id]
	if exists && r.actors[idx].garment.owner != a.ID {
		r.warning("衣匠行动 ID 冲突：" + id)
		return false
	}
	a.aglaea.generation++
	speed := base + float64(a.aglaea.stacks)*rule.StackSpeedBonus
	r.activationOrder++
	state := actor{Character: ScheduledCharacter(id, rule.Name, "忆灵", speed), base: base, speed: speed, turn: 1, next: r.now, ordered: r.activationOrder,
		garment: garmentState{owner: a.ID, generation: a.aglaea.generation}}
	if exists {
		r.actors[idx] = state
	} else {
		r.ids[id] = len(r.actors)
		r.actors = append(r.actors, state)
	}
	return true
}

func (r *run) preserveDistance(idx int, speed float64) {
	a := &r.actors[idx]
	if a.next > r.now && !math.IsInf(a.next, 1) {
		a.next = r.now + (a.next-r.now)*a.speed/speed
	}
	a.speed = speed
}

func (r *run) refreshAglaea(owner int) {
	a := &r.actors[owner]
	if a.aglaea.preSupremeSpeed == 0 {
		return
	}
	speed := a.aglaea.preSupremeSpeed + a.base*a.rule.garment.OwnerStackRatio*float64(a.aglaea.stacks)
	r.preserveDistance(owner, speed)
}

func (r *run) garmentStacks(owner int, maxOut bool) {
	a := &r.actors[owner]
	idx, onField := r.findGarment(owner)
	if !onField && !maxOut {
		return
	}
	rule := a.rule.garment
	limit := rule.MaxStacks
	if a.Eidolon >= 4 {
		limit = rule.E4MaxStacks
	}
	if maxOut {
		a.aglaea.stacks = limit
		r.refreshAglaea(owner)
	} else {
		a.aglaea.stacks = min(limit, a.aglaea.stacks+1)
	}
	if onField {
		r.actors[idx].speed = a.speed*rule.SpeedPercent/100 + float64(a.aglaea.stacks)*rule.StackSpeedBonus
	}
	if !maxOut {
		r.refreshAglaea(owner)
	}
}

func (r *run) aglaeaUltimate(owner int) {
	a := &r.actors[owner]
	r.summonGarment(owner)
	rule := a.rule.garment
	if rule.CountdownSpeed <= 0 {
		r.warning("阿格莱雅缺少至高之姿倒计时速度")
		return
	}
	id := a.ID + "-aglaea-countdown"
	nextAV := r.now + 10000/rule.CountdownSpeed
	idx, exists := r.ids[id]
	if exists && r.actors[idx].aglaeaOwner != a.ID {
		r.warning("至高之姿倒计时 ID 冲突：" + id)
		return
	}
	if exists && !math.IsInf(r.actors[idx].next, 1) {
		state := &r.actors[idx]
		state.turn++
		state.next = nextAV
	} else {
		r.activationOrder++
		state := actor{Character: ScheduledCharacter(id, rule.CountdownName, "倒计时", rule.CountdownSpeed), base: rule.CountdownSpeed, speed: rule.CountdownSpeed, turn: 1, next: nextAV, ordered: r.activationOrder, aglaeaOwner: a.ID}
		if exists {
			r.actors[idx] = state
		} else {
			r.ids[id] = len(r.actors)
			r.actors = append(r.actors, state)
		}
	}
	if a.aglaea.preSupremeSpeed == 0 {
		a.aglaea.preSupremeSpeed = a.speed
	}
	r.refreshAglaea(owner)
	a.next = r.now
	if a.Eidolon >= 4 {
		r.garmentStacks(owner, false)
	}
}

func (r *run) aglaeaCountdown(idx int, key string) {
	a := &r.actors[idx]
	r.emit(Action{Key: key, CharacterID: a.ID, DisplayName: a.Name, TargetKind: a.Kind, ActionNo: a.turn, AV: r.now, Speed: a.speed, AglaeaCountdown: true})
	owner := r.ids[a.aglaeaOwner]
	if garment, ok := r.findGarment(owner); ok {
		r.actors[garment].next = math.Inf(1)
	}
	p := &r.actors[owner]
	r.preserveDistance(owner, p.aglaea.preSupremeSpeed)
	p.aglaea.preSupremeSpeed, p.aglaea.stacks = 0, 0
	a.next = math.Inf(1)
}
