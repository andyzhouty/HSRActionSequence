package sequence

import (
	"math"
	"strconv"
	"strings"
)

type petRule struct {
	Name       string  `json:"memospriteName"`
	Speed      float64 `json:"memospriteSpeed"`
	MaxActions int     `json:"maxActions"`
	Keep       string  `json:"keepSkill"`
	Dismiss    string  `json:"dismissSkill"`
}

type petState struct {
	kind              string
	owner, generation int
	immediate         bool
}

func (a *actor) key() string {
	if a.garment.generation > 0 {
		return a.ID + "-g" + strconv.Itoa(a.garment.generation) + "-" + strconv.Itoa(a.turn)
	}
	key := turnKey(a.ID, a.turn)
	if a.pet.generation > 1 {
		key += "-g" + strconv.Itoa(a.pet.generation)
	}
	return key
}

func (r *run) summonPet(owner int, kind string, delay float64, priority int) (int, bool) {
	a := &r.actors[owner]
	id := a.ID + "-" + kind
	idx, exists := r.ids[id]
	if exists && r.actors[idx].pet.kind != kind {
		r.warning("忆灵行动 ID 冲突：" + id)
		return 0, false
	}
	if exists && !math.IsInf(r.actors[idx].next, 1) {
		return idx, false
	}
	rule := a.rule.pet
	if rule.Speed <= 0 {
		r.warning(a.Name + "缺少忆灵速度")
		return 0, false
	}
	speed := rule.Speed
	if r.hyacineSpeed && (kind == "pollux" || r.activeID == "") {
		speed += rule.Speed * .3
	}
	generation := 0
	if kind == "pollux" {
		a.polluxGeneration++
		generation = a.polluxGeneration
	} else {
		a.eveyGeneration++
		generation = a.eveyGeneration
	}
	r.activationOrder++
	p := actor{Character: ScheduledCharacter(id, rule.Name, "忆灵", rule.Speed), speed: speed, base: rule.Speed, turn: 1, next: r.now + delay,
		priority: priority, ordered: r.activationOrder, pet: petState{kind: kind, owner: owner, generation: generation, immediate: kind == "pollux"}}
	if exists {
		r.actors[idx] = p
	} else {
		idx = len(r.actors)
		r.ids[id] = idx
		r.actors = append(r.actors, p)
	}
	return idx, true
}

func (r *run) summonPollux(owner int, opening bool) bool {
	priority := 0
	if opening {
		priority = -1
	}
	idx, spawned := r.summonPet(owner, "pollux", 0, priority)
	if spawned && r.actors[owner].Eidolon >= 2 {
		r.actors[owner].next = r.now
		if opening {
			r.actors[idx].next = r.now + .0001
		} else {
			r.actors[owner].priority, r.actors[idx].priority = -2, -1
		}
	}
	return spawned
}

func (r *run) petTurn(idx int, key string) {
	r.interrupts(key, "before")
	skill := r.save.Skills[key]
	r.recordPet(idx, key, skill, "", r.save.ResourceValues[key]["忆质"])
	r.primeMeme(key)
	r.interrupts(key, "after")
	r.eveyTrigger(key)
}

func (r *run) recordPet(idx int, key, skill, burst, resource string) {
	a := &r.actors[idx]
	owner := &r.actors[a.pet.owner]
	pollux := a.pet.kind == "pollux"
	rule := owner.rule.pet
	r.emit(Action{Key: key, CharacterID: a.ID, DisplayName: a.Name, TargetKind: "忆灵", AV: r.now, ActionNo: a.turn, Skill: skill, Speed: a.speed, MemospriteAction: true, MemospriteOwner: owner.ID,
		PolluxAction: pollux, EveyAction: !pollux, EveySelfDestruct: burst == "manual", EveyThreshold: burst == "threshold", Locked: burst != ""})
	a.pet.immediate = false
	a.priority = 0
	dismiss := skill == rule.Dismiss
	remove := dismiss || pollux && a.turn >= rule.MaxActions
	if pollux && dismiss && a.turn < rule.MaxActions && r.save.PolluxKills[key] {
		a.speed += a.base
		remove = false
	}
	if remove {
		a.next, a.domainBonus = math.Inf(1), 0
		if !pollux {
			amount, err := strconv.ParseFloat(strings.TrimSpace(resource), 64)
			if err != nil || !isFinite(amount) {
				amount = 0
			}
			switch burst {
			case "manual":
				amount = 0
			case "threshold":
				amount = max(16, amount)
			default:
				amount = max(0, -amount)
			}
			bonus := 9.9 + .99*min(40, amount)
			r.changeSpeed(a.pet.owner, bonus-owner.eveySpeed)
			owner.eveySpeed = bonus
		}
		return
	}
	a.turn++
	a.next = r.now + 10000/a.speed
	a.blocked = false
}

func (r *run) eveyTrigger(source string) {
	owner := r.findCID("1413")
	if owner < 0 {
		return
	}
	idx, ok := r.ids[r.actors[owner].ID+"-evey"]
	if !ok || math.IsInf(r.actors[idx].next, 1) || r.overflow {
		return
	}
	raw := r.save.ResourceValues[source]["忆质"]
	amount, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	numeric := err == nil && isFinite(amount)
	burst := ""
	if numeric && amount >= 16 {
		burst = "threshold"
	} else if !numeric && r.save.EveyDestruct[source] {
		burst = "manual"
	}
	if burst == "" {
		return
	}
	key := r.actors[idx].key()
	av := r.now
	r.now = r.actionAV(key, av)
	r.interrupts(key, "before")
	r.recordPet(idx, key, "E", burst, raw)
	r.interrupts(key, "after")
	r.now = av
}

func isFinite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
