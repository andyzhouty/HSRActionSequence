package sequence

import (
	"strconv"
	"strings"
)

func (r *run) companionFollowUps(row *Action) {
	if r.ashveil < 0 && r.kafka < 0 {
		return
	}
	attacker, hasAttacker := r.ids[row.CharacterID]
	trigger := false
	if hasAttacker && !row.FUA && !row.Domain && !row.BladeActivation && r.actors[attacker].Kind == "角色" {
		a := &r.actors[attacker]
		trigger = a.forcedAttack(*row) || !a.nonAttacking(row.Skill) && !r.save.AttackDisabled[row.Key]
	}
	owners := [...]struct {
		idx, limit                int
		resource, suffix, display string
		toggles                   map[string]bool
		ashveil                   bool
	}{
		{r.ashveil, 3, "不死途追击", "-ashveil-fua", "不死途", r.save.AshveilFUA, true},
		{r.kafka, 2, "卡芙卡追击", "-kafka-fua", "卡芙卡", r.save.KafkaFUA, false},
	}
	for _, owner := range owners {
		if owner.idx < 0 {
			continue
		}
		a := &r.actors[owner.idx]
		enabled, explicit := owner.toggles[row.Key]
		if trigger && attacker != owner.idx && a.companionCharge > 0 && (!explicit || enabled) {
			a.companionCharge--
			r.emit(Action{Key: row.Key + owner.suffix, CharacterID: a.ID, DisplayName: owner.display, AV: row.AV, Skill: "Z", Speed: a.speed,
				FUA: true, Locked: true, AshveilFUA: owner.ashveil, KafkaFUA: !owner.ashveil, group: originalParent(row.Key)})
		}
	}
	for _, owner := range owners {
		if owner.idx < 0 {
			continue
		}
		a := &r.actors[owner.idx]
		if row.CharacterID == a.ID {
			if owner.ashveil && row.Skill == "Q" {
				a.companionCharge = owner.limit
			}
			if !owner.ashveil && (row.Skill == "Q" || row.ActionNo > 0 && !row.FUA) {
				a.companionCharge = min(owner.limit, a.companionCharge+1)
			}
		}
		if value, err := strconv.ParseFloat(strings.TrimSpace(row.Resources[owner.resource]), 64); err == nil && isFinite(value) {
			a.companionCharge = int(min(float64(owner.limit), max(0, value)))
		}
	}
	if r.ashveil >= 0 {
		value := r.actors[r.ashveil].companionCharge
		row.AshveilCharge = &value
	}
	if r.kafka >= 0 {
		value := r.actors[r.kafka].companionCharge
		row.KafkaCharge = &value
	}
}
