package elation

import (
	"fmt"
	"math"

	"hsractionsequence/internal/gamedata"
)

func (r *ResourceRules) sparxieBonusJokes(applause float64) float64 {
	p := r.fireJackpotPerApplause
	return min(p[2], math.Floor(applause/p[0])*p[1])
}

type ResourceConfig struct {
	WolfEidolon, SparxieEidolon, StarEidolon  int
	WolfRefinement, SparxieRefinement         int // zero = no signature cone
	WolfUltimateLevel, WolfElationLevel       int
	SparxieUltimateLevel, SparxieElationLevel int
	Participants, HiddenCap                   int
	Box                                       BoxConfig
	OmitSparxie                               bool
}

// ResourceRules caches the versioned coefficients once per lineup, outside the
// loop over candidate policies and seeds. The first port covers E2+ Silver Wolf.
type ResourceRules struct {
	spCap, hiddenCap, ascendedHiddenCap int
	box                                 BoxModel
	wolfCost, wolfInitialBasics         int
	wolfEntryScore, wolfExtraThreshold  int
	wolfConeJokes, wolfConeBasics       int
	wolfTrace                           [4]float64
	wolfElationScore, wolfRetention     float64
	wolfApplauseToScore                 float64
	wolfBoxDecay, wolfBoxTrue           float64
	wolfBoxJokes, wolfBoxSP             int
	fireOpeningSP, fireQJokes           int
	fireQBooms, fireQRankJokes          int
	fireAhaJokes, fireElationBooms      int
	fireAhaBooms, fireConePushAt        int
	fireJackpotPerApplause              [3]float64
}

func NewResourceRules(data *gamedata.DamageMetadata, cfg ResourceConfig) (ResourceRules, error) {
	if cfg.WolfEidolon < 2 || cfg.WolfEidolon > 6 || cfg.SparxieEidolon < 0 || cfg.SparxieEidolon > 6 || cfg.StarEidolon < 0 || cfg.StarEidolon > 6 {
		return ResourceRules{}, fmt.Errorf("require Silver Wolf E2–E6 and Sparxie/Star Aha E0–E6")
	}
	if cfg.Participants < 2 || cfg.Participants > 4 {
		return ResourceRules{}, fmt.Errorf("require two to four elation participants")
	}
	if cfg.HiddenCap == 0 {
		cfg.HiddenCap = 300
	}
	if cfg.WolfUltimateLevel == 0 {
		cfg.WolfUltimateLevel = 10
		if cfg.WolfEidolon >= 5 {
			cfg.WolfUltimateLevel += 2
		}
	}
	if cfg.WolfElationLevel == 0 {
		cfg.WolfElationLevel = 10
		if cfg.WolfEidolon >= 3 {
			cfg.WolfElationLevel++
		}
		if cfg.WolfEidolon >= 5 {
			cfg.WolfElationLevel++
		}
	}
	if cfg.SparxieUltimateLevel == 0 {
		cfg.SparxieUltimateLevel = 10
		if cfg.SparxieEidolon >= 5 {
			cfg.SparxieUltimateLevel += 2
		}
	}
	if cfg.SparxieElationLevel == 0 {
		cfg.SparxieElationLevel = 10
		if cfg.SparxieEidolon >= 3 {
			cfg.SparxieElationLevel++
		}
		if cfg.SparxieEidolon >= 5 {
			cfg.SparxieElationLevel++
		}
	}
	model, err := NewBoxModel(cfg.Box)
	if err != nil {
		return ResourceRules{}, err
	}
	// All metadata reads go through get so a missing coefficient fails setup
	// with its identifier instead of appearing as a zero during simulation.
	var missing error
	get := func(p []float64, err error) []float64 {
		if err != nil {
			if missing == nil {
				missing = err
			}
			return make([]float64, 8)
		}
		return p
	}
	wq := get(data.Skill("1506", "03", cfg.WolfUltimateLevel, 7))
	basicLevel := 6
	if cfg.WolfEidolon >= 3 {
		basicLevel = 7
	}
	wbasic := get(data.Skill("1506", "08", basicLevel, 5))
	wtrace := get(data.Trace("1506", "102", 4))
	wentry := get(data.Trace("1506", "103", 1))
	ascension := 1
	if cfg.StarEidolon >= 2 {
		ascension = 2
	}
	wa := get(data.Skill("1506", "29", ascension, 2))
	r := ResourceRules{
		spCap: 5, hiddenCap: cfg.HiddenCap, ascendedHiddenCap: max(cfg.HiddenCap, int(wa[0])), box: model,
		wolfCost: int(wq[0]), wolfInitialBasics: int(wbasic[4]), wolfEntryScore: int(wentry[0]),
		wolfExtraThreshold: int(get(data.Rank("1506", 2, 1))[0]),
		wolfTrace:          [4]float64(wtrace[:4]), wolfRetention: get(data.Rank("1506", 1, 1))[0],
		wolfElationScore:    get(data.Skill("1506", "20", cfg.WolfElationLevel, 1))[0],
		wolfApplauseToScore: wa[1], wolfBoxDecay: wq[3], wolfBoxTrue: wq[4], wolfBoxJokes: int(wq[5]), wolfBoxSP: int(wq[6]),
	}
	if cfg.WolfRefinement != 0 {
		p := get(data.Cone(23057, cfg.WolfRefinement, 4))
		r.wolfConeJokes, r.wolfConeBasics = int(p[2]), int(p[3])
	}
	if !cfg.OmitSparxie {
		fq := get(data.Skill("1501", "03", cfg.SparxieUltimateLevel, 1))
		ftrace := get(data.Trace("1501", "102", 6))
		fa := get(data.Skill("1501", "29", ascension, 4))
		idx := min(3, cfg.Participants) - 1
		r.fireOpeningSP = int(get(data.Skill("1501", "07", 1, 1))[0])
		r.fireQJokes, r.fireQBooms = int(fq[0]+ftrace[idx]), int(ftrace[idx+3])
		r.fireElationBooms = int(get(data.Skill("1501", "20", cfg.SparxieElationLevel, 4))[3])
		r.fireJackpotPerApplause = [3]float64(fa[1:4])
		if cfg.SparxieRefinement != 0 {
			p := get(data.Cone(23053, cfg.SparxieRefinement, 7))
			r.spCap += min(int(p[2]), cfg.Participants*int(p[1]))
			r.fireConePushAt = int(p[6])
		}
		if cfg.SparxieEidolon >= 1 {
			r.fireAhaJokes = int(get(data.Rank("1501", 1, 1))[0])
		}
		if cfg.SparxieEidolon >= 2 {
			r.fireAhaBooms = int(get(data.Rank("1501", 2, 1))[0])
		}
		if cfg.SparxieEidolon >= 4 {
			r.fireQRankJokes = int(get(data.Rank("1501", 4, 1))[0])
		}
	}
	if missing != nil {
		return ResourceRules{}, missing
	}
	if r.wolfCost <= 0 || r.wolfInitialBasics <= 0 || r.wolfExtraThreshold <= 0 || r.hiddenCap < r.wolfCost || (!cfg.OmitSparxie && r.fireJackpotPerApplause[0] <= 0) {
		return ResourceRules{}, fmt.Errorf("invalid elation resource coefficients or hidden score cap")
	}
	return r, nil
}
