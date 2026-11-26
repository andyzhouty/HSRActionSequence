package elation

import (
	"os"
	"testing"

	"hsractionsequence/internal/gamedata"
)

func resourceRulesForTest(t *testing.T) ResourceRules {
	t.Helper()
	f, err := os.Open("../../src/data/damageMetadata.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := gamedata.ReadDamageMetadata(f)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := NewResourceRules(data, ResourceConfig{WolfEidolon: 2, SparxieEidolon: 2, StarEidolon: 2,
		WolfRefinement: 1, SparxieRefinement: 1, Participants: 2, Box: BoxConfig{Model: "uniform"}})
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func TestWolfPaysQBeforeCountingExtrasAndRoundsEachGain(t *testing.T) {
	rules := resourceRulesForTest(t)
	r := rules.Start(42)
	queued := 0
	r.onWolfExtras = func(n int) { queued += n }
	r.Score(158)
	if !r.StartWolfUltimate() || r.StartWolfUltimate() {
		t.Fatal("Q must be allowed at 158 and unavailable while transformed")
	}
	s := r.Snapshot()
	if s.Hidden != 138 || s.CycleScore != 138 || s.Basics != 4 || queued != 1 {
		t.Fatalf("Q did not consume 60 and return 40 before resolving extra turns: %+v (queued %d)", s, queued)
	}
	r.EarnJokes(101.9)
	r.EarnJokes(.9)
	s = r.Snapshot()
	if s.Hidden != 239 || s.Jokes != 121 || s.Basics != 4 || queued != 1 {
		t.Fatalf("each gain must discard fractional jokes immediately: %+v (queued %d)", s, queued)
	}
	r.EarnJokes(1.2)
	s = r.Snapshot()
	if s.Hidden != 240 || s.Jokes != 122 || s.Basics != 5 || queued != 2 {
		t.Fatalf("240 growth must award the second extra basic: %+v (queued %d)", s, queued)
	}
	for range 4 {
		if _, exited := r.CompleteWolfBasic(); exited {
			t.Fatal("exited before all granted basics")
		}
	}
	if hidden, exited := r.CompleteWolfBasic(); !exited || hidden != 240 || r.Snapshot().Hidden != 48 {
		t.Fatalf("expected exit at 240 and retain 48, got %d, %v, %+v", hidden, exited, r.Snapshot())
	}
	if r.StartWolfUltimate() {
		t.Fatal("cast Q with under 60 hidden score")
	}
	r.Score(12)
	r.StartWolfUltimate()
	if s := r.Snapshot(); s.Hidden != 40 || s.Basics != 3 || s.Cycles != 2 {
		t.Fatalf("signature cone did not recharge after three enhanced basics: %+v", s)
	}
}

func TestWolfAscensionClampPreservesEarnedTurnProgress(t *testing.T) {
	rules := resourceRulesForTest(t)
	r := rules.Start(1)
	r.SetAscended(true)
	r.Score(380)
	r.StartWolfUltimate()
	r.GainWolfApplause(66.9) // 26.76 -> 26 hidden score
	if s := r.Snapshot(); s.Hidden != 386 || s.CycleScore != 386 || s.EarnedExtras != 3 || s.HiddenCap != 999 {
		t.Fatalf("ascended score and applause: %+v", s)
	}
	r.SetAscended(false)
	if s := r.Snapshot(); s.Hidden != 300 || s.CycleScore != 386 || s.EarnedExtras != 3 || s.HiddenCap != 300 {
		t.Fatalf("ending ascension should clamp only held hidden score: %+v", s)
	}
}

// Reference: simulateElationTeam with the two E2/S1 signatures, techniques on,
// Fire speed 165 and initial energy 100, Wolf speed 150, seed 1, Wolf Q at 80+,
// three jackpots per round, and uniform boxes. We replay resource boundaries
// here; AV, damage and energy are still handled by the TypeScript baseline.
func TestWolfFireResourceReplayMatchesTypeScript(t *testing.T) {
	rules := resourceRulesForTest(t)
	r := rules.Start(1)
	check := func(want [7]int) {
		t.Helper()
		s := r.Snapshot()
		got := [7]int{s.SP, s.Jokes, s.Hidden, s.CycleScore, s.Basics, s.SparxieBooms, s.SparxiePity}
		if got != want {
			t.Fatalf("SP/jokes/hidden/growth/basics/booms/pity got %v, want %v", got, want)
		}
	}
	box := func(forced bool, want string) {
		t.Helper()
		if branch, _ := r.ResolveWolfBox(r.PrepareWolfBox(forced)); branch != want {
			t.Fatalf("box branch got %q, want %q", branch, want)
		}
	}
	flush := func(wolfApplause bool, want ...string) {
		t.Helper()
		count := 0
		for r.PendingSpends() > 0 {
			if r.NextSpendTrigger(wolfApplause) {
				if count == len(want) {
					t.Fatal("unexpected triggered box")
				}
				box(false, want[count])
				count++
			}
		}
		if count != len(want) {
			t.Fatalf("triggered %d boxes, want %d", count, len(want))
		}
	}
	round := func(want string, booms int, observe func(SparxieDraw)) {
		t.Helper()
		var sequence []byte
		result, err := r.SparxieRound(3, 0, func(draw SparxieDraw) {
			symbol := byte('s')
			if draw.Forced {
				symbol = '!'
			} else if draw.Jackpot {
				symbol = 'J'
			}
			sequence = append(sequence, symbol)
			if observe != nil {
				observe(draw)
			}
		})
		if err != nil || string(sequence) != want || result.BoomsUsed != booms || r.PendingSpends() != len(want) {
			t.Fatalf("round got %s, %+v, %v, pending %d; want %s and %d boom uses", sequence, result, err, r.PendingSpends(), want, booms)
		}
	}
	moment := func() {
		r.SparxieElationResources()
		r.WolfElationResources(float64(r.Snapshot().Jokes))
		r.SpendJokes(float64(r.Snapshot().Jokes))
		if !r.SparxieAfterAha() {
			t.Fatal("expected Sparxie E2 extra turn after Aha")
		}
	}
	r.SparxieOpening()
	box(true, "beans")
	check([7]int{5, 3, 3, 0, 0, 0, 4})
	round("ss!ssJsss", 0, nil) // 60.606 AV
	flush(false)
	check([7]int{0, 14, 14, 0, 0, 0, 3})
	r.GainSP(1) // Wolf basic
	moment()    // 78.125 AV
	check([7]int{1, 5, 34, 0, 0, 4, 3})
	round("Jssssss", 4, nil)
	flush(true)
	r.SparxieUltimateResources()
	check([7]int{0, 19, 48, 0, 0, 1, 6})
	round("!ss", 1, nil) // 121.212 AV
	flush(true)
	r.GainSP(1)
	moment() // 156.250 AV
	check([7]int{1, 5, 92, 0, 0, 4, 2})
	if !r.StartWolfUltimate() {
		t.Fatal("expected Q at 92 hidden score")
	}
	check([7]int{1, 25, 72, 72, 3, 4, 2})
	states := [][7]int{
		{1, 26, 73, 73, 3, 3, 3}, {1, 27, 74, 74, 3, 2, 4}, {1, 28, 75, 75, 3, 1, 5},
		{1, 29, 76, 76, 3, 0, 6}, {2, 31, 78, 78, 3, 0, 0}, {1, 32, 79, 79, 3, 0, 1},
		{2, 34, 81, 81, 3, 0, 0}, {1, 35, 82, 82, 3, 0, 1}, {0, 36, 83, 83, 3, 0, 2},
	}
	round("ssss!sJss", 4, func(draw SparxieDraw) { check(states[draw.Draws-1]) })
	flush(true, "sp", "sp")
	check([7]int{4, 36, 83, 83, 3, 0, 2})
	box(false, "sp")
	box(false, "beans")
	box(false, "beans")
	r.CompleteWolfBasic()
	check([7]int{6, 42, 89, 89, 2, 0, 2})
	round("ssss!sss", 0, nil) // 181.818 AV
	flush(true, "beans")
	check([7]int{0, 54, 101, 101, 2, 0, 3})
}
