package elation

import (
	"fmt"
	"math"

	"hsractionsequence/internal/combat"
)

type BoxConfig struct {
	Model      string      `json:"model,omitempty"`
	Weights    *[3]float64 `json:"weights,omitempty"`
	BeanCurveK float64     `json:"beanCurveK,omitempty"`
	BeanTail   float64     `json:"beanTail,omitempty"`
	SPTail     float64     `json:"spTail,omitempty"`
}

type BoxContext struct{ SP, SPCap, Hidden, HiddenCap int }

// BoxProbabilities is ordered as sword, skill points, beans for RNG parity.
type BoxProbabilities [3]float64

func (p BoxProbabilities) Roll(rng *combat.RNG) string {
	x := rng.Float64()
	if x < p[0] {
		return "sword"
	}
	if x-p[0] < p[1] {
		return "sp"
	}
	return "beans"
}

type BoxModel struct {
	fixed                        bool
	probabilities                BoxProbabilities
	k, invLogK, beanTail, spTail float64
}

func NewBoxModel(cfg BoxConfig) (BoxModel, error) {
	if cfg.BeanCurveK == 0 {
		cfg.BeanCurveK = 8
	}
	if !(cfg.BeanCurveK > 0 && cfg.BeanCurveK <= 1000 && cfg.BeanTail >= 0 && cfg.BeanTail <= 0.5 && cfg.SPTail >= 0 && cfg.SPTail <= 0.5) {
		return BoxModel{}, fmt.Errorf("invalid Silver Wolf box curve")
	}
	switch cfg.Model {
	case "", "resourceDependentV1":
		return BoxModel{k: cfg.BeanCurveK, invLogK: 1 / math.Log1p(cfg.BeanCurveK), beanTail: cfg.BeanTail, spTail: cfg.SPTail}, nil
	case "uniform":
		return BoxModel{fixed: true, probabilities: BoxProbabilities{1.0 / 3, 1.0 / 3, 1.0 / 3}}, nil
	case "weighted":
		w := [3]float64{15, 3, 2}
		if cfg.Weights != nil {
			w = *cfg.Weights
		}
		total := w[0] + w[1] + w[2]
		if !(w[0] >= 0 && w[1] >= 0 && w[2] >= 0 && total > 0 && !math.IsInf(total, 0)) {
			return BoxModel{}, fmt.Errorf("invalid Silver Wolf box weights")
		}
		return BoxModel{fixed: true, probabilities: BoxProbabilities{w[0] / total, w[1] / total, w[2] / total}}, nil
	default:
		return BoxModel{}, fmt.Errorf("unknown Silver Wolf box model %q", cfg.Model)
	}
}

func (m BoxModel) Probabilities(ctx BoxContext) (BoxProbabilities, error) {
	if ctx.SPCap <= 0 || ctx.HiddenCap <= 0 || ctx.SP < 0 || ctx.SP > ctx.SPCap || ctx.Hidden < 0 || ctx.Hidden > ctx.HiddenCap {
		return BoxProbabilities{}, fmt.Errorf("Silver Wolf box resources outside caps")
	}
	return m.evaluate(ctx), nil
}

func (m BoxModel) evaluate(ctx BoxContext) BoxProbabilities {
	if m.fixed {
		return m.probabilities
	}
	curve := math.Log1p(m.k*(float64(ctx.Hidden)/float64(ctx.HiddenCap))) * m.invLogK
	sp := max(0.5*(1-float64(ctx.SP)/float64(ctx.SPCap)), m.spTail*curve)
	beans := 0.5 + (m.beanTail-0.5)*curve
	return BoxProbabilities{max(0, 1-sp-beans), sp, beans}
}
