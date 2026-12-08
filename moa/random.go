package moa

import (
	"fmt"
	"math"
	"math/rand"
)

// These limits control the search used to create an initial feasible solution.
const (
	repairMoves = 3000 // attempts to repair module/type attendance totals
	spreadTries = 200  // attempts to distribute totals over time slots
	maxAttempts = 300  // attempts to create a feasible solution before returning an error
)

// spread distributes a fixed number of sessions randomly across the time slots.
// The total number of sessions stays unchanged.
func (s Solution) spread(module int, sessionType T, total int, rng *rand.Rand) {
	// Start with zero sessions in every slot.
	for slot := K(0); slot < NK; slot++ {
		s.Set(module, sessionType, slot, 0)
	}

	// Add the required sessions one at a time to randomly selected slots.
	for session := 0; session < total; session++ {
		slot := K(rng.Intn(NK))
		current := s.Get(module, sessionType, slot)
		s.Set(module, sessionType, slot, current+1)
	}
}

// tryRandomFeasible makes one attempt to create a feasible solution.
// It returns false if it cannot satisfy all constraints in this attempt.
func (p *Problem) tryRandomFeasible(rng *rand.Rand) (Solution, bool) {
	solution := NewSolution(p)

	// STEP A: choose attendance totals without considering the time slots.
	// Store each total temporarily in slot 0; the other slots remain zero.
	for module := 0; module < p.N(); module++ {
		for sessionType := T(0); sessionType < NT; sessionType++ {
			maximum := p.Sessions[module][sessionType]
			minimum := int(math.Ceil(p.Tau[sessionType]*float64(maximum) - 1e-9))
			if minimum > maximum {
				minimum = maximum
			}
			solution.Set(module, sessionType, 0, minimum)
		}
	}

	// Repair the totals against constraints that do not depend on time slots.
	currentViolation := p.ViolationsWithoutSlots(solution)
	for attempt := 0; attempt < repairMoves && currentViolation > 1e-9; attempt++ {
		module := rng.Intn(p.N())
		sessionType := T(rng.Intn(NT))

		change := 1
		if rng.Intn(2) == 0 {
			change = -1
		}

		oldValue := solution.Get(module, sessionType, 0)
		newValue := oldValue + change
		maximum := p.Sessions[module][sessionType]
		if newValue < 0 || newValue > maximum {
			continue
		}

		solution.Set(module, sessionType, 0, newValue)
		newViolation := p.ViolationsWithoutSlots(solution)
		if newViolation <= currentViolation {
			currentViolation = newViolation
		} else {
			solution.Set(module, sessionType, 0, oldValue)
		}
	}

	if currentViolation > 1e-9 {
		return solution, false
	}

	// STEP B: distribute each total across the slots. The totals remain fixed.
	// Try different random distributions until every hard constraint is satisfied.
	for attempt := 0; attempt < spreadTries; attempt++ {
		for module := 0; module < p.N(); module++ {
			for sessionType := T(0); sessionType < NT; sessionType++ {
				total := solution.Attended(module, sessionType)
				solution.spread(module, sessionType, total, rng)
			}
		}

		if p.Feasible(solution) {
			return solution, true
		}
	}

	return solution, false
}

// RandomFeasible returns one randomly generated solution satisfying all
// hard constraints. It stops after maxAttempts rather than looping forever.
func (p *Problem) RandomFeasible(rng *rand.Rand) (Solution, error) {
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if solution, ok := p.tryRandomFeasible(rng); ok {
			return solution, nil
		}
	}

	return nil, fmt.Errorf(
		"no feasible solution found after %d attempts: constraints for %q may be impossible together (check Hmax, Prodmin, B and Bmax)",
		maxAttempts, p.Source,
	)
}

// GeneratePopulation creates the requested number of feasible solutions.
func (p *Problem) GeneratePopulation(size int, rng *rand.Rand) ([]Solution, error) {
	population := make([]Solution, size)

	for i := 0; i < size; i++ {
		solution, err := p.RandomFeasible(rng)
		if err != nil {
			return nil, err
		}
		population[i] = solution
	}

	return population, nil
}
