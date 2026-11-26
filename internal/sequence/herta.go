package sequence

func (r *run) hertaRecord(row *Action) {
	a := &r.actors[r.herta]
	if row.CharacterID == a.ID {
		switch row.Skill {
		case "Q":
			a.inspiration++
			if a.Eidolon >= 2 {
				a.inspiration++
			}
			a.inspiration = min(4, a.inspiration)
		case "E":
			if a.inspiration > 0 {
				row.HertaEnhanced = true
				if a.Eidolon >= 2 {
					a.inspiration--
				}
			}
		}
	}
	count := a.inspiration
	row.HertaInspiration = &count
}
