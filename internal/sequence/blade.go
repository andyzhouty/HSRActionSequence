package sequence

import (
	"math"
	"strings"
)

const bladeCountdownSpeed = 70.0

type bladeState struct {
	owner, countdown, stacks int
	pending                  *Action
}

func (r *run) activateBladeFury(row *Action) {
	s := r.blade
	if s == nil || s.countdown >= 0 || row.CharacterID != r.actors[s.owner].ID || row.Skill != "Q" {
		return
	}
	id := row.CharacterID + "-infinite-fury-countdown"
	idx, exists := r.ids[id]
	if exists && !r.actors[idx].furyCountdown {
		r.warning("无量忿怒倒计时 ID 冲突：" + id)
		return
	}
	r.activationOrder++
	countdown := actor{Character: ScheduledCharacter(id, "无量忿怒", "倒计时", bladeCountdownSpeed),
		base: bladeCountdownSpeed, speed: bladeCountdownSpeed, next: row.AV + 10000/bladeCountdownSpeed,
		turn: 1, ordered: r.activationOrder, furyCountdown: true}
	if exists {
		r.actors[idx] = countdown
	} else {
		idx = len(r.actors)
		r.ids[id] = idx
		r.actors = append(r.actors, countdown)
	}
	s.countdown, row.BladeActivation = idx, true
}

func (r *run) endBladeFury(idx int, key string) {
	a := &r.actors[idx]
	r.blade.countdown = -1
	a.next = math.Inf(1)
	r.emit(Action{Key: key, CharacterID: a.ID, DisplayName: a.Name, TargetKind: a.Kind, AV: r.now,
		ActionNo: a.turn, Speed: a.speed, BladeCountdown: true, Locked: true})
}

func (r *run) recordBlade(row *Action) {
	s := r.blade
	if s == nil {
		return
	}
	active := s.countdown >= 0
	if active {
		if r.bladeAttack(*row) {
			s.stacks++
		}
		if row.Domain && (row.Skill == "EA" || row.Skill == "EW") {
			s.stacks++
		}
		if idx, ok := r.ids[row.CharacterID]; ok {
			attacker := &r.actors[idx]
			if attacker.cid() == "1407" && row.Skill == "E" {
				for i := range r.actors {
					a := &r.actors[i]
					if a.pet.kind == "pollux" && a.pet.owner == idx && !math.IsInf(a.next, 1) {
						s.stacks++
						break
					}
				}
			}
			if attacker.effect("E") == "summonMeme" && (row.Skill == "" || row.Skill == "A") && attacker.epic > 0 && attacker.epicPending {
				s.stacks++
			}
		}
	}
	if value, ok := manualResource(row.Resources, "sp刃叠层"); ok {
		s.stacks = value
	}
	stacks := s.stacks
	row.BladeStacks, row.BladeFury = &stacks, &active
	if !r.canBladeTurn(*row) {
		return
	}
	if row.ElationSkill && (strings.HasPrefix(row.ElationParent, "@aha-") || strings.HasSuffix(row.ElationParent, "-extra-aha")) {
		if s.pending == nil {
			s.pending = row
		}
		return
	}
	r.bladeTurn(*row)
}

func (r *run) bladeAttack(row Action) bool {
	if row.BladeActivation || row.BladeCountdown || row.AhaInstant {
		return false
	}
	if idx, ok := r.ids[row.CharacterID]; ok && r.actors[idx].ordered == 0 {
		a := &r.actors[idx]
		if a.cid() == "1506" && (row.Skill == "Q" || row.ElationSkill && a.godmodeTurns == 0) {
			return false
		}
		return a.Kind == "敌人" || a.forcedAttack(row) || !r.save.AttackDisabled[row.Key] && !a.nonAttacking(row.Skill)
	}
	return row.Skill == "" || row.Skill == "A" || row.Assist || row.GilTechnique || !r.save.AttackDisabled[row.Key] && (row.FUA || row.Skill == "Z")
}

func (r *run) canBladeTurn(row Action) bool {
	s := r.blade
	enabled, explicit := r.save.BladeExtraTurns[row.Key]
	return s != nil && s.countdown >= 0 && r.domain == nil && s.stacks >= r.bladeThreshold() && (!explicit || enabled)
}

func (r *run) bladeThreshold() int {
	if r.actors[r.blade.owner].Eidolon >= 2 {
		return 7
	}
	return 9
}

func (r *run) bladeTurn(source Action) {
	s := r.blade
	a := &r.actors[s.owner]
	s.stacks -= r.bladeThreshold()
	if a.Eidolon >= 1 {
		r.actors[s.countdown].next += 10000 / bladeCountdownSpeed * .15
	}
	r.emit(Action{Key: source.Key + "-sp-blade-extra", CharacterID: a.ID, DisplayName: "千冶·刃", AV: source.AV,
		Skill: "E", Speed: a.speed, BladeExtra: true, Locked: true, group: originalParent(source.Key)})
}

func (r *run) flushBladeTurn() {
	if s := r.blade; s != nil && s.pending != nil {
		source := *s.pending
		s.pending = nil
		if r.canBladeTurn(source) {
			r.bladeTurn(source)
		}
	}
}
