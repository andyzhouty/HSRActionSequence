package sequence

import (
	"strconv"
	"strings"
)

func (r *run) findAssist(actor int) int {
	for i := range r.actors {
		if i != actor && r.actors[i].ally() && r.actors[i].effect("F") == "himekoNovaAssist" {
			return i
		}
	}
	return -1
}

func (r *run) assistProfile(actor int, skill string) (assistant, count int, skip bool) {
	count = strings.Count(skill, "F")
	assistant = -1
	a := &r.actors[actor]
	if count == 0 || !a.ally() || a.effect("F") == "himekoNovaAssist" {
		return
	}
	assistant = r.findAssist(actor)
	if assistant < 0 {
		return
	}
	listed := strings.HasPrefix(a.cid(), "80") || strings.Contains(" 1002 1414 1001 1224 1413 1004 1313 1003 ", " "+a.cid()+" ")
	skip = count >= 2 || r.actors[assistant].Eidolon < 2 && !listed
	return
}

func (r *run) emitAssists(assistant int, source string, count int, fullQ, withInterrupts bool) {
	if assistant < 0 {
		return
	}
	a := &r.actors[assistant]
	for i := 1; i <= min(2, count); i++ {
		key := source + "-assist-F"
		if i > 1 {
			key += "-" + strconv.Itoa(i)
		}
		interrupt := func(timing string) {
			if !withInterrupts {
				return
			}
			if fullQ {
				r.interrupts(key, timing)
				return
			}
			for j, q := range r.save.Interrupts[key] {
				if q.Timing != timing {
					continue
				}
				if caster, ok := r.ids[q.Actor]; ok {
					interruptKey := key + "-interrupt-" + strconv.Itoa(j)
					c := &r.actors[caster]
					r.emit(Action{Key: interruptKey, CharacterID: c.ID, AV: r.now, Speed: c.speed, Skill: "Q", Timing: timing})
					r.primeMeme(interruptKey)
				}
			}
		}
		interrupt("before")
		r.emit(Action{Key: key, CharacterID: a.ID, AV: r.now, Skill: "F", Speed: a.speed, Assist: true, AssistSource: source, AssistIndex: i})
		if !fullQ && withInterrupts {
			r.primeMeme(key)
		}
		interrupt("after")
		if !fullQ && withInterrupts {
			r.expireDomainSpeed()
		}
		if withInterrupts {
			r.evanesciaFUA(key)
		}
	}
}
