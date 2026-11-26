// Package memory runs action-value and damage simulations for memory teams.
package memory

import (
	"context"
	"errors"
	"fmt"
	"math"

	"hsractionsequence/internal/combat"
	"hsractionsequence/internal/gamedata"
	"hsractionsequence/internal/timeline"
)

const TeamName = "memory"
const turnDistance = 10000.0

var ErrUncertainDamage = errors.New("damage is not deterministic")

type Config struct {
	Limit         *float64 `json:"limit,omitempty"`
	EnemyCount    int      `json:"enemyCount,omitempty"`
	AttackerLevel int      `json:"attackerLevel,omitempty"`
	EnemyLevel    int      `json:"enemyLevel,omitempty"`
	AllowExpected bool     `json:"allowExpectedDamage,omitempty"`
	Members       []Member `json:"members"`
}

type Member struct {
	CID               string               `json:"cid"`
	Eidolon           int                  `json:"eidolon"`
	Speed             float64              `json:"speed"`
	MemospriteOnField bool                 `json:"memospriteOnField,omitempty"`
	Panel             Panel                `json:"panel"`
	Build             *Build               `json:"build,omitempty"`
	Trailblazer       *TrailblazerStrategy `json:"trailblazer,omitempty"`
	Evernight         *EvernightStrategy   `json:"evernight,omitempty"`
	Cyrene            *CyreneStrategy      `json:"cyrene,omitempty"`
	Hyacine           *HyacineStrategy     `json:"hyacine,omitempty"`
	Castorice         *CastoriceStrategy   `json:"castorice,omitempty"`
	Robin             *RobinStrategy       `json:"robin,omitempty"`
	Lightcone         Lightcone            `json:"lightcone,omitempty"`
	imported          *importedCombat
}

type Lightcone struct {
	ID          int `json:"id"`
	Superimpose int `json:"superimpose"`
}

type Panel struct {
	ATK          float64 `json:"atk"`
	HP           float64 `json:"hp"`
	DEF          float64 `json:"def"`
	MemospriteHP float64 `json:"memospriteHp,omitempty"`
	CritRate     float64 `json:"critRate"`
	CritDamage   float64 `json:"critDamage"`
	DamageBonus  float64 `json:"damageBonus"`
	EnergyRegen  float64 `json:"energyRegen"`
	Speed        float64 `json:"speed,omitempty"`
	BaseHP       float64 `json:"baseHp,omitempty"`
	HealingBonus float64 `json:"healingBonus,omitempty"`
}

type Actor struct {
	CID  string `json:"cid"`
	Kind string `json:"kind"`
}

func character(id string) Actor  { return Actor{CID: id, Kind: "character"} }
func memosprite(id string) Actor { return Actor{CID: id, Kind: "memosprite"} }

type Row struct {
	AV     float64 `json:"av"`
	Actor  Actor   `json:"actor"`
	Action string  `json:"action"`
	Damage float64 `json:"damage"`
	Share  float64 `json:"share"`
}

type Event struct {
	AV     float64 `json:"av"`
	Kind   string  `json:"kind"`
	Detail string  `json:"detail"`
}

type Result struct {
	Team    string             `json:"team"`
	Version string             `json:"version"`
	Total   float64            `json:"total"`
	ByActor map[string]float64 `json:"byActor"`
	BySkill map[string]float64 `json:"bySkill"`
	Rows    []Row              `json:"rows"`
	Events  []Event            `json:"events"`
	Actions int                `json:"actions"`
	Turns   map[string]int     `json:"turns"`
}

type turn struct {
	actor Actor
	av    float64
	extra bool
}

type combatant struct {
	member Member
	kit    adapter
}

type adapter struct {
	begin              func(*battle)
	prepare            func(*battle)
	act                func(*battle)
	actSprite          func(*battle)
	initial            float64
	speed              func() float64
	spriteSpeed        float64
	dynamicSpriteSpeed func() float64
	spriteOnField      func() bool
	energyGain         func(*battle, float64)
	restoreEnergy      func(float64) float64
	turnStart          func(Actor)
	turnEnd            func(Actor)
	allyAct            func(*battle, Actor)
	skillUsed          func(*battle, Actor)
	critDamage         func(*battle) float64
	critRate           func(Actor) float64
	selfFactors        func(Actor, *combat.Factors)
	teamFactors        func(*battle, *combat.Factors)
	baseScaling        func(string, float64) float64
	forceUltimate      func(*battle)
	onDamage           func(*battle, Row, bool)
	onHeal             func(*battle, map[string]float64)
}

type battle struct {
	config Config
	data   *gamedata.DamageMetadata
	result Result
	actors []combatant
	index  map[string]int
	queue  []turn
	hp     map[string]float64
	now    float64
	err    error
	trace  bool
}

func Run(ctx context.Context, data *gamedata.DamageMetadata, config Config) (Result, error) {
	return run(ctx, data, config, true)
}

func run(ctx context.Context, data *gamedata.DamageMetadata, config Config, trace bool) (Result, error) {
	limit := 300.0
	if config.Limit != nil {
		limit = *config.Limit
	}
	if !finite(limit) || limit < 0 || limit > 1000 || config.EnemyCount < 0 || config.EnemyCount > 5 || len(config.Members) < 1 || len(config.Members) > 4 {
		return Result{}, fmt.Errorf("memory requires 1–4 members, 0–1000 AV and 1–5 targets")
	}
	config.EnemyCount = max(1, config.EnemyCount)
	if config.AttackerLevel == 0 {
		config.AttackerLevel = 80
	}
	if config.EnemyLevel == 0 {
		config.EnemyLevel = 95
	}
	if config.AttackerLevel < 1 || config.EnemyLevel < 1 {
		return Result{}, fmt.Errorf("levels must be positive")
	}
	b := battle{config: config, data: data, trace: trace, index: make(map[string]int, len(config.Members)),
		hp: make(map[string]float64, len(config.Members)), result: Result{Team: TeamName, Version: data.Version}}
	if trace {
		b.result.ByActor = make(map[string]float64)
		b.result.BySkill = make(map[string]float64)
		b.result.Turns = make(map[string]int)
		b.result.Rows = make([]Row, 0, 64)
		b.result.Events = make([]Event, 0, 32)
	}
	for _, member := range config.Members {
		if (member.CID == "8007" && hasMember(config.Members, "8008")) || (member.CID == "8008" && hasMember(config.Members, "8007")) {
			return Result{}, fmt.Errorf("memory Trailblazer variants occupy one team slot")
		}
		if _, exists := b.index[member.CID]; exists {
			return Result{}, fmt.Errorf("duplicate memory member %s", member.CID)
		}
		if err := member.validate(); err != nil {
			return Result{}, err
		}
		b.index[member.CID] = len(b.actors)
		b.hp[member.CID] = member.Panel.HP
		b.actors = append(b.actors, combatant{member: member})
	}
	for i := range b.actors {
		member := b.actors[i].member
		var kit adapter
		var err error
		switch member.CID {
		case "8007", "8008":
			kit, err = newTrailblazer(data, member, config.Members)
		case evernightID:
			kit, err = newEvernight(data, member, config)
		case cyreneID:
			kit, err = newCyrene(data, member, config.Members)
		case hyacineID:
			kit, err = newHyacine(data, member, limit)
		case castoriceID:
			kit, err = newCastorice(data, member)
		case robinID:
			kit, err = newRobin(data, member)
		default:
			return Result{}, fmt.Errorf("memory role %s has not been migrated", member.CID)
		}
		if err != nil {
			return Result{}, err
		}
		b.actors[i].kit = kit
		if kit.prepare != nil {
			kit.prepare(&b)
		}
	}
	for i := range b.actors {
		a := b.actors[i]
		b.schedule(character(a.member.CID), turnDistance/a.speed()*(1-a.kit.initial), false)
		b.ensureSprite(i)
	}
	for i := range b.actors {
		if begin := b.actors[i].kit.begin; begin != nil {
			begin(&b)
		}
	}
	for len(b.queue) != 0 && b.err == nil {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		next := b.take()
		if next.av > limit {
			break
		}
		if b.result.Actions >= 2000 {
			return Result{}, fmt.Errorf("memory simulation exceeded 2000 actions")
		}
		b.now = next.av
		b.runTurn(next)
	}
	if b.err != nil {
		return Result{}, b.err
	}
	if b.result.Total > 0 {
		for i := range b.result.Rows {
			b.result.Rows[i].Share = b.result.Rows[i].Damage / b.result.Total
		}
	}
	return b.result, nil
}

func hasMember(members []Member, cid string) bool {
	for _, member := range members {
		if member.CID == cid {
			return true
		}
	}
	return false
}

func (m Member) validate() error {
	p := m.Panel
	if !(m.Speed > 0) || !finite(m.Speed) || !(p.ATK > 0) || !(p.HP > 0) || !(p.DEF > 0) || !(p.EnergyRegen > 0) || m.Eidolon < 0 || m.Eidolon > 6 || p.CritDamage < 0 {
		return fmt.Errorf("invalid memory panel for %s", m.CID)
	}
	for _, value := range []float64{p.ATK, p.HP, p.DEF, p.MemospriteHP, p.CritRate, p.CritDamage, p.DamageBonus, p.EnergyRegen, p.Speed, p.BaseHP, p.HealingBonus} {
		if !finite(value) {
			return fmt.Errorf("non-finite value in memory panel for %s", m.CID)
		}
	}
	return nil
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

func (a combatant) speed() float64 {
	if a.kit.speed != nil {
		return a.kit.speed()
	}
	return a.member.Speed
}

func (a combatant) spriteSpeed() float64 {
	if a.kit.dynamicSpriteSpeed != nil {
		return a.kit.dynamicSpriteSpeed()
	}
	return a.kit.spriteSpeed
}

func (b *battle) schedule(actor Actor, av float64, extra bool) {
	b.queue = append(b.queue, turn{actor: actor, av: av, extra: extra})
}

func (b *battle) take() turn {
	index := 0
	for i := 1; i < len(b.queue); i++ {
		if timeline.Before(b.queue[i].av, b.queue[index].av, 0) < 0 {
			index = i
		}
	}
	next := b.queue[index]
	copy(b.queue[index:], b.queue[index+1:])
	b.queue = b.queue[:len(b.queue)-1]
	return next
}

func (b *battle) turnIndex(actor Actor, allowExtra bool) int {
	index := -1
	for i, slot := range b.queue {
		if slot.actor == actor && (allowExtra || !slot.extra) && (index < 0 || slot.av < b.queue[index].av) {
			index = i
		}
	}
	return index
}

func (b *battle) ensureSprite(index int) {
	a := b.actors[index]
	sprite := memosprite(a.member.CID)
	if a.kit.actSprite != nil && a.kit.spriteOnField() && b.turnIndex(sprite, true) < 0 {
		b.schedule(sprite, b.now+turnDistance/a.spriteSpeed(), false)
	}
}

func (b *battle) runTurn(next turn) {
	i := b.index[next.actor.CID]
	a := b.actors[i]
	if !next.extra {
		for _, ally := range b.actors {
			if ally.kit.turnStart != nil {
				ally.kit.turnStart(next.actor)
			}
		}
	}
	if next.actor.Kind == "memosprite" {
		if a.kit.actSprite == nil || !a.kit.spriteOnField() {
			return
		}
		a.kit.actSprite(b)
	} else {
		a.kit.act(b)
		b.notifySkill(next.actor)
	}
	b.result.Actions++
	if b.trace {
		b.result.Turns[next.actor.CID+":"+next.actor.Kind]++
	}
	for _, ally := range b.actors {
		if ally.kit.allyAct != nil {
			ally.kit.allyAct(b, next.actor)
		}
	}
	if !next.extra {
		for _, ally := range b.actors {
			if ally.kit.turnEnd != nil {
				ally.kit.turnEnd(next.actor)
			}
		}
	}
	if b.turnIndex(next.actor, false) < 0 {
		if next.actor.Kind == "character" {
			b.schedule(next.actor, b.now+turnDistance/b.actors[i].speed(), false)
		} else if a.kit.spriteOnField() {
			b.schedule(next.actor, b.now+turnDistance/a.spriteSpeed(), false)
		}
	}
	for j := range b.actors {
		b.ensureSprite(j)
	}
}

func (b *battle) notifySkill(actor Actor) {
	for _, ally := range b.actors {
		if ally.kit.skillUsed != nil {
			ally.kit.skillUsed(b, actor)
		}
	}
}

func (b *battle) advance(actor Actor, ratio float64) {
	i, exists := b.index[actor.CID]
	if !exists || ratio <= 0 {
		return
	}
	a := b.actors[i]
	speed := a.speed()
	if actor.Kind == "memosprite" {
		b.ensureSprite(i)
		speed = a.spriteSpeed()
	}
	if index := b.turnIndex(actor, false); index >= 0 && speed > 0 {
		b.queue[index].av = max(b.now, b.queue[index].av-turnDistance*min(1, ratio)/speed)
	}
}

func (b *battle) energyGained(amount float64) {
	if amount <= 0 {
		return
	}
	for _, ally := range b.actors {
		if ally.kit.energyGain != nil {
			ally.kit.energyGain(b, amount)
		}
	}
}

func (b *battle) grantEnergy(cid string, amount float64) {
	i, ok := b.index[cid]
	if !ok || amount <= 0 {
		return
	}
	if restoreEnergy := b.actors[i].kit.restoreEnergy; restoreEnergy != nil {
		b.energyGained(restoreEnergy(amount))
	}
}

func (b *battle) event(kind, detail string) {
	if b.trace {
		b.result.Events = append(b.result.Events, Event{AV: b.now, Kind: kind, Detail: detail})
	}
}

func (b *battle) advanceAllies(ratio float64) {
	for i := range b.queue {
		if entry := &b.queue[i]; entry.actor.Kind == "character" {
			entry.av = b.now + (entry.av-b.now)*(1-min(1, max(0, ratio)))
		}
	}
}

func (b *battle) activateAlliesUltimates(caster string) {
	for _, ally := range b.actors {
		if ally.member.CID != caster && ally.kit.forceUltimate != nil {
			ally.kit.forceUltimate(b)
		}
	}
}

func (b *battle) heal(target string, amount float64) float64 {
	healed := make(map[string]float64, len(b.actors))
	total := 0.0
	for _, actor := range b.actors {
		cid := actor.member.CID
		if target != "" && cid != target {
			continue
		}
		before := b.hp[cid]
		b.hp[cid] = min(actor.member.Panel.HP, before+amount)
		healed[cid] = b.hp[cid] - before
		total += healed[cid]
	}
	if total > 0 {
		for _, ally := range b.actors {
			if ally.kit.onHeal != nil {
				ally.kit.onHeal(b, healed)
			}
		}
	}
	return total
}

type hit struct {
	actor      Actor
	label      string
	multiplier float64
	hits       int
	aoe        bool
	fixedCrit  bool
}

func (b *battle) deal(hits ...hit) {
	b.dealScaled("atk", hits...)
}

func (b *battle) dealScaled(scaling string, hits ...hit) {
	b.dealModified(scaling, 0, false, hits...)
}

func (b *battle) dealModified(scaling string, damageBonus float64, noCrit bool, hits ...hit) {
	for _, h := range hits {
		if b.err != nil {
			return
		}
		owner := b.actors[b.index[h.actor.CID]]
		panel := owner.member.Panel
		factors := combat.DefaultFactors()
		factors.AttackerLevel, factors.EnemyLevel = b.config.AttackerLevel, b.config.EnemyLevel
		factors.DamageBonus, factors.CritRate, factors.CritDamage = panel.DamageBonus+damageBonus, panel.CritRate, panel.CritDamage
		if h.fixedCrit {
			factors.CritRate = 1
		}
		if owner.kit.selfFactors != nil {
			owner.kit.selfFactors(h.actor, &factors)
		}
		for _, a := range b.actors {
			if a.kit.teamFactors != nil {
				a.kit.teamFactors(b, &factors)
			}
			if a.kit.critRate != nil {
				factors.CritRate += a.kit.critRate(h.actor)
			}
			if a.kit.critDamage != nil {
				factors.CritDamage += a.kit.critDamage(b)
			}
		}
		if noCrit {
			factors.CritRate = 0
		}
		if !noCrit && !b.config.AllowExpected && factors.CritRate < 1-1e-9 && factors.CritDamage > 0 {
			b.err = fmt.Errorf("%w: %s %s reaches %.4f%% effective crit", ErrUncertainDamage, h.actor.CID, h.label, factors.CritRate*100)
			return
		}
		targets := 1
		if h.aoe {
			targets = b.config.EnemyCount
		}
		base := panel.ATK
		switch scaling {
		case "hp":
			base = panel.HP
		case "memospriteHp":
			base = panel.MemospriteHP
		}
		if owner.kit.baseScaling != nil {
			base = owner.kit.baseScaling(scaling, base)
		}
		if base <= 0 {
			b.err = fmt.Errorf("%s %s requires positive %s", h.actor.CID, h.label, scaling)
			return
		}
		damage := h.multiplier * base * float64(h.hits) * factors.ExpectedMultiplier() * float64(targets)
		b.record(h.actor, h.label, damage, false)
	}
}

func (b *battle) record(actor Actor, label string, amount float64, trueDamage bool) {
	if !finite(amount) || amount < 0 {
		b.err = fmt.Errorf("invalid memory damage from %s %s", actor.CID, label)
		return
	}
	if amount == 0 {
		return
	}
	b.result.Total += amount
	row := Row{AV: b.now, Actor: actor, Action: label, Damage: amount}
	if b.trace {
		b.result.ByActor[actor.CID] += amount
		b.result.BySkill[label] += amount
		b.result.Rows = append(b.result.Rows, row)
	}
	for _, a := range b.actors {
		if a.kit.onDamage != nil {
			a.kit.onDamage(b, row, trueDamage)
		}
	}
}
