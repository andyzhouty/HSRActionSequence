// Package timeline contains action-value scheduling shared by manual axes and
// team simulations. The caller owns eligibility, speed effects and action rules.
package timeline

import "math"

type Slot struct {
	AV        float64
	Tolerance float64
}

// Next finds the minimum action value, then selects the highest priority slot
// ready at that value. Pass slots in priority order. An infinite AV disables a slot.
// The returned clock is always the minimum, including when a slot wins a near tie.
func Next(slots []Slot) (index int, av float64) {
	av = math.Inf(1)
	for _, slot := range slots {
		if slot.AV < av {
			av = slot.AV
		}
	}
	if math.IsInf(av, 1) {
		return -1, av
	}
	for i, slot := range slots {
		if slot.AV <= av+slot.Tolerance {
			return i, av
		}
	}
	return -1, av
}

// Before compares two action values using the same tolerance rule as Next.
// It returns zero for a tie so the caller can apply its own tie priorities.
func Before(left, right, tolerance float64) int {
	if left < right-tolerance {
		return -1
	}
	if right < left-tolerance {
		return 1
	}
	return 0
}
