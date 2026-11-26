package elation

import (
	"fmt"

	"hsractionsequence/internal/combat"
)

const SparxieInitialPity = 4
const SparxieMaxDraws = 20

// Lottery represents a single interaction. Start the next round with the
// last Pity value. Only the prize pool is reset between rounds.
type Lottery struct {
	Pity            int `json:"pity"`
	JackpotsLeft    int `json:"jackpotsLeft"`
	SmallPrizesLeft int `json:"smallPrizesLeft"`
	Draws           int `json:"draws"`
	Jackpots        int `json:"jackpots"`
}

type Draw struct {
	Jackpot     bool    `json:"jackpot"`
	Forced      bool    `json:"forced"`
	Probability float64 `json:"probability"`
	Jokes       int     `json:"jokes"`
	SPRefund    int     `json:"spRefund"`
}

func StartLottery(pity int) (Lottery, error) {
	if pity < 0 || pity > 6 {
		return Lottery{}, fmt.Errorf("Sparxie pity must be between 0 and 6")
	}
	return Lottery{Pity: pity, JackpotsLeft: 3, SmallPrizesLeft: 25}, nil
}

func (l Lottery) JackpotProbability() float64 {
	if l.Draws >= SparxieMaxDraws || l.JackpotsLeft == 0 {
		return 0
	}
	if l.Pity == 6 {
		return 1
	}
	return float64(l.JackpotsLeft) / float64(l.JackpotsLeft+l.SmallPrizesLeft)
}

func (l *Lottery) Draw(rng *combat.RNG) (Draw, error) {
	if l.Draws >= SparxieMaxDraws {
		return Draw{}, fmt.Errorf("Sparxie draw limit reached")
	}
	probability := l.JackpotProbability()
	forced := l.Pity == 6 && l.JackpotsLeft > 0
	jackpot := probability == 1 || (probability > 0 && rng.Float64() < probability)
	l.Draws++
	if jackpot {
		l.Pity = 0
		l.Jackpots++
		l.JackpotsLeft--
		return Draw{Jackpot: true, Forced: forced, Probability: probability, Jokes: 2, SPRefund: 2}, nil
	}
	l.Pity = min(6, l.Pity+1)
	l.SmallPrizesLeft--
	return Draw{Probability: probability, Jokes: 1}, nil
}
