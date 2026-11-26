package sequence

import (
	"strconv"
	"strings"
)

type fervorState struct {
	owner, triggers, elationSkills, speedTurns int
	amount                                     float64
	ahaBoost, pendingSpeed                     bool
}

func (r *run) recordFervor(row Action) *float64 {
	s := r.fervor
	if s == nil {
		return nil
	}
	owner := &r.actors[s.owner]
	previous, amount := s.amount, s.amount
	cap, lastThreshold := 30.0, 10
	if owner.Eidolon >= 2 {
		cap, lastThreshold = 50, 50
	} else if owner.Eidolon == 1 {
		lastThreshold = 30
	}
	if row.CharacterID == owner.ID {
		switch row.Skill {
		case "E":
			amount += 4
			s.triggers = 6
		case "Q":
			amount += 8
			s.pendingSpeed = true
		case "ES":
			if row.ElationSkill {
				s.elationSkills++
				inMoment := strings.HasPrefix(row.ElationParent, "@aha-") || strings.HasSuffix(row.ElationParent, "-extra-aha")
				if row.EnhancedElation && (owner.Eidolon < 6 || inMoment) {
					amount = 0
				}
				if owner.Eidolon >= 2 {
					amount += 4
				}
			}
		}
	} else if idx, ok := r.ids[row.CharacterID]; ok && row.CharacterID != "@av0" && !row.AhaInstant && !row.MemeAdvance {
		attacker := &r.actors[idx]
		if idx == r.souldragon || attacker.ordered == 0 && (attacker.Kind == "角色" || attacker.Kind == "忆灵" || attacker.Kind == "非忆灵") {
			basic := row.Skill == "" || row.Skill == "A"
			forced := attacker.forcedAttack(row)
			// Legacy Fervor receives the inverse of the stored attackDisabled flag.
			attack := forced || !attacker.nonAttacking(row.Skill) && r.save.AttackDisabled[row.Key]
			if attack {
				amount++
				if r.elationRoster == 1 && !s.ahaBoost {
					s.ahaBoost = true
					r.refreshAha()
				}
			}
			if attacker.Kind == "角色" && !row.ElationSkill && s.triggers > 0 && (basic || strings.ContainsAny(row.Skill, "EQ") || row.FUA) {
				s.triggers--
				amount++
				if attack && row.BladeExtra {
					amount--
				}
			}
		}
	}
	if value, err := strconv.ParseFloat(strings.TrimSpace(row.Resources["热意"]), 64); err == nil && isFinite(value) {
		amount = value
	}
	amount = min(cap, max(0, amount))
	s.amount = amount
	if !row.AhaInstant && row.CharacterID != "@av0" {
		for threshold := 10; threshold <= lastThreshold; threshold += 10 {
			if previous < float64(threshold) && amount >= float64(threshold) {
				r.emitElationSkill(s.owner, row.Key, "-fervor-"+strconv.Itoa(threshold), false)
			}
		}
	}
	return &amount
}

func (r *run) finishFervorTurn(idx int) {
	s := r.fervor
	if s == nil || s.owner != idx {
		return
	}
	a := &r.actors[idx]
	if s.pendingSpeed {
		s.pendingSpeed = false
		if s.speedTurns == 0 {
			r.preserveDistance(idx, a.speed+a.base*.3)
		}
		s.speedTurns = 4
	} else if s.speedTurns > 0 {
		s.speedTurns--
		if s.speedTurns == 0 {
			r.changeSpeed(idx, -a.base*.3)
		}
	}
}
