package sequence

func (r *run) setVendetta(key string) {
	requested, exists := r.save.MydeiVendetta[key]
	if !exists || r.mydei < 0 {
		return
	}
	a := &r.actors[r.mydei]
	if a.vendetta == requested {
		return
	}
	a.vendetta = requested
	if requested {
		a.next = r.now
	}
}

func (r *run) godslayer(key string) {
	if !r.save.MydeiGodslayer[key] || r.mydei < 0 {
		return
	}
	a := &r.actors[r.mydei]
	if !a.vendetta {
		return
	}
	r.emit(Action{Key: key + "-mydei-godslayer", CharacterID: a.ID, DisplayName: a.Name, AV: r.now, Skill: "E", Speed: a.speed, Godslayer: true, Locked: true, group: key})
}
