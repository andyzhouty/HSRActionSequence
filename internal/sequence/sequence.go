// Package sequence reads manual action-axis saves and schedules their events.
// It is independent of any team's training-dummy damage model.
package sequence

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"hsractionsequence/internal/timeline"
)

type number float64

func (n *number) UnmarshalJSON(raw []byte) error {
	s := string(raw)
	if len(raw) > 0 && raw[0] == '"' {
		if err := json.Unmarshal(raw, &s); err != nil {
			return err
		}
	}
	if strings.TrimSpace(s) == "" || s == "null" {
		*n = number(math.NaN())
		return nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("invalid number %q", s)
	}
	*n = number(v)
	return nil
}

type Character struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Speed      number `json:"speed"`
	BaseSpeed  number `json:"baseSpeed"`
	Vonwacq    bool   `json:"hasVonwacq"`
	Wind       bool   `json:"hasWindSet"`
	Dance      bool   `json:"hasDance"`
	Messenger  bool   `json:"hasMessengerSet"`
	Technique  bool   `json:"techniqueOn"`
	Eidolon    int    `json:"eidolon"`
	Refinement int    `json:"superimpose"`
	Cone       int    `json:"lc_id"`
}

func (c *Character) UnmarshalJSON(raw []byte) error {
	type characterJSON Character
	value := characterJSON{Kind: "角色", Technique: true, Refinement: 1}
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	*c = Character(value)
	return nil
}

type Interrupt struct {
	Actor  string `json:"casterId"`
	Timing string `json:"timing"`
}
type SpeedChange struct {
	Value number `json:"value"`
	Mode  string `json:"mode"`
}
type Save struct {
	SchemaVersion       int                          `json:"schemaVersion"`
	Characters          []Character                  `json:"characters"`
	LimitPreset         string                       `json:"limitPreset"`
	CustomLimit         number                       `json:"customLimit"`
	DisplayedLimit      number                       `json:"displayedLimit"`
	Overrides           map[string]number            `json:"overrides"`
	UltOverrides        map[string]bool              `json:"ultOverrides"`
	Skills              map[string]string            `json:"skillOverrides"`
	Interrupts          map[string][]Interrupt       `json:"ultInterrupts"`
	DomainEnd           map[string]bool              `json:"domainEndOverrides"`
	SpeedAdjustments    map[string]SpeedChange       `json:"speedAdjustments"`
	SkillTargets        map[string]string            `json:"skillTargets"`
	DefaultSkillTargets map[string]string            `json:"defaultSkillTargets"`
	MeritTarget         string                       `json:"meritTarget"`
	SameAVOrder         map[string]float64           `json:"sameAVOrder"`
	ResourceValues      map[string]map[string]string `json:"resourceValues"`
	HyacineE2           *bool                        `json:"hyacineE2Active"`
	DancePartner        string                       `json:"dancePartner"`
	AttackDisabled      map[string]bool              `json:"attackDisabled"`
	GodmodeExtra        map[string]bool              `json:"godmodeExtraActions"`
	EvanesciaFUA        map[string]bool              `json:"evanesciaFuaToggles"`
	MemeSelections      map[string]string            `json:"memeSelections"`
	MemeKills           map[string]bool              `json:"memeKillToggles"`
	IcaKills            map[string]bool              `json:"icaKillToggles"`
	FireflyBreaks       map[string]bool              `json:"fireflyBreakCounters"`
	PolluxKills         map[string]bool              `json:"castoriceKillToggles"`
	EveyDestruct        map[string]bool              `json:"evernightSelfDestructToggles"`
	OdeSelections       map[string]odeSelection      `json:"odeSelections"`
	SaberAdvance        map[string]bool              `json:"saberAdvanceToggles"`
	AshveilFUA          map[string]bool              `json:"ashveilFuaToggles"`
	KafkaFUA            map[string]bool              `json:"kafkaFuaToggles"`
	MydeiVendetta       map[string]bool              `json:"mydeiVendettaToggles"`
	MydeiGodslayer      map[string]bool              `json:"mydeiGodslayerToggles"`
	BladeExtraTurns     map[string]bool              `json:"spBladeExtraTurnToggles"`
	RobinFever          map[string]bool              `json:"spRobinFeverToggles"`
	KillToggles         map[string]bool              `json:"killToggles"`
	BondmateTarget      string                       `json:"bondmateTarget"`
}

func (s Save) BattleLimit() float64 {
	switch s.LimitPreset {
	case "300":
		return 300
	case "500":
		return 500
	case "自定义":
		if s.CustomLimit > 0 {
			return float64(s.CustomLimit)
		}
	}
	return 150
}

type basic struct {
	CID       string   `json:"cid"`
	Names     []string `json:"names"`
	Path      string   `json:"path"`
	BaseSpeed float64  `json:"baseSpeed"`
}
type mechanics struct {
	Effects     map[string]string          `json:"effects"`
	Passives    []string                   `json:"passives"`
	Semantics   []string                   `json:"semantics"`
	Participant int                        `json:"participantId"`
	Rules       map[string]json.RawMessage `json:"effectRules"`
}
type domainRule struct {
	Normal        float64  `json:"normalEquivalentSpeedCoefficient"`
	E1            float64  `json:"eidolon1EquivalentSpeedCoefficient"`
	Slots         int      `json:"extraActionCount"`
	EndSpeed      float64  `json:"endSpeedBonusBaseSpeedRatio"`
	Allowed       []string `json:"allowedSkills"`
	EnemyTriggers []string `json:"enemyTriggerSkills"`
	Final         string   `json:"finalSkill"`
}
type characterRule struct {
	basic
	mechanics
	domain     domainRule
	meme       memeRule
	combustion combustionRule
	pet        petRule
	cyrene     cyreneRule
	garment    garmentRule
	songbirds  songbirdsRule
}
type Catalog map[string]*characterRule

func (c Catalog) CharacterID(name string) string {
	if rule := c[normalize(name)]; rule != nil {
		return rule.basic.CID
	}
	return ""
}

// LookupCharacter accepts a catalog ID or an unambiguous name or alias.
func (c Catalog) LookupCharacter(query string) (id, name, path string, baseSpeed float64, ok bool) {
	normalized := normalize(query)
	var match *characterRule
	seen := make(map[*characterRule]bool)
	for _, rule := range c {
		if seen[rule] {
			continue
		}
		seen[rule] = true
		if rule.basic.CID != query && !slices.ContainsFunc(rule.basic.Names, func(alias string) bool { return normalize(alias) == normalized }) {
			continue
		}
		if match != nil {
			return "", "", "", 0, false
		}
		match = rule
	}
	if match == nil {
		return "", "", "", 0, false
	}
	return match.basic.CID, match.basic.Names[0], match.basic.Path, match.basic.BaseSpeed, true
}

func ReadCatalog(basics, effects io.Reader) (Catalog, error) {
	var b struct {
		Characters []basic `json:"characters"`
	}
	var e struct {
		Defaults   map[string]json.RawMessage `json:"_defaults"`
		Characters []struct {
			CID string `json:"cid"`
			mechanics
		} `json:"characters"`
	}
	if err := json.NewDecoder(basics).Decode(&b); err != nil {
		return nil, err
	}
	if err := json.NewDecoder(effects).Decode(&e); err != nil {
		return nil, err
	}
	byCID := make(map[string]mechanics, len(e.Characters))
	for _, m := range e.Characters {
		byCID[m.CID] = m.mechanics
	}
	c := make(Catalog, len(b.Characters))
	for _, a := range b.Characters {
		rule := &characterRule{basic: a, mechanics: byCID[a.CID]}
		if raw := rule.Rules["counterW"]; len(raw) > 0 {
			var spec struct {
				Domain domainRule `json:"domain"`
			}
			if err := json.Unmarshal(raw, &spec); err != nil {
				return nil, err
			}
			rule.domain = spec.Domain
		}
		if raw := rule.Rules["memeAdvance"]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &rule.meme); err != nil {
				return nil, err
			}
		}
		if raw := rule.Rules["fireflyCombustion"]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &rule.combustion); err != nil {
				return nil, err
			}
		}
		for _, typ := range []string{"summonPollux", "summonEvey"} {
			if rule.Effects["E"] != typ && rule.Effects["Q"] != typ {
				continue
			}
			if raw := e.Defaults[typ]; len(raw) > 0 {
				if err := json.Unmarshal(raw, &rule.pet); err != nil {
					return nil, err
				}
			}
			if raw := rule.Rules[typ]; len(raw) > 0 {
				if err := json.Unmarshal(raw, &rule.pet); err != nil {
					return nil, err
				}
			}
		}
		if raw := rule.Rules["cyreneUltimate"]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &rule.cyrene); err != nil {
				return nil, err
			}
		}
		if rule.Effects["E"] == "summonGarmentmaker" {
			for _, raw := range []json.RawMessage{e.Defaults["summonGarmentmaker"], rule.Rules["summonGarmentmaker"]} {
				if len(raw) > 0 {
					if err := json.Unmarshal(raw, &rule.garment); err != nil {
						return nil, err
					}
				}
			}
		}
		if rule.Effects["E"] == "summonSummerSongbirds" {
			rule.songbirds = songbirdsRule{Name: "晴空乐手", Skill: "A", Ratio: 1.8}
			if raw := rule.Rules["summonSummerSongbirds"]; len(raw) > 0 {
				if err := json.Unmarshal(raw, &rule.songbirds); err != nil {
					return nil, err
				}
			}
		}
		for _, name := range a.Names {
			if _, ok := c[normalize(name)]; !ok {
				c[normalize(name)] = rule
			}
		}
	}
	return c, nil
}

func normalize(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "")) }

type Action struct {
	Key               string            `json:"key"`
	CharacterID       string            `json:"characterId"`
	DisplayName       string            `json:"displayName,omitempty"`
	ActionNo          int               `json:"actionNo"`
	AV                float64           `json:"actionValue"`
	Speed             float64           `json:"speed"`
	Skill             string            `json:"skill"`
	Timing            string            `json:"interruptTiming,omitempty"`
	Domain            bool              `json:"isDomainAction,omitempty"`
	Final             bool              `json:"isDomainFinalAction,omitempty"`
	Resources         map[string]string `json:"resources,omitempty"`
	AhaInstant        bool              `json:"isAhaInstant,omitempty"`
	HasElationSkills  bool              `json:"hasElationSkills,omitempty"`
	ExtraAha          bool              `json:"isExtraAha,omitempty"`
	EnhancedElation   bool              `json:"isEnhancedElationSkill,omitempty"`
	Fervor            *float64          `json:"spAventurineFervor,omitempty"`
	BladeStacks       *int              `json:"spBladeStacks,omitempty"`
	BladeFury         *bool             `json:"spBladeInfiniteFury,omitempty"`
	BladeActivation   bool              `json:"isSpBladeFuryActivation,omitempty"`
	BladeCountdown    bool              `json:"isSpBladeCountdownAction,omitempty"`
	BladeExtra        bool              `json:"isSpBladeExtraAction,omitempty"`
	Songbirds         bool              `json:"isSongbirdsAction,omitempty"`
	SongbirdsOwner    string            `json:"songbirdsOwnerId,omitempty"`
	FeverCountdown    bool              `json:"isSpRobinFeverCountdownAction,omitempty"`
	ElationSkill      bool              `json:"isElationSkill,omitempty"`
	ElationParent     string            `json:"elationSkillParentKey,omitempty"`
	AhaFixedJokes     *int              `json:"ahaFixedJokes,omitempty"`
	AhaJokesUsed      *int              `json:"ahaJokesUsed,omitempty"`
	AhaDoesNotConsume bool              `json:"ahaDoesNotConsumeJokes,omitempty"`
	StarWill          *int              `json:"starAhaWill,omitempty"`
	StarJokes         *int              `json:"starAhaJokes,omitempty"`
	StarEnvoy         string            `json:"starAhaEnvoy,omitempty"`
	StarUniverse      *int              `json:"starAhaUniverseTurns,omitempty"`
	StarUnavailable   bool              `json:"starAhaUltimateUnavailable,omitempty"`
	StarRefund        int               `json:"starAhaSkillPointRefund,omitempty"`
	PearlExtra        bool              `json:"isPearlExtraAction,omitempty"`
	SparxieExtra      bool              `json:"isSparxieExtraAction,omitempty"`
	FUA               bool              `json:"isFuaAction,omitempty"`
	Locked            bool              `json:"lockedSkill,omitempty"`
	TargetKind        string            `json:"targetKind,omitempty"`
	MemospriteAction  bool              `json:"isMemospriteAction,omitempty"`
	MemospriteOwner   string            `json:"memospriteOwnerId,omitempty"`
	MemeAdvance       bool              `json:"isMemeAdvanceAction,omitempty"`
	Combustion        bool              `json:"isCombustionAction,omitempty"`
	IcaAction         bool              `json:"isIcaAction,omitempty"`
	PolluxAction      bool              `json:"isPolluxAction,omitempty"`
	EveyAction        bool              `json:"isEveyAction,omitempty"`
	EveySelfDestruct  bool              `json:"isEveySelfDestructAction,omitempty"`
	EveyThreshold     bool              `json:"isEveyThresholdBurstAction,omitempty"`
	HertaEnhanced     bool              `json:"isTheHertaEnhancedE,omitempty"`
	HertaInspiration  *int              `json:"theHertaInspiration,omitempty"`
	CyreneEnhanced    bool              `json:"isCyreneEnhancedQ,omitempty"`
	OdeExtra          bool              `json:"isOdeExtraAction,omitempty"`
	EpicMemosprite    bool              `json:"isEpicTriggeredMemosprite,omitempty"`
	OdeLabels         []string          `json:"activeOdeLabels,omitempty"`
	GilTechnique      bool              `json:"isGilgameshTechniqueAction,omitempty"`
	GilCombo          bool              `json:"isGilgameshComboAction,omitempty"`
	GilInterest       *float64          `json:"gilgameshInterest,omitempty"`
	Souldragon        bool              `json:"isSouldragonAction,omitempty"`
	SouldragonOwner   string            `json:"souldragonOwnerId,omitempty"`
	TribbieFUA        bool              `json:"isTribbieFuaAction,omitempty"`
	ArcherFUA         bool              `json:"isArcherFua,omitempty"`
	ArcherCharge      *int              `json:"archerFuaCharge,omitempty"`
	ArcherExtra       bool              `json:"isArcherExtraE,omitempty"`
	ArcherIndex       int               `json:"archerExtraEIndex,omitempty"`
	ArcherParent      string            `json:"archerExtraEParentKey,omitempty"`
	ArcherMulti       bool              `json:"hasArcherExtraEs,omitempty"`
	Assist            bool              `json:"isAssistAction,omitempty"`
	AssistFollowUp    bool              `json:"isAssistFollowUp,omitempty"`
	AssistSource      string            `json:"assistSourceKey,omitempty"`
	AssistIndex       int               `json:"assistIndex,omitempty"`
	GarmentAction     bool              `json:"isAglaeaGarmentmakerAction,omitempty"`
	AglaeaCountdown   bool              `json:"isAglaeaCountdownAction,omitempty"`
	AglaeaSupreme     bool              `json:"isAglaeaSupremeAction,omitempty"`
	RomanceAction     bool              `json:"isRomanceAction,omitempty"`
	AshveilFUA        bool              `json:"isAshveilFua,omitempty"`
	KafkaFUA          bool              `json:"isKafkaFua,omitempty"`
	AshveilCharge     *int              `json:"ashveilFuaCharge,omitempty"`
	KafkaCharge       *int              `json:"kafkaFuaCharge,omitempty"`
	Godslayer         bool              `json:"isMydeiGodslayerAction,omitempty"`
	group             string
	predecessor       string
}
type Result struct {
	Actions  []Action `json:"actions"`
	Warnings []string `json:"warnings,omitempty"`
}

// Planner makes decisions from action events as the scheduler runs. A nil
// planner follows the saved skill and ultimate overrides.
type Planner interface {
	BeginTurn(characterID string)
	Skill(key, characterID string, turn int, domain bool) string
	NextUltimate(anchor, characterID, timing string, av float64) string
	OnAction(Action)
}

func ScheduledCharacter(id, name, kind string, speed float64) Character {
	return Character{ID: id, Name: name, Kind: kind, Speed: number(speed), Refinement: 1}
}

type actor struct {
	Character
	rule                             *characterRule
	base, speed, next                float64
	turn                             int
	blocked                          bool
	frozen, domainBonus              float64
	meritTurns                       int
	skipMeritTick                    bool
	entryTurns, messengerTurns       int
	messengerPending                 bool
	godmodeTurns                     int
	elationConeActive                bool
	memeOwner, memeSource            string
	priority, ordered                int
	combustion                       *combustion
	combustionOwner                  string
	icaOnField                       bool
	afterRain                        int
	pet                              petState
	polluxGeneration, eveyGeneration int
	eveySpeed                        float64
	savedSkill                       string
	inspiration                      int
	cyreneQ, epic                    int
	epicPending                      bool
	odes                             []activeOde
	interest                         float64
	pairAttacks                      int
	interestUnlocked, saberForceA    bool
	archerCharge                     int
	companionCharge                  int
	vendetta                         bool
	aglaea                           aglaeaState
	garment                          garmentState
	aglaeaOwner                      string
	furyCountdown                    bool
	songbirdsOwner                   string
	feverCountdown                   bool
	allyAdvanceBlock                 int
	percentSpeed                     float64
}
type domain struct {
	owner           int
	prefix          string
	start, interval float64
	index, end      int
	rule            domainRule
}
type run struct {
	save                          Save
	result                        Result
	actors                        []actor
	ids                           map[string]int
	limit, displayed, now         float64
	domain                        *domain
	seenWarnings                  map[string]bool
	aha                           int
	participants                  []int
	star                          *starState
	fervor                        *fervorState
	blade                         *bladeState
	fever                         *feverState
	overflow                      bool
	planner                       Planner
	activeID                      string
	hyacineSpeed                  bool
	activationOrder               int
	herta                         int
	gil, saber                    int
	elationRoster                 int
	danHeng, souldragon, bondmate int
	tribbie                       int
	tribbieTriggered              map[int]bool
	archer                        int
	ashveil, kafka                int
	mydei                         int
}

func Simulate(save Save, catalog Catalog, limit float64) (Result, error) {
	return simulate(save, catalog, limit, nil)
}

func Plan(save Save, catalog Catalog, limit float64, planner Planner) (Result, error) {
	return simulate(save, catalog, limit, planner)
}

func simulate(save Save, catalog Catalog, limit float64, planner Planner) (Result, error) {
	if save.SchemaVersion < 0 || save.SchemaVersion > 1 {
		return Result{}, fmt.Errorf("unsupported saved axis schema version %d", save.SchemaVersion)
	}
	preset := save.BattleLimit()
	displayed := float64(save.DisplayedLimit)
	if !(displayed > 0) {
		displayed = preset + 100
	}
	displayed = max(displayed, preset)
	if limit == 0 {
		limit = displayed
	}
	if math.IsNaN(limit) || math.IsInf(limit, 0) || limit < 0 || limit > 10000 || len(save.Characters) > 64 {
		return Result{}, fmt.Errorf("invalid sequence limit or roster")
	}
	r := run{save: save, limit: limit, displayed: displayed, ids: make(map[string]int), seenWarnings: make(map[string]bool), result: Result{Actions: make([]Action, 0, 64)}, planner: planner, actors: make([]actor, 0, len(save.Characters)*3+2)}
	for _, c := range save.Characters {
		if c.ID == "" || c.ID == "@av0" || c.ID == "@aha" {
			return Result{}, fmt.Errorf("invalid character ID %q", c.ID)
		}
		if _, ok := r.ids[c.ID]; ok {
			return Result{}, fmt.Errorf("duplicate character ID %q", c.ID)
		}
		if !(c.Speed > 0) {
			continue
		}
		switch c.Kind {
		case "角色", "忆灵", "非忆灵", "倒计时", "敌人", "阿哈":
		default:
			c.Kind = "角色"
		}
		if c.Wind && c.Messenger {
			c.Wind, c.Messenger = false, false
		}
		advance := 0.0
		if c.Kind == "角色" && c.Vonwacq {
			advance += .4
		}
		a := actor{Character: c, base: float64(c.BaseSpeed), speed: float64(c.Speed), turn: 1}
		if c.Kind == "角色" {
			a.rule = catalog[normalize(c.Name)]
		} else {
			a.base = a.speed
		}
		if !(a.base > 0) {
			a.base = a.speed
		}
		if a.rule != nil {
			if a.rule.BaseSpeed > 0 {
				a.base = a.rule.BaseSpeed
			}
			if (c.Cone == 23044 && a.rule.Path == "Destruction") || (c.Cone == 23036 && a.rule.Path == "Remembrance") {
				a.base += 10 + 2*float64(c.Refinement)
			}
			for _, p := range a.rule.Passives {
				if strings.HasPrefix(p, "firstActionAdvance") {
					v, _ := strconv.Atoi(strings.TrimPrefix(p, "firstActionAdvance"))
					advance += float64(v) / 100
				}
			}
		}
		if c.Kind == "角色" && c.Cone == 23063 {
			advance += .4
		}
		a.next = 10000 * (1 - advance) / a.speed
		r.ids[c.ID] = len(r.actors)
		r.actors = append(r.actors, a)
	}
	for i := range r.actors {
		a := &r.actors[i]
		if a.effect("E") == "summonGarmentmaker" && a.Technique {
			r.summonGarment(i)
		}
	}
	r.applyOpeningSpeed()
	r.danHeng, r.souldragon, r.bondmate = r.findCID("1414"), -1, -1
	r.setBondmate(save.BondmateTarget)
	r.initElation()
	r.herta = r.findCID("1401")
	if r.herta >= 0 && r.actors[r.herta].Eidolon >= 2 {
		r.actors[r.herta].inspiration = 1
	}
	for i := 0; i < len(r.actors); i++ {
		a := &r.actors[i]
		if a.effect("Q") == "summonPollux" && a.Technique {
			r.summonPollux(i, true)
		}
		if a.effect("E") == "summonEvey" {
			r.summonPet(i, "evey", 0, -2)
		}
	}
	r.initGilgamesh()
	r.tribbie = r.findCID("1403")
	r.ashveil, r.kafka = r.findCID("1504"), r.findCID("1005")
	if owner := r.findCID("1507"); owner >= 0 {
		r.blade = &bladeState{owner: owner, countdown: -1}
	}
	if owner := r.findCID("1512"); owner >= 0 {
		r.fever = &feverState{owner: owner, countdown: -1, applied: make(map[string]bool)}
	}
	r.mydei = r.findCID("1404")
	if r.mydei >= 0 {
		r.actors[r.mydei].vendetta = r.actors[r.mydei].Eidolon >= 6
	}
	for _, idx := range []int{r.ashveil, r.kafka} {
		if idx >= 0 {
			r.actors[idx].companionCharge = 2
		}
	}
	r.archer = -1
	for i := range r.actors {
		if r.actors[i].effect("Q") == "archerUltimate" {
			r.archer = i
			r.actors[i].archerCharge = 1
			if r.actors[i].Technique {
				r.actors[i].archerCharge = 2
			}
			break
		}
	}
	if r.tribbie >= 0 {
		r.tribbieTriggered = make(map[int]bool)
	}
	r.actors = append(r.actors, actor{Character: Character{ID: "@av0", Kind: "倒计时"}, speed: 1, base: 1, turn: 1, blocked: true})
	for n := 0; ; n++ {
		idx, key, av := r.pick()
		if idx < 0 || av > r.limit {
			break
		}
		if n >= 2000 {
			return Result{}, fmt.Errorf("sequence exceeded 2000 scheduled events near %s", key)
		}
		r.now = av
		r.activeID = r.actors[idx].ID
		r.setVendetta(key)
		r.setFever(key)
		if r.inFever(idx) {
			continue
		}
		r.actors[idx].priority = 0
		if r.save.MemeKills[key] && r.activeID != "@av0" && r.actors[idx].memeOwner == "" {
			r.killMeme()
		}
		if r.save.IcaKills[key] && r.activeID != "@av0" && r.actors[idx].effect("E") != "summonIca" {
			r.killIca()
		}
		if r.actors[idx].combustionOwner != "" {
			r.endCombustion(idx, key)
			r.godslayer(key)
			r.saberPull(key)
			continue
		}
		if r.actors[idx].aglaeaOwner != "" {
			r.aglaeaCountdown(idx, key)
			r.godslayer(key)
			r.saberPull(key)
			continue
		}
		if r.actors[idx].furyCountdown {
			r.endBladeFury(idx, key)
			continue
		}
		if r.actors[idx].feverCountdown {
			if r.fever.countdown == idx {
				r.feverTurn(idx, key)
			}
			continue
		}
		if r.actors[idx].songbirdsOwner != "" {
			r.songbirdsTurn(idx, key)
			r.godslayer(key)
			r.saberPull(key)
			continue
		}
		if r.actors[idx].pet.kind != "" {
			r.petTurn(idx, key)
			r.godslayer(key)
			r.saberPull(key)
			continue
		}
		if idx == r.souldragon {
			r.interrupts(key, "before")
			r.souldragonAction(key)
			r.primeMeme(key)
			r.interrupts(key, "after")
			r.godslayer(key)
			r.saberPull(key)
			continue
		}
		if idx == r.aha {
			r.naturalAha(key)
			r.godslayer(key)
			r.saberPull(key)
			continue
		}
		if r.actors[idx].ID == "@av0" {
			r.interrupts(key, "before")
			r.emit(Action{Key: key, CharacterID: "@av0", DisplayName: "0行动值", AV: av, Speed: 1})
			r.gilgameshTechnique(key)
			r.interrupts(key, "after")
			r.actors[idx].next = math.Inf(1)
			r.godslayer(key)
			r.saberPull(key)
			continue
		}
		if r.domain != nil && r.domain.owner == idx {
			d := r.domain
			domainKey := d.prefix + "-domain-" + strconv.Itoa(d.index)
			r.now = r.actionAV(domainKey, d.start+d.interval*float64(d.index))
			r.domainAction()
			r.godslayer(domainKey)
			r.saberPull(key)
			continue
		}
		r.natural(idx, key)
	}
	if r.overflow {
		return Result{}, fmt.Errorf("sequence exceeded 10000 recorded actions")
	}
	r.sortDisplay()
	return r.result, nil
}

func (r *run) warning(s string) {
	if !r.seenWarnings[s] {
		r.result.Warnings = append(r.result.Warnings, s)
		r.seenWarnings[s] = true
	}
}
func (r *run) emit(a Action) {
	if len(r.result.Actions) >= 10000 {
		r.overflow = true
		return
	}
	a.Resources = r.save.ResourceValues[a.Key]
	if a.OdeLabels == nil {
		if i, ok := r.ids[a.CharacterID]; ok {
			if a.GarmentAction {
				i = r.ids[a.MemospriteOwner]
			}
			for _, ode := range r.actors[i].odes {
				a.OdeLabels = append(a.OdeLabels, ode.rule.Label)
			}
		}
	}
	r.starRecord(&a)
	r.activateBladeFury(&a)
	if r.herta >= 0 {
		r.hertaRecord(&a)
	}
	combo := r.gilgameshRecord(&a)
	shot := r.archerShot(&a)
	index := len(r.result.Actions)
	r.result.Actions = append(r.result.Actions, a)
	if r.planner != nil {
		r.planner.OnAction(a)
	}
	if combo {
		r.emitGilgameshCombo(a)
	}
	if shot != nil {
		r.emit(*shot)
	}
	r.archerChargeOverride(&a)
	r.result.Actions[index].ArcherCharge = a.ArcherCharge
	r.companionFollowUps(&a)
	r.result.Actions[index].AshveilCharge = a.AshveilCharge
	r.result.Actions[index].KafkaCharge = a.KafkaCharge
	r.recordBlade(&a)
	r.result.Actions[index].BladeStacks, r.result.Actions[index].BladeFury = a.BladeStacks, a.BladeFury
	fervor := r.recordFervor(a)
	r.result.Actions[index].Fervor = fervor
	r.souldragonRecord(a)
	if r.star != nil {
		owner := &r.actors[r.star.owner]
		if a.CharacterID == "@av0" && owner.Technique {
			r.extraAha(a.Key, true)
		}
		if a.CharacterID == owner.ID && a.Skill == "E" {
			r.emit(Action{Key: a.Key + "-fua", CharacterID: owner.ID, DisplayName: owner.Name, AV: a.AV, Skill: "Z", Speed: owner.speed, FUA: true, Locked: true, StarRefund: 1, group: originalParent(a.Key)})
		}
	}
}
func turnKey(id string, n int) string { return id + "-" + strconv.Itoa(n) }

func normalizeAV(av float64) float64 { return math.Floor((av+2.220446049250313e-16)*10000+.5) / 10000 }

func (r *run) actionAV(key string, next float64) float64 {
	if value, ok := r.save.Overrides[key]; ok && value >= 0 {
		next = min(float64(value), r.displayed)
	}
	return normalizeAV(next)
}

func (r *run) pick() (int, string, float64) {
	best, k, av := -1, "", math.Inf(1)
	for i, a := range r.actors {
		if math.IsInf(a.next, 1) || r.inFever(i) {
			continue
		}
		key := a.key()
		if a.memeSource != "" {
			key = a.memeSource + "-meme"
		}
		next := r.actionAV(key, a.next)
		order := timeline.Before(next, av, 1e-9)
		if order < 0 || (order == 0 && next == av && (a.ID == "@av0" || best >= 0 && r.actors[best].ID != "@av0" && earlierTie(a, r.actors[best]))) {
			best, k, av = i, key, next
		}
	}
	return best, k, av
}

func earlierTie(left, right actor) bool {
	if left.priority != right.priority {
		return left.priority < right.priority
	}
	if left.pet.immediate != right.pet.immediate {
		return left.pet.immediate
	}
	return left.ordered < right.ordered
}

func (r *run) sortDisplay() {
	// Same-AV ordering edits concern only actions belonging to one root.
	// A main action and the separately inserted before-Qs retain their positions.
	rows := r.result.Actions
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].AV != rows[j].AV {
			return rows[i].AV < rows[j].AV
		}
		return rows[i].Godslayer && !rows[j].Godslayer
	})
	for start := 0; start < len(rows); {
		end := start + 1
		for end < len(rows) && rows[end].AV == rows[start].AV {
			end++
		}
		groups := make(map[string][]int)
		for i := start; i < end; i++ {
			if rows[i].group != "" {
				groups[rows[i].group] = append(groups[rows[i].group], i)
			}
		}
		for _, positions := range groups {
			if len(positions) < 2 {
				continue
			}
			type entry struct {
				a     Action
				order float64
			}
			entries := make([]entry, len(positions))
			indices := make(map[string]int, len(positions))
			for i, pos := range positions {
				order, ok := r.save.SameAVOrder[rows[pos].Key]
				if !ok || rows[pos].ElationSkill {
					order = float64(i)
				}
				if rows[pos].GilTechnique {
					order = math.Inf(-1)
				}
				if rows[pos].Godslayer {
					order = math.Inf(-1)
				}
				entries[i] = entry{rows[pos], order}
				indices[rows[pos].Key] = i
			}
			for i := range entries {
				if j, ok := indices[entries[i].a.predecessor]; ok && entries[i].order <= entries[j].order {
					entries[i].order = entries[j].order + .5
				}
			}
			sort.SliceStable(entries, func(i, j int) bool { return entries[i].order < entries[j].order })
			for i, pos := range positions {
				rows[pos] = entries[i].a
			}
		}
		start = end
	}
}
