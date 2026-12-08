package moa

import (
	"fmt"
	"math"
	"math/rand"
)

// Step 3 of the subject: a random FEASIBLE solution.
//
// Key idea: the slot k does not matter for constraints 1, 2, 3, 4 (rate) and 5,
// they only depend on the TOTAL attended per (module, type). The slots only
// matter for constraint 4 (every category present in every slot). So:
//
//	A) choose the totals so that those constraints hold
//	B) spread each total randomly over the 3 slots so that the last one holds

const (
	repairMoves = 3000 // moves of the repair loop in step A
	spreadTries = 200  // random spreads tried in step B
	maxAttempts = 300  // attempts before giving up (the data may have no solution)
)

// spread puts `total` sessions of (m,t) into random slots, one at a time.
func (s Solution) spread(m int, t T, total int, rng *rand.Rand) {
	for k := K(0); k < NK; k++ {
		s.Set(m, t, k, 0)
	}
	for i := 0; i < total; i++ {
		k := K(rng.Intn(NK))
		s.Set(m, t, k, s.Get(m, t, k)+1)
	}
}

// tryRandomFeasible is one attempt: it returns false when it gets stuck.
func (p *Problem) tryRandomFeasible(rng *rand.Rand) (Solution, bool) {
	s := NewSolution(p)
	N := p.N()

	// Step A: start every total at the minimum attendance ceil(tau_t * n)
	// (stored in slot 0 for now), then repair: add or remove 1 session at
	// random and keep the change only if the violation does not get worse.
	for m := 0; m < N; m++ {
		for t := T(0); t < NT; t++ {
			n := p.Sessions[m][t]
			min := int(math.Ceil(p.Tau[t]*float64(n) - 1e-9))
			if min > n {
				min = n
			}
			s.Set(m, t, 0, min)
		}
	}
	cur := p.ViolationsWithoutSlots(s)
	for it := 0; it < repairMoves && cur > 1e-9; it++ {
		m, t := rng.Intn(N), T(rng.Intn(NT))
		step := 1
		if rng.Intn(2) == 0 {
			step = -1
		}
		old := s.Get(m, t, 0)
		if old+step < 0 || old+step > p.Sessions[m][t] {
			continue
		}
		s.Set(m, t, 0, old+step)
		if v := p.ViolationsWithoutSlots(s); v <= cur {
			cur = v
		} else {
			s.Set(m, t, 0, old) // worse: undo
		}
	}
	if cur > 1e-9 {
		return s, false
	}

	// Step B: spread each total over the slots until every category is present in every slot.
	for try := 0; try < spreadTries; try++ {
		for m := 0; m < N; m++ {
			for t := T(0); t < NT; t++ {
				s.spread(m, t, s.Attended(m, t), rng)
			}
		}
		if p.Feasible(s) {
			return s, true
		}
	}
	return s, false
}

// RandomFeasible returns a random solution that respects every hard
// constraint. It retries until an attempt works (about 1 in 3 does on the
// course data) and gives an error if the data seems to have no solution.
func (p *Problem) RandomFeasible(rng *rand.Rand) (Solution, error) {
	for i := 0; i < maxAttempts; i++ {
		if s, ok := p.tryRandomFeasible(rng); ok {
			return s, nil
		}
	}
	return nil, fmt.Errorf("no feasible solution found after %d attempts: the constraints of %q may be impossible to satisfy together (check Hmax, Prodmin, B and Bmax)", maxAttempts, p.Source)
}

// GeneratePopulation (step 12) returns `size` random feasible solutions.
func (p *Problem) GeneratePopulation(size int, rng *rand.Rand) ([]Solution, error) {
	pop := make([]Solution, size)
	for i := range pop {
		s, err := p.RandomFeasible(rng)
		if err != nil {
			return nil, err
		}
		pop[i] = s
	}
	return pop, nil
}
