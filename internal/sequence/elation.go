package sequence

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

func (a *actor) elation() bool { return a.rule != nil && a.rule.Path == "Elation" }

func (r *run) initElation() {
	r.aha = -1
	for i := range r.actors {
		a := &r.actors[i]
		if a.rule == nil {
			continue
		}
		if a.Kind == "角色" && a.elation() {
			r.elationRoster++
		}
		if a.cid() == "1511" && r.star == nil {
			r.star = &starState{owner: i, moments: make(map[string]starMoment)}
			if a.Eidolon >= 1 {
				r.star.will = 5
			}
		}
		if a.rule.Participant > 0 || a.hasPassive("elationAlwaysLast") {
			r.participants = append(r.participants, i)
		}
		if a.Kind == "角色" && a.cid() == "1513" && r.fervor == nil {
			r.fervor = &fervorState{owner: i, triggers: 6}
			if a.Technique {
				r.fervor.amount = 2
			}
		}
	}
	sort.SliceStable(r.participants, func(i, j int) bool {
		a, b := &r.actors[r.participants[i]], &r.actors[r.participants[j]]
		if a.hasPassive("elationAlwaysLast") != b.hasPassive("elationAlwaysLast") {
			return b.hasPassive("elationAlwaysLast")
		}
		return a.rule.Participant < b.rule.Participant
	})
	speed := r.ahaSpeed()
	if speed > 80 {
		r.aha = len(r.actors)
		r.actors = append(r.actors, actor{Character: Character{ID: "@aha", Kind: "阿哈"}, speed: speed, base: speed, next: 10000 / speed, turn: 1})
	}
}

func (r *run) ahaSpeed() float64 {
	var speeds []float64
	for i := range r.actors {
		if r.actors[i].elation() {
			speeds = append(speeds, r.actors[i].speed)
		}
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(speeds)))
	var ranked [4]float64
	copy(ranked[:], speeds)
	speed := ranked[0]*.2 + ranked[1]*.1 + ranked[2]*.05 + ranked[3]*.025 + 80
	if len(speeds) == 1 && r.fervor != nil && r.fervor.ahaBoost {
		speed += 25
	}
	return speed
}

func (r *run) refreshAha() {
	if r.aha < 0 {
		return
	}
	a := &r.actors[r.aha]
	speed := r.ahaSpeed()
	if a.next > r.now {
		a.next = r.now + (a.next-r.now)*(a.speed/speed)
	}
	a.speed = speed
}

func (r *run) naturalAha(key string) {
	a := &r.actors[r.aha]
	a.speed = r.ahaSpeed()
	r.emit(Action{Key: key, CharacterID: a.ID, DisplayName: "阿哈时刻", AV: r.now, ActionNo: a.turn, Speed: a.speed, AhaInstant: true, HasElationSkills: true, group: key})
	r.elationSkills(key)
	r.flushBladeTurn()
	r.interrupts(key, "after")
	r.godmodeExtra(key)
	r.sparxieExtra(key)
	r.evanesciaFUA(key)
	if r.fervor != nil {
		r.fervor.ahaBoost = false
	}
	a.turn++
	a.speed = r.ahaSpeed()
	a.next = r.now + 10000/a.speed
}

func (r *run) extraAha(source string, technique bool) {
	if r.overflow {
		return
	}
	key := source + "-extra-aha"
	speed := r.ahaSpeed()
	r.interrupts(key, "before")
	a := Action{Key: key, CharacterID: "@aha", DisplayName: "阿哈时刻", AV: r.now, Speed: speed, AhaInstant: true, HasElationSkills: true, ExtraAha: true, group: originalParent(source), predecessor: source}
	if technique {
		fixed := 20
		a.AhaFixedJokes, a.AhaDoesNotConsume = &fixed, true
	}
	r.emit(a)
	r.elationSkills(key)
	r.interrupts(key, "after")
	r.godmodeExtra(key)
	r.primeMeme(key)
	r.sparxieExtra(key)
}

func (r *run) elationSkills(parent string) {
	for _, i := range r.participants {
		r.emitElationSkill(i, parent, "", true)
	}
}

func (r *run) elationSkill(idx int, parent string) {
	r.emitElationSkill(idx, parent, "", false)
}

func (r *run) emitElationSkill(idx int, parent, suffix string, inMoment bool) {
	a := &r.actors[idx]
	row := Action{Key: parent + "-elation-" + a.ID + suffix, CharacterID: a.ID, AV: r.now, Skill: "ES", ElationSkill: true, ElationParent: parent, Locked: true, group: originalParent(parent)}
	if s := r.fervor; s != nil && s.owner == idx {
		row.EnhancedElation = s.elationSkills >= 2 || inMoment && s.amount >= 10
	}
	if strings.HasSuffix(parent, "-extra-aha") {
		row.predecessor = strings.TrimSuffix(parent, "-extra-aha")
	}
	r.emit(row)
	if a.Cone == 23064 && !a.elationConeActive {
		a.elationConeActive = true
		r.addSpeed(idx, .24+float64(max(1, a.Refinement)-1)*.04)
	}
}

func (r *run) godmodeExtra(source string) {
	for r.save.GodmodeExtra[source] && !r.overflow {
		idx := r.findCID("1506")
		if idx < 0 || r.actors[idx].godmodeTurns == 0 {
			return
		}
		a := &r.actors[idx]
		key := source + "-godmode-A"
		r.emit(Action{Key: key, CharacterID: a.ID, DisplayName: "银狼E2", AV: r.now, Skill: "A", Speed: a.speed, Locked: true, group: originalParent(source)})
		source = key
	}
}

func (r *run) sparxieExtra(source string) {
	idx := r.findCID("1501")
	if idx < 0 || r.actors[idx].Eidolon < 2 || r.overflow {
		return
	}
	a := &r.actors[idx]
	key := source + "-sparxie-extra"
	r.interrupts(key, "before")
	raw := r.save.Skills[key]
	assist, count, skip := r.assistProfile(idx, raw)
	r.emitAssists(assist, key, count, false, false)
	selfQ := strings.Contains(raw, "Q") && len(raw) > 1
	front := selfQ && strings.HasPrefix(raw, "Q")
	q := func() {
		r.emit(Action{Key: key + "-q", CharacterID: a.ID, AV: r.now, Skill: "Q", Speed: a.speed, group: key})
	}
	if front {
		q()
	}
	if selfQ {
		raw = strings.ReplaceAll(raw, "Q", "")
	}
	if !skip {
		r.emit(Action{Key: key, CharacterID: a.ID, AV: r.now, Skill: strings.ReplaceAll(raw, "F", ""), Speed: a.speed, SparxieExtra: true, AssistFollowUp: assist >= 0, group: originalParent(source), predecessor: source})
	}
	if selfQ && !front {
		q()
	}
	r.interrupts(key, "after")
	if r.save.GodmodeExtra[key+"-q"] && !r.save.GodmodeExtra[key] {
		if wolf := r.findCID("1506"); wolf >= 0 && r.actors[wolf].godmodeTurns > 0 {
			w := &r.actors[wolf]
			r.emit(Action{Key: key + "-godmode-A", CharacterID: w.ID, DisplayName: "银狼E2", AV: r.now, Skill: "A", Speed: w.speed, Locked: true, group: originalParent(source)})
		}
	} else {
		r.godmodeExtra(key)
	}
}

func (r *run) evanesciaFUA(source string) {
	if !r.save.EvanesciaFUA[source] {
		return
	}
	if idx := r.findCID("1505"); idx >= 0 {
		a := &r.actors[idx]
		key := source + "-fua"
		r.emit(Action{Key: key, CharacterID: a.ID, DisplayName: "绯英", AV: r.now, Skill: "Z", FUA: true, Locked: true, group: originalParent(source)})
		if a.Eidolon >= 1 {
			r.elationSkill(idx, key)
		}
	}
}

func (r *run) pearlUltimate(caster, target int, source string) {
	if caster == target || r.actors[target].Kind != "角色" {
		return
	}
	count := 0
	for i := range r.actors {
		if r.actors[i].elation() {
			count++
		}
	}
	percent := .3
	if count == 1 {
		percent = .1
	} else if count == 2 {
		percent = .15
	}
	a := &r.actors[target]
	r.advance(target, 10000*percent/a.speed)
	if count >= 4 {
		key := source + "-pearl-extra-" + a.ID
		skill := "A"
		if strings.ReplaceAll(r.save.Skills[key], "Q", "") == "E" {
			skill = "E"
		}
		r.emit(Action{Key: key, CharacterID: a.ID, AV: r.now, Skill: skill, Speed: a.speed, PearlExtra: true, group: originalParent(source), predecessor: source})
	}
	if r.actors[caster].Eidolon >= 2 {
		for i := range r.actors {
			if i != caster && i != target && r.actors[i].elation() {
				r.advance(i, 10000*percent/r.actors[i].speed)
			}
		}
	}
}

func (r *run) findCID(id string) int {
	for i := range r.actors {
		if r.actors[i].cid() == id {
			return i
		}
	}
	return -1
}

func originalParent(key string) string {
	for _, suffix := range []string{"-sparxie-extra", "-godmode-A", "-extra-aha", "-gilgamesh-combo-fua", "-tribbie-fua", "-archer-fua", "-ashveil-fua", "-kafka-fua", "-sp-blade-extra", "-fua"} {
		if strings.HasSuffix(key, suffix) {
			return originalParent(strings.TrimSuffix(key, suffix))
		}
	}
	if pos := strings.LastIndex(key, "-interrupt-"); pos >= 0 {
		if _, err := strconv.Atoi(key[pos+len("-interrupt-"):]); err == nil {
			return key[:pos]
		}
	}
	return strings.TrimSuffix(key, "-q")
}

type starState struct {
	owner, will, jokes, universe int
	envoy                        string
	claimed, healing, e6         bool
	moments                      map[string]starMoment
}

type starMoment struct {
	consumed int
	refund   bool
}

func (s *starState) gain(amount int) { s.will = min(10, max(0, s.will+amount)) }

func (r *run) startStarTurn(idx int) {
	if s := r.star; s != nil {
		if s.envoy == r.actors[idx].ID {
			s.gain(1)
		}
		if s.owner == idx {
			s.universe = max(0, s.universe-1)
		}
	}
}

func (r *run) starRecord(a *Action) {
	s := r.star
	if s == nil {
		return
	}
	owner := &r.actors[s.owner]
	own := a.CharacterID == owner.ID
	if v, ok := manualResource(a.Resources, "笑点"); ok {
		s.jokes = v
	}
	if s.jokes >= 40 && !s.claimed {
		s.gain(1)
		s.claimed = true
	}
	if a.Resources["治疗/护盾"] == "1" && !s.healing {
		s.gain(1)
		s.healing = true
	}
	if own {
		switch a.Skill {
		case "A", "E", "ES":
			s.gain(1)
			if a.Skill == "E" {
				if target, ok := r.target(s.owner, a.Key); ok && target != s.owner && r.actors[target].Kind == "角色" {
					s.envoy = r.actors[target].ID
				}
			}
		case "Q":
			a.StarUnavailable = s.will < 8
			s.gain(-8)
			s.universe, s.healing = 3, false
			advance := 2000.0
			if owner.Eidolon >= 6 && !s.e6 {
				s.e6 = true
				s.jokes += 100
				advance = 10000
			}
			if r.aha >= 0 {
				r.advance(r.aha, advance/r.actors[r.aha].speed)
			}
		}
	}
	if s.jokes >= 40 && !s.claimed {
		s.gain(1)
		s.claimed = true
	}
	if a.AhaInstant {
		consumed := s.jokes
		if a.AhaDoesNotConsume {
			consumed = 0
		} else {
			s.jokes = 0
		}
		a.AhaJokesUsed = &consumed
		if a.AhaFixedJokes != nil {
			a.AhaJokesUsed = a.AhaFixedJokes
		}
		s.moments[a.Key] = starMoment{consumed, s.universe > 0}
	}
	if own && a.ElationSkill {
		if moment := s.moments[a.ElationParent]; moment.refund {
			s.jokes += moment.consumed / 10
		}
		delete(s.moments, a.ElationParent)
		s.claimed = false
	}
	if v, ok := manualResource(a.Resources, "愿力"); ok {
		s.will = min(10, v)
	}
	will, jokes, universe := s.will, s.jokes, s.universe
	a.StarWill, a.StarJokes, a.StarUniverse, a.StarEnvoy = &will, &jokes, &universe, s.envoy
}

func manualResource(values map[string]string, key string) (int, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(values[key]), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > float64(1<<53-1) {
		return 0, false
	}
	return int(v), true
}
