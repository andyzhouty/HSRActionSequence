package sequence

import "math"

type memeRule struct {
	Name    string  `json:"memospriteName"`
	Speed   float64 `json:"memospriteSpeed"`
	Advance float64 `json:"advancePercent"`
}

func (r *run) summonMeme(owner int) {
	a := &r.actors[owner]
	id := a.ID + "-meme"
	idx, exists := r.ids[id]
	if exists && r.actors[idx].memeOwner == "" {
		r.warning("迷迷行动 ID 冲突：" + id)
		return
	}
	if exists && !math.IsInf(r.actors[idx].next, 1) {
		return
	}
	rule := a.rule.meme
	if rule.Speed <= 0 {
		rule.Speed = 130
	}
	speed := rule.Speed
	if r.hyacineSpeed {
		speed *= 1.3
	}
	r.activationOrder++
	m := actor{Character: ScheduledCharacter(id, rule.Name, "忆灵", rule.Speed), base: rule.Speed, speed: speed, turn: 1, memeOwner: a.ID, next: r.now + 10000/speed, ordered: r.activationOrder}
	if exists {
		r.actors[idx] = m
	} else {
		r.ids[id] = len(r.actors)
		r.actors = append(r.actors, m)
	}
}

func (r *run) killMeme() {
	for i := range r.actors {
		a := &r.actors[i]
		if a.memeOwner == "" || math.IsInf(a.next, 1) {
			continue
		}
		a.next = math.Inf(1)
		a.domainBonus = 0
		if owner, ok := r.ids[a.memeOwner]; ok {
			r.advance(owner, 2500/r.actors[owner].speed)
		}
		return
	}
}

func (r *run) primeMeme(source string) {
	if r.save.MemeSelections[source+"-meme"] == "" {
		return
	}
	for _, a := range r.actors {
		if a.effect("M") != "memeAdvance" {
			continue
		}
		if idx, ok := r.ids[a.ID+"-meme"]; ok && !math.IsInf(r.actors[idx].next, 1) {
			m := &r.actors[idx]
			m.memeSource, m.next, m.priority = source, r.now, -1
		}
		return
	}
}

func (r *run) applyMemeAdvance(idx int, key string) {
	m := &r.actors[idx]
	m.memeSource = ""
	target, ok := r.ids[r.save.MemeSelections[key]]
	owner, hasOwner := r.ids[m.memeOwner]
	if !ok || !hasOwner || target == idx {
		return
	}
	a := &r.actors[target]
	if !a.ally() || a.blocked || a.next <= r.now || math.IsInf(a.next, 1) {
		return
	}
	ratio := max(0, 100-r.actors[owner].rule.meme.Advance) / 100
	a.next = r.now + (a.next-r.now)*ratio
	a.priority = -1
}
