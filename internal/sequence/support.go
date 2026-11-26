package sequence

import "strings"

func (r *run) setBondmate(target string) {
	idx, ok := r.ids[target]
	if r.danHeng < 0 || !ok || r.actors[idx].Kind != "角色" {
		return
	}
	if r.souldragon < 0 {
		id := r.actors[r.danHeng].ID + "-souldragon"
		if _, exists := r.ids[id]; exists {
			r.warning("龙灵行动 ID 冲突：" + id)
			return
		}
		const speed = 165
		r.souldragon = len(r.actors)
		r.ids[id] = r.souldragon
		r.activationOrder++
		r.actors = append(r.actors, actor{Character: ScheduledCharacter(id, "龙灵", "非忆灵", speed), base: speed, speed: speed, turn: 1, next: r.now + 10000.0/speed, ordered: r.activationOrder})
	}
	r.bondmate = idx
}

func (r *run) souldragonRecord(row Action) {
	if r.souldragon < 0 || row.Souldragon {
		return
	}
	dragon := &r.actors[r.souldragon]
	advance := func(fraction float64) { dragon.next = max(row.AV, dragon.next-10000*fraction/dragon.speed) }
	owner := &r.actors[r.danHeng]
	if row.CharacterID == owner.ID && row.Skill == "Q" && owner.Eidolon >= 2 {
		advance(1)
	}
	if row.MemospriteAction && r.save.OdeSelections[row.Key].Target == owner.ID {
		r.souldragonAction(row.Key + "-souldragon")
	}
	bondmate := &r.actors[r.bondmate]
	if row.CharacterID == "@aha" && bondmate.elation() && (bondmate.cid() != "1506" || bondmate.godmodeTurns > 0) {
		advance(.15)
		return
	}
	if row.CharacterID != bondmate.ID {
		return
	}
	if bondmate.cid() == "1506" && (row.Skill == "Q" || row.ElationSkill && bondmate.godmodeTurns == 0) {
		return
	}
	forced := row.Skill == "" || row.Skill == "A" || row.Assist || row.GilTechnique || ((bondmate.cid() == "1513" || bondmate.effect("Q") == "archerUltimate") && (row.Skill == "E" || row.Skill == "Q"))
	if !forced && (bondmate.nonAttacking(row.Skill) || r.save.AttackDisabled[row.Key]) {
		return
	}
	if row.Domain && len(row.Skill) == 2 {
		advance(.3)
	} else {
		advance(.15)
	}
}

func (r *run) souldragonAction(key string) {
	a := &r.actors[r.souldragon]
	r.emit(Action{Key: key, CharacterID: a.ID, DisplayName: a.Name, TargetKind: a.Kind, ActionNo: a.turn, AV: r.now, Speed: a.speed, Locked: true, Souldragon: true, SouldragonOwner: r.actors[r.bondmate].ID})
	a.turn++
	a.next = r.now + 10000/a.speed
}

func (a *actor) nonAttacking(skill string) bool {
	switch skill {
	case "Q":
		return a.nonAttackQ() && a.effect("Q") != "cyreneUltimate"
	case "E":
		switch a.effect("E") {
		case "allyPullToCurrent", "sundayPullWithMemosprite", "allyAdvance50NotPast", "allyTargetSelectable":
			return true
		}
		return strings.Contains(" 1217 1303 1309 1403 1503 1512 ", " "+a.cid()+" ")
	case "ES":
		return a.cid() == "1503"
	}
	return false
}

func (a *actor) forcedAttack(row Action) bool {
	return row.Skill == "" || row.Skill == "A" || row.Assist || row.GilTechnique ||
		(a.effect("Q") == "archerUltimate" || a.cid() == "1513") && (row.Skill == "E" || row.Skill == "Q")
}

func (r *run) tribbieUltimate(caster int, source string) {
	if r.tribbie < 0 {
		return
	}
	a := &r.actors[r.tribbie]
	if caster == r.tribbie {
		clear(r.tribbieTriggered)
		if a.Eidolon < 6 {
			return
		}
	} else {
		if r.actors[caster].Kind != "角色" || r.tribbieTriggered[caster] {
			return
		}
		r.tribbieTriggered[caster] = true
	}
	r.emit(Action{Key: source + "-tribbie-fua", CharacterID: a.ID, DisplayName: "缇宝", AV: r.now, Skill: "Z", Speed: a.speed, FUA: true, TribbieFUA: true, Locked: true, group: originalParent(source)})
}
