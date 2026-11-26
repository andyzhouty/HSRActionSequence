package elation

import "fmt"

func (r *Resources) SparxieOpening() { r.GainSP(r.rules.fireOpeningSP) }

func (r *Resources) SparxieElationResources() { r.state.SparxieBooms += r.rules.fireElationBooms }

func (r *Resources) SparxieUltimateResources() {
	r.EarnJokes(float64(r.rules.fireQJokes))
	r.state.SparxieBooms += r.rules.fireQBooms
	if n := r.rules.fireQRankJokes; n > 0 {
		r.EarnJokes(float64(n))
	}
}

// SparxieAfterAha returns whether E2 grants an extra turn. Aha must settle
// shared laughter consumption and all its other effects before this step.
func (r *Resources) SparxieAfterAha() bool {
	if n := r.rules.fireAhaJokes; n > 0 {
		r.EarnJokes(float64(n))
	}
	r.state.SparxieBooms += r.rules.fireAhaBooms
	return r.rules.fireAhaBooms > 0
}

type SparxieInteraction struct {
	Lottery
	BoomsUsed int
}

type SparxieDraw struct {
	Draw
	Lottery
	UsedBoom bool
}

// SparxieRound chooses a stopping rule before seeing the draws. Every draw
// spends a Boom first, or one skill point. Refunds may fund the next draw; the
// round's spend triggers stay queued until the entire attack is settled.
// The callback is optional and runs after each draw's resources are applied.
func (r *Resources) SparxieRound(target int, applause float64, observe func(SparxieDraw)) (SparxieInteraction, error) {
	if target < 1 || target > 3 {
		return SparxieInteraction{}, fmt.Errorf("Sparxie jackpot target must be between 1 and 3")
	}
	lottery, err := StartLottery(r.state.SparxiePity)
	if err != nil {
		return SparxieInteraction{}, err
	}
	result := SparxieInteraction{Lottery: lottery}
	for result.Draws < SparxieMaxDraws && result.Jackpots < target && r.state.SP+r.state.SparxieBooms > 0 {
		usedBoom := r.state.SparxieBooms > 0
		if usedBoom {
			r.state.SparxieBooms--
			r.pendingSpends++
			result.BoomsUsed++
		} else {
			r.SpendSP()
		}
		r.sparxiePointsUsed++
		if r.rules.fireConePushAt > 0 && result.Draws+1 >= r.rules.fireConePushAt {
			r.sparxieConeBuff = true
		}
		draw, err := result.Lottery.Draw(&r.rng)
		if err != nil {
			return SparxieInteraction{}, err
		}
		r.state.SparxiePity = result.Pity
		jokes := float64(draw.Jokes)
		if draw.Jackpot && r.state.Ascended {
			jokes += r.rules.sparxieBonusJokes(applause)
		}
		r.EarnJokes(jokes)
		if draw.SPRefund > 0 {
			r.GainSP(draw.SPRefund)
		}
		if observe != nil {
			observe(SparxieDraw{Draw: draw, Lottery: result.Lottery, UsedBoom: usedBoom})
		}
	}
	return result, nil
}
