package sequence

import "slices"

// Opening effects rescale the distance already scheduled from the configured
// speed, which can include an opening advance.
func (r *run) applyOpeningSpeed() {
	herta, huohuo, hyacine, entry := false, false, false, false
	owner := -1
	dahlia := false
	for i := range r.actors {
		a := &r.actors[i]
		herta = herta || (a.cid() == "1401" && a.Eidolon >= 4)
		huohuo = huohuo || (a.hasPassive("teamSpeedBuff12") && a.Eidolon >= 1)
		hyacine = hyacine || (a.cid() == "1409" && a.Eidolon >= 2)
		dahlia = dahlia || a.hasPassive("dancePartnerSpeedBuff30")
		if owner < 0 && a.hasPassive("meritSpeedBuff20") {
			owner = i
		}
	}
	for _, c := range r.save.Characters {
		entry = entry || c.Cone == 23063
	}
	hyacineToggle := r.save.HyacineE2 == nil || *r.save.HyacineE2
	r.hyacineSpeed = hyacine && hyacineToggle
	for i := range r.actors {
		a := &r.actors[i]
		if a.Kind != "角色" {
			continue
		}
		if herta && a.rule != nil && a.rule.Path == "Erudition" {
			r.addSpeed(i, .12)
		}
		if huohuo {
			r.addSpeed(i, .12)
			r.recordRobinPercent(i, .12)
		}
	}
	if target, ok := r.ids[r.save.MeritTarget]; ok && owner >= 0 && r.actors[owner].Technique {
		r.merit(owner, target, false)
	}
	if target, ok := r.ids[r.save.DancePartner]; ok && dahlia && slices.Contains([]string{"1405", "1315", "1310", "1408"}, r.actors[target].cid()) {
		r.addSpeed(target, .3)
	}
	for i := range r.actors {
		if !r.actors[i].ally() {
			continue
		}
		if r.hyacineSpeed {
			r.addSpeed(i, .3)
		}
		// The legacy save toggle also feeds the songbirds' derived speed.
		if hyacineToggle {
			r.recordRobinPercent(i, .3)
		}
		if entry {
			r.addSpeed(i, .2)
			r.actors[i].entryTurns = 2
		}
	}
}

func (r *run) addSpeed(idx int, ratio float64) {
	a := &r.actors[idx]
	old := a.speed
	a.speed += a.base * ratio
	if a.next > r.now {
		a.next = r.now + (a.next-r.now)*old/a.speed
	}
}

func (r *run) messenger(caster int) {
	for i := range r.actors {
		a := &r.actors[i]
		if !a.ally() {
			continue
		}
		if a.messengerTurns == 0 {
			r.addSpeed(i, .12)
			r.recordRobinPercent(i, .12)
		}
		a.messengerTurns = 1
		if i == caster {
			a.messengerPending = true
		}
	}
}

func (a *actor) nonAttackQ() bool {
	switch a.effect("Q") {
	case "robinUltimate", "allyTargetSelectable", "elationTrailblazerUltimate", "spRobinUltimate", "pearlUltimate", "cyreneUltimate":
		return true
	}
	return a.cid() == "1303" || a.effect("W") == "counterW"
}
