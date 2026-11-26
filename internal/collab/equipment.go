package collab

import (
	"fmt"

	"hsractionsequence/internal/gamedata"
)

type equipment struct {
	heretic, banana, lushaka, valkyrie, hero, vonwacq, eagle, arena, memoryCone bool
	dance, sharedEnergy, aeonAttack                                             float64
	ellenCone, astraCone                                                        []float64
	aeonCap                                                                     int
}

func loadEquipment(data *gamedata.DamageMetadata, p Panel, actor int) (equipment, error) {
	var e equipment
	for id, n := range p.Sets {
		if n < 0 || n > 4 {
			return e, fmt.Errorf("invalid relic count for set %s", id)
		}
		switch id {
		case "104":
			e.eagle = n >= 4
		case "125":
			e.valkyrie = n >= 4 && actor == 2
		case "127":
			e.hero = n >= 4 && actor == 3
		case "134":
			e.heretic = n >= 4
		case "308":
			e.vonwacq = n >= 2
		case "309":
			e.arena = n >= 2
		case "317":
			e.lushaka = n >= 2
		case "318":
			e.banana = n >= 2 && actor == 0
		default:
			return e, fmt.Errorf("unsupported live relic set %s", id)
		}
	}
	rank := p.Superimpose
	if rank == 0 {
		rank = 1
	}
	if rank < 1 || rank > 5 {
		return e, fmt.Errorf("invalid light cone superimposition")
	}
	switch p.Cone {
	case 0:
	case 21018:
		params, err := data.Cone(p.Cone, rank, 1)
		if err != nil {
			return e, err
		}
		e.dance = params[0]
	case 21007:
		if actor != 2 {
			return e, fmt.Errorf("light cone 21007 is supported on Huohuo")
		}
		params, err := data.Cone(p.Cone, rank, 2)
		if err != nil {
			return e, err
		}
		e.sharedEnergy = params[1]
	case 23066, 23067:
		if (p.Cone == 23066 && actor != 0) || (p.Cone == 23067 && actor != 1) {
			return e, fmt.Errorf("light cone %d is restricted to its collaboration character", p.Cone)
		}
		params, err := data.Cone(p.Cone, rank, 4)
		if err != nil {
			return e, err
		}
		if actor == 0 {
			e.ellenCone = params
		} else {
			e.astraCone = params
		}
	case 24000:
		if actor != 0 {
			return e, fmt.Errorf("light cone 24000 is supported on Ellen")
		}
		e.aeonAttack, e.aeonCap = float64(3+rank)*0.02, 4
	case 24005:
		if actor != 3 {
			return e, fmt.Errorf("light cone 24005 is supported on Trailblazer")
		}
		e.memoryCone = true
	default:
		return e, fmt.Errorf("unsupported live light cone %d", p.Cone)
	}
	return e, nil
}
