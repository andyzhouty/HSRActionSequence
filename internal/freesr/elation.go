package freesr

import (
	"fmt"
	"maps"
	"slices"

	"hsractionsequence/internal/gamedata"
)

func applyElationCone(cid string, cone, refinement int, data *gamedata.DamageMetadata, totals map[string]float64) error {
	var property string
	switch cone {
	case 23057, 23054:
		property = "SpeedAddedRatio"
	case 23055:
		property = "DefenceAddedRatio"
	case 23053:
		property = "CriticalDamageBase"
	case 23044, 23065:
		property = "BaseSpeedDelta"
	case 21064:
		property = "ElationDamageAddedRatioBase"
	case 23058:
		p, err := data.Cone(cone, refinement, 7)
		if err != nil {
			return err
		}
		totals["CriticalDamageBase"] += p[0]
		maximum := float64(data.Characters[cid].UltimateCost)
		totals["SPRatioBase"] += p[3] + min(p[6], max(0, maximum-p[4]))/10*p[5]
		return nil
	default:
		return fmt.Errorf("unsupported elation light cone %d", cone)
	}
	p, err := data.Cone(cone, refinement, 1)
	if err != nil {
		return err
	}
	totals[property] += p[0]
	return nil
}

func applyPhainonCone(cone, refinement int, data *gamedata.DamageMetadata, totals map[string]float64) error {
	var property string
	switch cone {
	case 23044:
		property = "BaseSpeedDelta"
	case 23003:
		property = "SPRatioBase"
	case 23019:
		property = "BreakDamageAddedRatioBase"
	case 23026, 21018, 21027, 21015:
		return nil
	default:
		return fmt.Errorf("unsupported Phainon light cone %d", cone)
	}
	p, err := data.Cone(cone, refinement, 1)
	if err != nil {
		return err
	}
	totals[property] += p[0]
	return nil
}

func elationSets(sets map[string]int, totals map[string]float64) error {
	for _, id := range slices.Sorted(maps.Keys(sets)) {
		count := sets[id]
		var property string
		var amount float64
		switch id {
		case "314", "102", "123":
			property, amount = "AttackAddedRatio", .12
		case "129", "126":
			property, amount = "CriticalDamageBase", .16
		case "325":
			property, amount = "ElationDamageAddedRatioBase", .08
		case "130", "329", "133", "114", "121":
			property, amount = "SpeedAddedRatio", .06
		case "310":
			property, amount = "StatusResistanceBase", .1
		case "317", "308":
			property, amount = "SPRatioBase", .05
		case "110":
			property, amount = "WindAddedRatio", .1
		case "309":
			property, amount = "CriticalChanceBase", .08
		default:
			return fmt.Errorf("unsupported elation relic set %s", id)
		}
		if count >= 2 {
			totals[property] += amount
		}
		if id == "102" && count >= 4 {
			totals["SpeedAddedRatio"] += .06
		}
	}
	return nil
}
