// Package collab simulates combat for the Ellen and Astra core.
package collab

import (
	"bytes"
	_ "embed"
	"fmt"
	"maps"
	"math"
	"sync"

	"hsractionsequence/internal/axissearch"
	"hsractionsequence/internal/gamedata"
)

//go:embed metadata_4.7.53.json
var collabMetadata []byte

var readCollabMetadata = sync.OnceValues(func() (*gamedata.DamageMetadata, error) {
	return gamedata.ReadDamageMetadata(bytes.NewReader(collabMetadata))
})

// Metadata overlays the collaboration version for use by the Go simulator and importer.
func Metadata(data *gamedata.DamageMetadata) (*gamedata.DamageMetadata, error) {
	updated, err := readCollabMetadata()
	if err != nil {
		return nil, err
	}
	merged := *data
	merged.Characters = maps.Clone(data.Characters)
	for key, value := range updated.Characters {
		merged.Characters[key] = value
	}
	merged.Lightcones = maps.Clone(data.Lightcones)
	for key, value := range updated.Lightcones {
		merged.Lightcones[key] = value
	}
	merged.Version = updated.Version
	return &merged, nil
}

const ellen = "1514"
const astra = "1515"

type Panel struct {
	Rank        int            `json:"rank,omitempty"`
	Attack      float64        `json:"atk"`
	CritRate    float64        `json:"critRate"`
	CritDamage  float64        `json:"critDamage"`
	DamageBonus float64        `json:"damageBonus"`
	BaseAttack  *float64       `json:"baseAttack,omitempty"`
	Sets        map[string]int `json:"sets,omitempty"`
	Cone        int            `json:"cone,omitempty"`
	Superimpose int            `json:"superimpose,omitempty"`
}

type Config struct {
	Ellen              Panel `json:"ellen"`
	Astra              Panel `json:"astra"`
	EnemyCount         int   `json:"enemyCount"`
	InitialBiteForce   *int  `json:"initialBiteForce,omitempty"`
	InitialSyncopation int   `json:"initialSyncopation,omitempty"`
	Bitemark           bool  `json:"bitemark,omitempty"` // Accepted from legacy requests. Ellen marks the primary dummy automatically.
}

type Action struct {
	Kind      string   `json:"kind"`
	ExtraTurn bool     `json:"extraTurn,omitempty"`
	AV        *float64 `json:"av,omitempty"`
}

type Row struct {
	AV            float64  `json:"av"`
	Actor         string   `json:"actor"`
	Skill         string   `json:"skill"`
	Expected      float64  `json:"expected"`
	Cumulative    float64  `json:"cumulative"`
	BiteForce     int      `json:"biteForce"`
	Heat          int      `json:"heat"`
	Syncopation   int      `json:"syncopation"`
	EllenEnergy   float64  `json:"ellenEnergy"`
	AstraEnergy   float64  `json:"astraEnergy"`
	HuohuoEnergy  *float64 `json:"huohuoEnergy,omitempty"`
	BlessingTurns *int     `json:"blessingTurns,omitempty"`
	MemoryEnergy  *float64 `json:"memoryEnergy,omitempty"`
	MemCharge     *float64 `json:"memCharge,omitempty"`
}

type Result struct {
	DamageMode   string             `json:"damageMode,omitempty"`
	Distribution *axissearch.Report `json:"distribution,omitempty"`
	Total        float64            `json:"total"`
	Rows         []Row              `json:"rows,omitempty"`
	Actions      []ScheduledAction  `json:"actions,omitempty"`
	variance     damageVariance
}

type Engine struct {
	metadata             *gamedata.DamageMetadata
	kit                  *liveKit
	initial              state
	ellenCost, astraCost float64
	sharkSpeed           float64
}

type state struct {
	bite, sync               int
	ellenEnergy, astraEnergy float64
}

func New(data *gamedata.DamageMetadata, cfg Config) (*Engine, error) {
	var err error
	data, err = Metadata(data)
	if err != nil {
		return nil, err
	}
	if cfg.EnemyCount == 0 {
		cfg.EnemyCount = 1
	}
	bite := 3
	if cfg.InitialBiteForce != nil {
		bite = *cfg.InitialBiteForce
	}
	if cfg.EnemyCount < 1 || cfg.EnemyCount > 5 || bite < 0 || bite > 6 || cfg.InitialSyncopation < 0 || cfg.InitialSyncopation > 10 {
		return nil, fmt.Errorf("invalid enemy count or starting resources")
	}
	for _, panel := range []Panel{cfg.Ellen, cfg.Astra} {
		if panel.Rank < 0 || panel.Rank > 6 {
			return nil, fmt.Errorf("Ellen and Astra support ranks 0 through 6")
		}
		for _, number := range []float64{panel.Attack, panel.CritRate, panel.CritDamage, panel.DamageBonus} {
			if math.IsNaN(number) || math.IsInf(number, 0) {
				return nil, fmt.Errorf("panel contains a non-finite value")
			}
		}
		if panel.Attack <= 0 || panel.CritDamage < 0 {
			return nil, fmt.Errorf("panels require positive attack and non-negative crit damage")
		}
	}
	engine := &Engine{
		metadata:  data,
		initial:   state{bite: bite, sync: cfg.InitialSyncopation},
		ellenCost: float64(data.Characters[ellen].UltimateCost),
		astraCost: float64(data.Characters[astra].UltimateCost),
	}
	if engine.ellenCost <= 0 || engine.astraCost <= 0 {
		return nil, fmt.Errorf("missing Ellen or Astra energy cap")
	}
	kit, err := loadLiveKit(data, cfg)
	if err != nil {
		return nil, err
	}
	engine.kit = kit
	engine.sharkSpeed = kit.skills[shark].params[0]
	if cfg.Astra.Rank >= 6 {
		engine.initial.sync = max(engine.initial.sync, int(kit.ranks[1][6][3]))
	}
	return engine, nil
}

// Replay simulates a prescribed rotation. Capture rows only when presenting the
// result. Both modes advance the same resources and accumulate the same damage.
func (e *Engine) Replay(actions []Action, trace bool) (Result, error) {
	b := liveBattle{battle: newBattle(e, trace, len(actions)), lastValkyrie: -1, syncUntil: int(e.kit.skills[astraTalent].params[1])}
	var err error
	for i, panel := range e.kit.panel {
		b.equipment[i], err = loadEquipment(e.metadata, panel, i)
		if err != nil {
			return Result{}, err
		}
	}
	if len(b.equipment[0].ellenCone) > 0 {
		b.drinkUntil = 3
	}
	for i, action := range actions {
		if action.AV != nil {
			if math.IsNaN(*action.AV) || math.IsInf(*action.AV, 0) || *action.AV < b.av {
				return Result{}, fmt.Errorf("action %d: AV must be finite and nondecreasing", i+1)
			}
			b.av = *action.AV
		}
		switch action.Kind {
		case "ellenBasic", "ellenSkill", "ellenEnhanced":
			if action.ExtraTurn && b.extraEllen {
				b.beginEllenExtra()
			}
			b.startEllenTurn(action.ExtraTurn)
			if action.Kind == "ellenEnhanced" && b.state.bite < 3 {
				return Result{}, fmt.Errorf("action %d: enhanced basic requires at least 3 bite force", i+1)
			}
			b.perform(action.Kind)
			b.overflowTriggers = 0
		case "astraBasic", "astraSkill":
			b.startAstraTurn(action.ExtraTurn)
			b.perform(action.Kind)
		case "ellenUltimate", "sharkboo", "astraUltimate", "ellenTechnique":
			b.perform(action.Kind)
		case "astraEncore":
			b.song(astraEncore, "高歌，倾落华彩")
		case "astraDuet":
			b.song(astraDuet, "共舞，跃动轻音")
		default:
			return Result{}, fmt.Errorf("action %d: unknown action %q", i+1, action.Kind)
		}
	}
	return b.result, nil
}

type battle struct {
	engine                 *Engine
	state                  state
	trace                  bool
	av                     float64
	result                 Result
	ellenRegen, astraRegen float64
}

func (b *battle) gainEnergy(ellen, astra float64) {
	b.state.ellenEnergy = min(b.engine.ellenCost, b.state.ellenEnergy+ellen*(1+b.ellenRegen))
	b.state.astraEnergy = min(b.engine.astraCost, b.state.astraEnergy+astra*(1+b.astraRegen))
}

func newBattle(e *Engine, trace bool, capacity int) battle {
	b := battle{engine: e, state: e.initial, trace: trace}
	if trace {
		b.result.Rows = make([]Row, 0, capacity)
	}
	return b
}

func (b *battle) record(actor, skill string, damage float64) {
	b.result.Total += damage
	if b.trace {
		s := b.state
		b.result.Rows = append(b.result.Rows, Row{AV: b.av, Actor: actor, Skill: skill, Expected: damage,
			Cumulative: b.result.Total, BiteForce: s.bite, Syncopation: s.sync,
			EllenEnergy: s.ellenEnergy, AstraEnergy: s.astraEnergy})
	}
}
