package sequence

import (
	"math"
	"strconv"
	"strings"
)

func (r *run) initGilgamesh() {
	r.gil, r.saber = r.findCID("1509"), r.findCID("1014")
	if r.gil < 0 {
		return
	}
	a := &r.actors[r.gil]
	if a.Eidolon >= 2 {
		a.interest = 5
	}
	if a.Technique {
		a.interest += 3
	}
}

func (r *run) gilgameshRecord(action *Action) bool {
	if r.gil < 0 {
		return false
	}
	a := &r.actors[r.gil]
	actorIndex, exists := r.ids[action.CharacterID]
	fromSave := exists && r.actors[actorIndex].ordered == 0
	own := action.CharacterID == a.ID
	manual, err := strconv.ParseFloat(strings.TrimSpace(action.Resources["兴致"]), 64)
	if action.CharacterID != "@av0" && !action.GilCombo {
		switch {
		case own:
			if action.Skill == "E" {
				a.interest = 0
			}
		case action.AhaInstant && r.domain == nil:
			a.interest += float64(r.elationRoster)
		case fromSave && !action.ElationSkill:
			switch r.actors[actorIndex].Kind {
			case "角色", "忆灵", "非忆灵":
				a.interest++
				if action.Domain && (action.Skill == "EA" || action.Skill == "EW") {
					a.interest++
				}
			}
		}
		if fromSave && r.actors[actorIndex].Kind == "角色" && action.Skill == "Q" && !action.Final {
			a.interest += 2
			if own && a.Eidolon >= 2 {
				a.interest += 5
			}
		}
	}
	combo := false
	if fromSave && r.saber >= 0 && (actorIndex == r.gil || actorIndex == r.saber) &&
		(action.FUA || action.Skill == "" || action.Skill == "A" || !r.save.AttackDisabled[action.Key]) {
		a.pairAttacks++
		if a.pairAttacks%8 == 0 {
			a.interest += 3
			combo = true
		}
	}
	if err == nil && isFinite(manual) {
		a.interest = max(0, manual)
	}
	old := a.speed
	a.speed = float64(a.Speed) + a.base*.1*a.interest
	if !own && a.next > action.AV && !math.IsInf(a.next, 1) {
		a.next = action.AV + (a.next-action.AV)*old/a.speed
	}
	if a.interest >= 10 {
		a.interestUnlocked = true
	}
	interest := a.interest
	action.GilInterest = &interest
	return combo
}

func (r *run) emitGilgameshCombo(source Action) {
	a := &r.actors[r.gil]
	r.emit(Action{Key: source.Key + "-gilgamesh-combo-fua", CharacterID: a.ID, DisplayName: a.Name, AV: source.AV, Speed: a.speed, Skill: "Z", FUA: true, Locked: true, GilCombo: true, group: originalParent(source.Key)})
}

func (r *run) gilgameshTechnique(key string) {
	if r.gil < 0 {
		return
	}
	a := &r.actors[r.gil]
	if a.Technique {
		r.emit(Action{Key: key + "-gilgamesh-technique", CharacterID: a.ID, DisplayName: a.Name, AV: r.now, Speed: a.speed, Skill: "T", Locked: true, GilTechnique: true, group: key})
	}
}

func (r *run) saberPull(key string) {
	if r.saber >= 0 && r.save.SaberAdvance[key] {
		r.actors[r.saber].next = r.now
	}
}
