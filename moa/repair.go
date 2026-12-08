package moa

import "math/rand"

// Repair tries to reduce constraint violations in a solution.
// It changes the solution in place and returns true if it becomes feasible.
//
// Each attempt chooses one random decision variable and tries to change it by
// exactly +1 or -1. A change is kept only when total violation does not increase.
func (p *Problem) Repair(solution Solution, rng *rand.Rand, maxAttempts int) bool {
	currentViolation := p.Violations(solution)

	for attempt := 0; attempt < maxAttempts && currentViolation > 1e-9; attempt++ {
		cellIndex := rng.Intn(len(solution))

		change := 1
		if rng.Intn(2) == 0 {
			change = -1
		}

		oldValue := solution[cellIndex].X
		newValue := oldValue + change
		cell := solution[cellIndex]
		maximum := p.Sessions[cell.Module][cell.Type]

		// Do not allow a value outside its individual bounds [0, maximum].
		if newValue < 0 || newValue > maximum {
			continue
		}

		solution[cellIndex].X = newValue
		newViolation := p.Violations(solution)

		if newViolation <= currentViolation {
			currentViolation = newViolation // keep an equal or better move
		} else {
			solution[cellIndex].X = oldValue // undo a move that made things worse
		}
	}

	return currentViolation < 1e-9
}
