package sequence

import (
	"strconv"
	"strings"
)

func archerArrows(skill string) int {
	if skill == "E" {
		return 1
	}
	if !strings.HasSuffix(skill, "E") {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSuffix(skill, "E"))
	if err != nil || n < 1 {
		return 0
	}
	return min(5, n)
}

func (r *run) archerShot(source *Action) *Action {
	if r.archer < 0 {
		return nil
	}
	a := &r.actors[r.archer]
	if source.CharacterID == a.ID && source.Skill == "Q" {
		a.archerCharge = min(4, a.archerCharge+2)
	}
	attacker, exists := r.ids[source.CharacterID]
	triggers := false
	if exists && attacker != r.archer && r.actors[attacker].Kind == "角色" && !source.ArcherFUA && !source.Domain && a.archerCharge > 0 {
		actor := &r.actors[attacker]
		forced := source.Skill == "" || source.Skill == "A" || source.Assist || source.GilTechnique || (actor.cid() == "1513" && (source.Skill == "E" || source.Skill == "Q"))
		wolfNonAttack := actor.cid() == "1506" && (source.Skill == "Q" || source.ElationSkill && actor.godmodeTurns == 0)
		triggers = !wolfNonAttack && (forced || !actor.nonAttacking(source.Skill) && !r.save.AttackDisabled[source.Key])
	}
	var shot *Action
	if triggers {
		a.archerCharge--
		charge := a.archerCharge
		shot = &Action{Key: source.Key + "-archer-fua", CharacterID: a.ID, DisplayName: "红A", AV: source.AV, Skill: "Z", Speed: a.speed, FUA: true, ArcherFUA: true, Locked: true, ArcherCharge: &charge, group: originalParent(source.Key)}
	}
	charge := a.archerCharge
	source.ArcherCharge = &charge
	return shot
}

func (r *run) archerChargeOverride(row *Action) {
	if r.archer < 0 {
		return
	}
	a := &r.actors[r.archer]
	if value, err := strconv.ParseFloat(strings.TrimSpace(row.Resources["红A追击"]), 64); err == nil && isFinite(value) {
		a.archerCharge = int(min(4, max(0, value)))
	}
	charge := a.archerCharge
	row.ArcherCharge = &charge
}

func (r *run) emitArcherArrows(idx int, key string, speed float64, count int) {
	actor := &r.actors[idx]
	assist := r.findAssist(idx)
	var segment func(string, int, int)
	var reset func(string)
	emit := func(arrowKey, skill string, index int) {
		r.emit(Action{Key: arrowKey, CharacterID: actor.ID, AV: r.now, Skill: skill, Speed: speed, ArcherExtra: true, ArcherIndex: index, ArcherParent: key, group: key})
	}
	assistBeforeArrow := func(arrowKey, raw string) bool {
		if assist < 0 || r.actors[assist].Eidolon < 2 || (raw != "F" && raw != "FF") {
			return false
		}
		r.emitAssists(assist, arrowKey, len(raw), false, true)
		return true
	}
	reset = func(source string) {
		if r.overflow {
			return
		}
		arrowKey := source + "-reset"
		raw := r.save.Skills[arrowKey]
		if assistBeforeArrow(arrowKey, raw) {
			if raw == "F" {
				reset(arrowKey)
			}
			return
		}
		if raw == "A" {
			emit(arrowKey, "A", 1)
			return
		}
		emit(arrowKey, "E", 1)
		segment(arrowKey, 2, archerArrows(raw))
	}
	segment = func(prefix string, first, last int) {
		for i := first; i <= last && !r.overflow; i++ {
			arrowKey := prefix + "-ea" + strconv.Itoa(i)
			raw := r.save.Skills[arrowKey]
			if assistBeforeArrow(arrowKey, raw) {
				if raw == "F" {
					reset(arrowKey)
				}
				return
			}
			skill := "E"
			if raw == "A" {
				skill = raw
			}
			r.interrupts(arrowKey, "before")
			emit(arrowKey, skill, i)
			r.interrupts(arrowKey, "after")
			r.evanesciaFUA(arrowKey)
			if skill == "A" {
				return
			}
		}
	}
	segment(key, 2, count)
}
