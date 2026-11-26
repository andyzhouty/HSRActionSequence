package axissearch

import "testing"

func TestMatchedSearchSeedsAndHeldOutReport(t *testing.T) {
	s, err := New(Options{Seed: 23, SearchSamples: 20, ReportSamples: 100})
	if err != nil {
		t.Fatal(err)
	}
	training := map[uint32]int{}
	for range 2 {
		i := 0
		value, err := s.Score(func(seed uint32) float64 { training[seed]++; i++; return float64(i) })
		if err != nil || value != 18 {
			t.Fatalf("search P90 = %g, error = %v", value, err)
		}
	}
	if len(training) != 20 {
		t.Fatal("training seeds changed between policies")
	}
	for _, n := range training {
		if n != 2 {
			t.Fatal("mismatched training seeds")
		}
	}
	reported := map[uint32]float64{}
	report, err := s.Report(func(seed uint32) float64 {
		if training[seed] != 0 {
			t.Errorf("validation reused training seed %d", seed)
		}
		x := float64(len(reported) + 1)
		reported[seed] = x
		return x
	})
	if err != nil || report.P50 != 50 || report.P90 != 90 || reported[report.SampleSeed] != report.P90 {
		t.Fatalf("invalid report: %+v, error = %v", report, err)
	}
}
