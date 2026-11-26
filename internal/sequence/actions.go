package sequence

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

func (r *run) interrupts(key, timing string) bool {
	if r.overflow {
		return false
	}
	if r.planner != nil {
		found := false
		for i := 0; i < 4; i++ {
			caster := r.planner.NextUltimate(key, r.activeID, timing, r.now)
			if caster == "" {
				break
			}
			idx, ok := r.ids[caster]
			if !ok {
				break
			}
			qKey := key + "-" + timing + "-interrupt-" + strconv.Itoa(i)
			r.ultimate(idx, qKey, qKey, timing, "", false)
			found = true
		}
		return found
	}
	found := false
	for i, q := range r.save.Interrupts[key] {
		if q.Timing != timing {
			continue
		}
		if idx, ok := r.ids[q.Actor]; ok {
			interruptKey := key + "-interrupt-" + strconv.Itoa(i)
			group := ""
			if timing == "after" {
				group = key
			}
			r.ultimate(idx, interruptKey, interruptKey, timing, group, false)
			found = true
		} else {
			r.warning("插入终结技的角色不存在：" + q.Actor)
		}
	}
	return found
}

func (a *actor) effect(skill string) string {
	if a.rule == nil {
		return ""
	}
	return a.rule.Effects[skill]
}
func (a *actor) ally() bool { return a.Kind == "角色" || a.Kind == "忆灵" }
func (a *actor) hasPassive(passive string) bool {
	return a.rule != nil && slices.Contains(a.rule.Passives, passive)
}
func (a *actor) cid() string {
	if a.rule == nil {
		return ""
	}
	return a.rule.basic.CID
}

func (r *run) natural(idx int, key string) {
	a := &r.actors[idx]
	r.startStarTurn(idx)
	if r.planner != nil {
		r.planner.BeginTurn(a.ID)
	}
	wasGodmode := a.godmodeTurns > 0
	wasBlocked := a.blocked
	oldSpeed := a.speed
	raw, ok := r.save.Skills[key]
	if !ok && r.save.UltOverrides[key] {
		raw = "Q"
	}
	if ok && !a.acceptsManualSkill(raw) {
		raw = ""
	}
	if wasGodmode {
		raw = "A"
	}
	if r.planner != nil {
		raw = r.planner.Skill(key, a.ID, a.turn, false)
	}
	if a.savedSkill != "" {
		raw, a.savedSkill = a.savedSkill, ""
	}
	forceSaberA := a.saberForceA
	if forceSaberA {
		a.saberForceA, raw = false, "A"
	}
	if idx == r.gil {
		raw = "A"
		if a.interestUnlocked {
			raw = "E"
		}
	}
	garmentOwner, garmentAction := r.ids[a.garment.owner]
	garmentAction = a.garment.owner != "" && garmentAction
	if garmentAction {
		raw = r.actors[garmentOwner].rule.garment.Skill
	}
	assistant, assistCount, skipAssistFollowup := r.assistProfile(idx, raw)
	raw = strings.ReplaceAll(raw, "F", "")
	main := raw
	selfQ := raw == "AQ" || raw == "EQ" || raw == "QA" || raw == "QE"
	front := selfQ && raw[0] == 'Q'
	if selfQ {
		main = strings.ReplaceAll(raw, "Q", "")
	}
	arrows := 0
	if idx == r.archer {
		arrows = archerArrows(main)
		if arrows > 0 {
			main = "E"
		}
	}
	hertaPull := a.cid() == "1401" && a.Eidolon >= 2 && main == "E" && a.inspiration > 0
	hadEveySpeed := a.eveySpeed > 0
	r.emitAssists(assistant, key, assistCount, true, true)
	before := !skipAssistFollowup && r.interrupts(key, "before")
	if before {
		a.blocked = true
	}
	if front && !skipAssistFollowup {
		r.ultimate(idx, key+"-q", key, "before", key, true)
	}
	if front && a.Eidolon >= 2 && a.effect("Q") == "summonPollux" {
		a.savedSkill = main
		a.turn++
		r.interrupts(key, "after")
		if before {
			a.blocked = false
		}
		return
	}
	if a.Kind == "敌人" && wasBlocked {
		a.blocked = false
	}
	if !skipAssistFollowup && a.godmodeTurns > 0 {
		a.godmodeTurns--
	}
	row := Action{Key: key, CharacterID: a.ID, ActionNo: a.turn, AV: r.now, Skill: main, Speed: oldSpeed, Locked: a.godmodeTurns > 0 || forceSaberA || idx == r.gil || garmentAction, Combustion: a.combustion != nil, ArcherMulti: arrows > 1, AssistFollowUp: assistant >= 0, AglaeaSupreme: a.aglaea.preSupremeSpeed > 0, GarmentAction: garmentAction}
	if garmentAction {
		row.DisplayName, row.TargetKind, row.MemospriteAction, row.MemospriteOwner = a.Name, a.Kind, true, a.garment.owner
	}
	if a.memeOwner != "" {
		row.DisplayName, row.TargetKind, row.MemospriteAction, row.MemospriteOwner = a.Name, a.Kind, true, a.memeOwner
		row.MemeAdvance = a.memeSource != ""
	}
	if !skipAssistFollowup {
		if !strings.Contains(main, "Q") {
			owner := a
			if garmentAction {
				owner = &r.actors[garmentOwner]
			}
			for i := range owner.odes {
				if owner.odes[i].romanceCharged {
					owner.odes[i].romanceCharged = false
					row.RomanceAction = true
					break
				}
			}
		}
		r.emit(row)
		if garmentAction {
			r.garmentStacks(garmentOwner, false)
		}
		a.consumeOdes(main, true)
		if arrows > 1 {
			r.emitArcherArrows(idx, key, oldSpeed, arrows)
		}
	}
	if main == "Q" && a.effect("Q") == "cyreneUltimate" {
		r.cyreneUltimate(idx, key, false, false)
	}
	if idx == r.danHeng && strings.Contains(main, "E") {
		if target, ok := r.target(idx, key); ok {
			r.setBondmate(r.actors[target].ID)
		}
	}
	if row.MemeAdvance {
		r.applyMemeAdvance(idx, key)
	}
	if strings.Contains(main, "E") && a.effect("E") == "allyTargetSelectable" && a.rule.basic.CID == "1412" {
		if target, ok := r.target(idx, key); ok {
			r.merit(idx, target, true)
		}
	}
	if main == "Q" && a.effect("W") == "counterW" {
		r.enterDomain(idx, key)
		if wasBlocked {
			a.blocked = false
		}
		r.interrupts(key, "after")
		if before {
			a.blocked = false
		}
		return
	}
	if hadEveySpeed {
		a.speed -= a.eveySpeed
		a.eveySpeed = 0
	}
	if change, ok := r.save.SpeedAdjustments[key]; ok && !garmentAction {
		delta := float64(change.Value)
		if change.Mode == "relative" {
			delta *= a.base / 100
		}
		if a.speed+delta > 0 {
			a.speed += delta
			if delta != 0 && a.elation() {
				r.refreshAha()
			}
		}
	}
	if a.ally() {
		r.expireDomainSpeed()
	}
	justActivated := main == "Q" && r.activateCombustion(idx)
	a.turn++
	if !justActivated && (r.domain == nil || idx != r.domain.owner) {
		a.next = r.now + 10000/a.speed
		if hertaPull {
			a.next = r.now + (a.next-r.now)*.65
		}
	}
	if selfQ && !front && !skipAssistFollowup {
		r.ultimate(idx, key+"-q", key, "after", key, false)
	}
	if main == "Q" && !justActivated {
		r.ultimateAdvances(idx, a.speed, true)
	} else if justActivated {
		r.ultimateAdvances(idx, 0, true)
	}
	if strings.Contains(main, "A") && a.effect("A") == "selfAdvance30" {
		r.advance(idx, 3000/oldSpeed)
	}
	if strings.Contains(main, "E") {
		switch a.effect("E") {
		case "allyPullToCurrent", "sundayPullWithMemosprite":
			if target, ok := r.target(idx, key); ok && a.allyAdvanceBlock == 0 {
				p := &r.actors[target]
				sunday := a.effect("E") == "sundayPullWithMemosprite"
				if !p.blocked && (!sunday || (p.Kind == "角色" && (p.rule == nil || p.rule.Path != "Harmony"))) {
					if !r.fullFeverPull(target) {
						p.next = r.now
					}
				}
				if sunday && p.Kind == "角色" {
					for j := range r.actors {
						m := &r.actors[j]
						if !m.blocked && !math.IsInf(m.next, 1) && (m.memeOwner == p.ID || m.garment.owner == p.ID || m.pet.kind != "" && m.pet.owner == target || j == r.souldragon && target == r.bondmate) {
							m.next = r.now
						}
					}
				}
			}
		case "allyAdvance50NotPast":
			if target, ok := r.target(idx, key); ok && a.allyAdvanceBlock == 0 {
				r.halfPull(target)
			}
		case "summonMeme":
			r.summonMeme(idx)
		case "summonEvey":
			r.summonPet(idx, "evey", 0, -2)
		case "summonGarmentmaker":
			if r.summonGarment(idx) {
				a.next = r.now
			}
		case "summonSummerSongbirds":
			r.summonSongbirds(idx)
		case "", "allyTargetSelectable", "summonIca":
		default:
			r.warning(a.Name + "的战技排轴机制待迁移：" + a.effect("E"))
		}
	}
	if main != "Q" && a.effect("E") == "summonGarmentmaker" && a.Eidolon >= 4 && strings.ContainsAny(main, "AQ") {
		r.garmentStacks(idx, false)
	}
	r.hyacineNormal(idx, key, main, strings.Contains(raw, "Q"), main == "Q", front)
	if main != "Q" {
		r.checkFireflyBreak(idx, key, row.ActionNo)
	}
	if main == "Q" {
		if a.effect("E") == "summonMeme" {
			r.summonMeme(idx)
			a.raiseEpic()
		}
		r.ultimateEffects(idx, key, key, false)
	}
	if a.effect("E") == "summonMeme" {
		r.consumeEpic(idx, key, main, strings.Contains(raw, "Q"), front)
	}
	if a.memeOwner != "" && r.save.MemeKills[key] {
		r.killMeme()
	}
	if a.entryTurns > 0 {
		a.entryTurns--
		if a.entryTurns == 0 {
			r.changeSpeed(idx, -a.base*.2)
		}
	}
	if a.messengerPending {
		a.messengerPending = false
	} else if a.messengerTurns > 0 {
		a.messengerTurns--
		if a.messengerTurns == 0 {
			r.changeSpeed(idx, -a.base*.12)
			r.recordRobinPercent(idx, -.12)
		}
	}
	if a.skipMeritTick {
		a.skipMeritTick = false
	} else if a.meritTurns > 0 {
		a.meritTurns--
		if a.meritTurns == 0 {
			r.changeSpeed(idx, -20)
		}
	}
	a.allyAdvanceBlock = max(0, a.allyAdvanceBlock-1)
	r.finishFervorTurn(idx)
	if wasBlocked {
		a.blocked = false
	}
	if !skipAssistFollowup {
		r.interrupts(key, "after")
	}
	if a.ally() && !skipAssistFollowup {
		r.godmodeExtra(key)
	}
	r.primeMeme(key)
	r.eveyTrigger(key)
	r.godslayer(key)
	if !skipAssistFollowup {
		r.evanesciaFUA(key)
	}
	r.saberPull(key)
	if before {
		a.blocked = false
	}
}

func (a *actor) acceptsManualSkill(value string) bool {
	skill := strings.ToUpper(strings.TrimSpace(value))
	if skill == "" {
		return true
	}
	if a.Kind != "角色" || skill == "Q" || strings.Contains(skill, "A") && strings.Contains(skill, "E") {
		return false
	}
	if strings.Contains(skill, "W") && (a.effect("W") != "counterW" || skill == "EW" && a.Eidolon < 2) {
		return false
	}
	if strings.Contains(skill, "F") && (len(skill) > 2 || !strings.HasPrefix(skill, "F")) {
		return false
	}
	if n, err := strconv.Atoi(strings.TrimSuffix(skill, "E")); err == nil && strings.HasSuffix(skill, "E") {
		return a.effect("Q") == "archerUltimate" && n >= 1 && n <= 5
	}
	return !strings.ContainsFunc(skill, func(c rune) bool { return !strings.ContainsRune("AEQWFMSZ", c) })
}

func (r *run) target(idx int, key string) (int, bool) {
	id, ok := r.save.SkillTargets[key]
	if !ok && (r.actors[idx].rule == nil || !slices.Contains(r.actors[idx].rule.Semantics, "noDefaultSkillTarget")) {
		id = r.save.DefaultSkillTargets[r.actors[idx].ID]
	}
	i, ok := r.ids[id]
	return i, ok && r.actors[i].ally()
}

func (r *run) advance(idx int, value float64) {
	a := &r.actors[idx]
	if r.inFever(idx) {
		r.fever.advanced += value * a.speed
		return
	}
	if !a.blocked {
		a.next = max(r.now, a.next-value)
	}
}

func (r *run) ultimate(idx int, key, source, timing, group string, front bool) {
	a := &r.actors[idx]
	r.setVendetta(key)
	speed := a.speed
	r.emit(Action{Key: key, CharacterID: a.ID, AV: r.now, Speed: speed, Skill: "Q", Timing: timing, group: group})
	r.primeMeme(key)
	a.consumeOdes("Q", false)
	if a.effect("Q") == "cyreneUltimate" {
		r.cyreneUltimate(idx, source, front, key == source)
	}
	if a.effect("Q") == "extraAhaAfterUltimate" {
		r.extraAha(key, false)
	}
	r.ultimateEffects(idx, key, source, front)
	r.ultimateAdvances(idx, speed, false)
	if a.ally() {
		r.expireDomainSpeed()
	}
	if a.effect("W") == "counterW" {
		r.enterDomain(idx, source)
	}
	if a.effect("E") == "summonIca" {
		a.icaOnField, a.afterRain = true, 3
		r.emitIca(idx, key)
	}
	r.godmodeExtra(key)
	r.evanesciaFUA(key)
	r.godslayer(key)
}

func (r *run) ultimateEffects(idx int, key, source string, front bool) {
	a := &r.actors[idx]
	if idx == r.saber {
		a.saberForceA = true
	}
	target, targetOK := r.target(idx, key)
	if !targetOK && key != source {
		target, targetOK = r.target(idx, source)
	}
	if a.Kind == "角色" && a.Messenger && (targetOK || r.save.AttackDisabled[key] || a.nonAttackQ()) {
		r.messenger(idx)
	}
	r.tribbieUltimate(idx, source)
	if a.effect("E") == "summonMeme" {
		r.summonMeme(idx)
		a.raiseEpic()
	}
	switch a.effect("Q") {
	case "robinUltimate":
		a.blocked, a.speed = true, 90
		a.next = r.now + 10000/a.speed
		order := make([]int, 0, len(r.actors))
		for i, p := range r.actors {
			if a.allyAdvanceBlock == 0 && idx != i && p.ally() && !math.IsInf(p.next, 1) {
				order = append(order, i)
			}
		}
		sort.SliceStable(order, func(i, j int) bool { return r.actors[order[i]].next < r.actors[order[j]].next })
		for k, i := range order {
			if !r.fullFeverPull(i) {
				r.actors[i].next = r.now + float64(k)*.0001
			}
		}
	case "selfAdvance100":
		if a.cid() == "1506" {
			a.godmodeTurns = 3
		}
		if !front {
			a.next = r.now
		}
	case "fireflyCombustion":
		r.activateCombustion(idx)
	case "aglaeaSupreme":
		r.aglaeaUltimate(idx)
	case "summonEvey":
		r.summonPet(idx, "evey", 0, -2)
	case "summonPollux":
		r.summonPollux(idx, false)
	case "pearlUltimate":
		if targetOK {
			r.pearlUltimate(idx, target, source)
		}
	case "spRobinUltimate":
		r.robinUltimate(idx, source)
	case "elationTrailblazerUltimate":
		if target, ok := r.ids[r.save.SkillTargets[source]]; ok && r.actors[target].ally() {
			if r.actors[target].elation() {
				r.elationSkill(target, source)
			} else {
				r.halfPull(target)
			}
		}
	case "", "teamAdvance24", "allyTargetSelectable", "extraAhaAfterUltimate", "cyreneUltimate", "archerUltimate":
	default:
		r.warning(a.Name + "的终结技排轴机制待迁移：" + a.effect("Q"))
	}
	if a.hasPassive("killReset") && a.Eidolon >= 4 && r.save.KillToggles[source] {
		a.next = r.now
	}
}

func (r *run) ultimateAdvances(idx int, speed float64, windFirst bool) {
	a := &r.actors[idx]
	if a.Kind != "角色" {
		return
	}
	if windFirst && a.Wind && speed > 0 {
		r.advance(idx, 2500/speed)
	}
	team := 0.0
	if a.rule != nil && a.rule.Path == "Harmony" && (a.Dance || a.Cone == 21018) {
		team = 1400 + 200*float64(a.Refinement)
	} else if a.Eidolon >= 2 && a.effect("Q") == "teamAdvance24" {
		team = 2400
	}
	if team > 0 {
		for i, p := range r.actors {
			if p.ally() && (i == idx || a.allyAdvanceBlock == 0) {
				r.advance(i, team/p.speed)
			}
		}
	}
	if !windFirst && a.Wind {
		r.advance(idx, 2500/speed)
	}
}

func (r *run) enterDomain(idx int, key string) {
	a := &r.actors[idx]
	rule := a.rule.domain
	coeff := rule.Normal
	if a.Eidolon >= 1 {
		coeff = rule.E1
	}
	if coeff <= 0 || rule.Slots <= 0 {
		r.warning("境界缺少速度或回合定义")
		return
	}
	stop := rule.Slots - 1
	for _, ode := range a.odes {
		if slices.Contains(ode.rule.Effects, "endlessCounterWDomain") {
			stop = max(0, int(math.Ceil((r.limit-r.now)/(10000/a.base/coeff/float64(max(1, rule.Slots-1))))))
			break
		}
	}
	for i := 0; i <= stop; i++ {
		if r.save.DomainEnd[key+"-domain-"+strconv.Itoa(i)] {
			stop = i
			break
		}
	}
	r.domain = &domain{owner: idx, prefix: key, start: r.now, interval: 10000 / a.base / coeff / float64(max(1, rule.Slots-1)), end: stop, rule: rule}
	a.next = r.now
	for i := range r.actors {
		p := &r.actors[i]
		if i != idx && (p.ally() || p.furyCountdown || p.feverCountdown) && !math.IsInf(p.next, 1) {
			p.frozen = max(0, p.next-r.now) * p.speed
			p.next = r.now + 99999
		}
	}
}

func (r *run) domainAction() {
	d := r.domain
	a := &r.actors[d.owner]
	key := d.prefix + "-domain-" + strconv.Itoa(d.index)
	final := d.index >= d.end
	skill := r.save.Skills[key]
	if final {
		skill = d.rule.Final
	} else if a.Eidolon < 2 && (skill == "EA" || skill == "EW") {
		skill = ""
	}
	if !final && r.planner != nil {
		skill = r.planner.Skill(key, a.ID, d.index+1, true)
	}
	r.emit(Action{Key: key, CharacterID: a.ID, ActionNo: d.index + 1, AV: r.now, Skill: skill, Speed: a.speed, Domain: true, Final: final, group: key})
	for _, trigger := range d.rule.EnemyTriggers {
		if final || !strings.Contains(skill, trigger) {
			continue
		}
		for i := range r.actors {
			p := &r.actors[i]
			if p.Kind != "敌人" {
				continue
			}
			r.emit(Action{Key: key + "-enemy-" + p.ID, CharacterID: p.ID, ActionNo: p.turn, AV: r.now, Speed: p.speed, group: key})
			p.turn++
			p.next = r.now + 10000/p.speed
		}
		break
	}
	if !final {
		d.index++
		a.next = d.start + d.interval*float64(d.index)
		return
	}
	a.turn++
	for i := range r.actors {
		p := &r.actors[i]
		if !(p.ally() || p.furyCountdown || p.feverCountdown) || math.IsInf(p.next, 1) {
			continue
		}
		distance := p.frozen
		if i == d.owner {
			distance = 10000
		}
		if !p.blocked && p.domainBonus == 0 && !p.furyCountdown && p.songbirdsOwner == "" {
			p.domainBonus = p.base * d.rule.EndSpeed
			p.speed += p.domainBonus
			r.recordRobinPercent(i, d.rule.EndSpeed)
		}
		p.next = r.now + distance/p.speed
		p.frozen = 0
	}
	r.domain = nil
}

func (r *run) expireDomainSpeed() {
	for i := range r.actors {
		p := &r.actors[i]
		if p.domainBonus <= 0 {
			continue
		}
		distance := max(0, p.next-r.now) * p.speed
		p.speed -= p.domainBonus
		p.domainBonus = 0
		p.next = r.now + distance/p.speed
	}
}

func (r *run) changeSpeed(i int, delta float64) {
	p := &r.actors[i]
	old := p.speed
	p.speed = max(.001, old+delta)
	if p.next > r.now {
		p.next = r.now + (p.next-r.now)*old/p.speed
	} else {
		p.next = r.now + 10000/p.speed
	}
}

func (r *run) merit(owner, target int, duringTurn bool) {
	for i := range r.actors {
		if i != owner && i != target {
			continue
		}
		p := &r.actors[i]
		if p.meritTurns == 0 {
			r.changeSpeed(i, 20)
		}
		p.meritTurns = 3
		p.skipMeritTick = duringTurn && i == owner
	}
}
