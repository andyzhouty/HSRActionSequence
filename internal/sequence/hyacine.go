package sequence

func (r *run) emitIca(idx int, source string) {
	if r.overflow {
		return
	}
	a := &r.actors[idx]
	key := source + "-ica"
	r.interrupts(key, "before")
	r.emit(Action{Key: key, CharacterID: a.ID + "-ica", DisplayName: "小伊卡", TargetKind: "忆灵", AV: r.now, Skill: "A", MemospriteAction: true, MemospriteOwner: a.ID, IcaAction: true, Locked: true})
	r.interrupts(key, "after")
}

func (r *run) killIca() {
	idx := r.findCID("1409")
	if idx < 0 {
		return
	}
	a := &r.actors[idx]
	if !a.icaOnField {
		return
	}
	a.icaOnField, a.afterRain = false, 0
	a.next = max(r.now, a.next-3000/a.speed)
}

func (r *run) hyacineNormal(idx int, key, skill string, usesQ, mainQ, front bool) {
	a := &r.actors[idx]
	if a.effect("E") != "summonIca" {
		return
	}
	if mainQ {
		a.icaOnField, a.afterRain = true, 3
		r.emitIca(idx, key+"-q")
	}
	if skill == "E" {
		a.icaOnField = true
	}
	if (!usesQ || front) && a.icaOnField && a.afterRain > 0 && (skill == "" || skill == "A" || skill == "E") {
		a.afterRain--
		r.emitIca(idx, key)
	}
}
