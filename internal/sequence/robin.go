package sequence

import "math"

const feverCountdownSpeed = 140.0

type songbirdsRule struct {
	Name  string  `json:"memospriteName"`
	Skill string  `json:"memospriteSkill"`
	Ratio float64 `json:"memospriteSpeedRatio"`
}

type feverState struct {
	owner, countdown    int
	remaining, advanced float64
	applied             map[string]bool
}

func (r *run) inFever(idx int) bool {
	return r.fever != nil && r.fever.owner == idx && r.fever.countdown >= 0
}

func (r *run) setFever(key string) {
	s := r.fever
	requested, exists := r.save.RobinFever[key]
	if s == nil || !exists || requested == r.inFever(s.owner) || s.applied[key] {
		return
	}
	a := &r.actors[s.owner]
	s.applied[key] = true
	if !requested {
		r.actors[s.countdown].next = math.Inf(1)
		a.next = r.now + max(0, s.remaining-5000-s.advanced)/a.speed
		s.countdown = -1
		return
	}
	id := a.ID + "-fever-countdown"
	idx, found := r.ids[id]
	if found && !r.actors[idx].feverCountdown {
		r.warning("Fever 倒计时 ID 冲突：" + id)
		return
	}
	s.remaining, s.advanced = max(0, a.next-r.now)*a.speed, 0
	a.next = r.now + 99999
	r.activationOrder++
	countdown := actor{Character: ScheduledCharacter(id, "Fever减半", "倒计时", feverCountdownSpeed),
		base: feverCountdownSpeed, speed: feverCountdownSpeed, turn: 1, next: r.now + 10000/feverCountdownSpeed,
		ordered: r.activationOrder, feverCountdown: true, blocked: true}
	if found {
		r.actors[idx] = countdown
	} else {
		idx = len(r.actors)
		r.ids[id] = idx
		r.actors = append(r.actors, countdown)
	}
	s.countdown = idx
}

func (r *run) feverTurn(idx int, key string) {
	a := &r.actors[idx]
	r.emit(Action{Key: key, CharacterID: a.ID, DisplayName: a.Name, TargetKind: a.Kind,
		AV: r.now, ActionNo: a.turn, Speed: a.speed, FeverCountdown: true, Locked: true})
	a.turn++
	a.next = r.now + 10000/a.speed
}

func (r *run) fullFeverPull(idx int) bool {
	if !r.inFever(idx) {
		return false
	}
	r.fever.advanced = r.fever.remaining
	return true
}

func (r *run) halfPull(idx int) {
	if r.inFever(idx) {
		r.fever.advanced += r.fever.remaining * .5
		return
	}
	r.advance(idx, r.actors[idx].next*.5)
}

func (r *run) robinUltimate(caster int, source string) {
	idx, ok := r.ids[r.save.SkillTargets[source]]
	if !ok || !r.actors[idx].ally() {
		return
	}
	a := &r.actors[idx]
	if idx != caster && r.actors[caster].allyAdvanceBlock > 0 {
		return
	}
	if !r.fullFeverPull(idx) && !a.blocked {
		a.next, a.priority = r.now, -1
	}
	a.allyAdvanceBlock = 2
}

func (a *actor) songbirdsSpeed() float64 {
	return (float64(a.Speed) + a.rule.basic.BaseSpeed*a.percentSpeed) * a.rule.songbirds.Ratio
}

func (r *run) recordRobinPercent(idx int, ratio float64) {
	a := &r.actors[idx]
	if a.cid() != "1512" {
		return
	}
	a.percentSpeed += ratio
	if birds, found := r.ids[a.ID+"-songbirds"]; found && r.actors[birds].songbirdsOwner == a.ID {
		speed := a.songbirdsSpeed()
		r.preserveDistance(birds, speed)
		r.actors[birds].base = speed
	}
}

func (r *run) summonSongbirds(idx int) {
	a := &r.actors[idx]
	id := a.ID + "-songbirds"
	if birds, exists := r.ids[id]; exists {
		if r.actors[birds].songbirdsOwner != a.ID {
			r.warning("晴空乐手行动 ID 冲突：" + id)
		}
		return
	}
	speed := a.songbirdsSpeed()
	if speed <= 0 {
		r.warning("晴空乐手缺少速度")
		return
	}
	r.activationOrder++
	r.ids[id] = len(r.actors)
	r.actors = append(r.actors, actor{Character: ScheduledCharacter(id, a.rule.songbirds.Name, "忆灵", speed),
		speed: speed, base: speed, turn: 1, next: r.now + 10000/speed, songbirdsOwner: a.ID, ordered: r.activationOrder})
}

func (r *run) songbirdsTurn(idx int, key string) {
	a := &r.actors[idx]
	r.interrupts(key, "before")
	owner := r.actors[r.ids[a.songbirdsOwner]]
	r.emit(Action{Key: key, CharacterID: a.ID, DisplayName: a.Name, TargetKind: a.Kind,
		AV: r.now, ActionNo: a.turn, Skill: owner.rule.songbirds.Skill, Speed: a.speed,
		Songbirds: true, SongbirdsOwner: a.songbirdsOwner, Locked: true})
	a.turn++
	a.next = r.now + 10000/a.speed
	r.primeMeme(key)
	r.interrupts(key, "after")
}
