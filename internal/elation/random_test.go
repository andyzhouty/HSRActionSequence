package elation

import (
	"math"
	"strings"
	"testing"

	"hsractionsequence/internal/combat"
)

func TestSparxieRestartsPoolAndKeepsPity(t *testing.T) {
	rng := combat.NewRNG(1)
	pity := SparxieInitialPity
	// Reference outcomes from src/mechanics/sparxieLottery.ts using the same RNG.
	for _, tc := range []struct {
		sequence                      string
		pity, jackpotsLeft, smallLeft int
	}{
		{"ss", 6, 3, 23}, {"!ssJsss", 3, 1, 20}, {"Jssssss!ssssss!sssss", 5, 0, 8},
	} {
		lottery, err := StartLottery(pity)
		if err != nil {
			t.Fatal(err)
		}
		var got strings.Builder
		for range len(tc.sequence) {
			draw, err := lottery.Draw(&rng)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case draw.Forced:
				got.WriteByte('!')
			case draw.Jackpot:
				got.WriteByte('J')
			default:
				got.WriteByte('s')
			}
		}
		pity = lottery.Pity
		if got.String() != tc.sequence || pity != tc.pity || lottery.JackpotsLeft != tc.jackpotsLeft || lottery.SmallPrizesLeft != tc.smallLeft {
			t.Fatalf("sequence %s, state %+v, want %s", got.String(), lottery, tc.sequence)
		}
		if lottery.Draws == 20 {
			if _, err := lottery.Draw(&rng); err == nil {
				t.Fatal("accepted draw after cap")
			}
		}
	}
}

func TestSilverWolfBoxProbabilityReference(t *testing.T) {
	model, err := NewBoxModel(BoxConfig{BeanTail: .1, SPTail: .25})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sp, hidden    int
		probabilities BoxProbabilities
	}{
		{0, 0, BoxProbabilities{0, .5, .5}},
		{7, 900, BoxProbabilities{.6437048846299279, .2395081410498799, .11678697432019214}},
		{8, 300, BoxProbabilities{.5835928505222745, .13932141753712418, .27708573194060127}},
	} {
		got, err := model.Probabilities(BoxContext{SP: tc.sp, SPCap: 8, Hidden: tc.hidden, HiddenCap: 999})
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range got {
			if math.Abs(p-tc.probabilities[i]) > 1e-14 {
				t.Fatalf("got %v, want %v", got, tc.probabilities)
			}
		}
	}
}
